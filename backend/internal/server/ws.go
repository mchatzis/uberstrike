package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"shoot-backend/internal/game"
)

const (
	maxClientMessageBytes = 4096
	maxMessagesPerSecond  = 90
	outboundQueueSize     = 64
)

type clientMessage struct {
	Type string `json:"type"`

	Name string `json:"name,omitempty"`

	AvatarID game.AvatarID `json:"avatar_id,omitempty"`

	Input game.PlayerInput `json:"input,omitempty"`

	Text string `json:"text,omitempty"`

	ClientTime        float64 `json:"client_time,omitempty"`
	EstimatedFireTime float64 `json:"estimated_fire_time,omitempty"`
}

type serverMessage struct {
	Type string `json:"type"`

	PlayerID      game.PlayerID  `json:"player_id,omitempty"`
	ShotID        game.ShotID    `json:"shot_id,omitempty"`
	Sequence      uint32         `json:"sequence,omitempty"`
	Snapshot      *game.Snapshot `json:"snapshot,omitempty"`
	Events        []game.Event   `json:"events,omitempty"`
	Arena         *game.Arena    `json:"arena,omitempty"`
	Rules         *game.Rules    `json:"rules,omitempty"`
	Code          string         `json:"code,omitempty"`
	Error         string         `json:"error,omitempty"`
	RejectReason  string         `json:"reject_reason,omitempty"`
	ReloadReadyAt float64        `json:"reload_ready_at,omitempty"`
	ClientTime    float64        `json:"client_time,omitempty"`
	ServerTime    float64        `json:"server_time,omitempty"`
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: s.allowedOrigins,
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	outbound := make(chan serverMessage, outboundQueueSize)
	done := make(chan struct{})
	go writeSocket(ctx, conn, outbound, done)

	var playerID game.PlayerID
	var streamID uint64
	streamActive := false
	leaveReason := game.LeaveReasonDisconnected
	limiter := newMessageLimiter(maxMessagesPerSecond)
	for {
		readCtx, readCancel := context.WithTimeout(ctx, s.clientIdle)
		_, payload, err := conn.Read(readCtx)
		timedOut := readCtx.Err() == context.DeadlineExceeded
		readCancel()
		if err != nil {
			if timedOut {
				leaveReason = game.LeaveReasonIdleTimeout
				_ = conn.Close(websocket.StatusPolicyViolation, "idle timeout")
			}
			break
		}
		if len(payload) > maxClientMessageBytes {
			leaveReason = game.LeaveReasonMessageTooLarge
			_ = conn.Close(websocket.StatusMessageTooBig, "message too large")
			break
		}
		if !limiter.allow(time.Now()) {
			leaveReason = game.LeaveReasonRateLimited
			_ = conn.Close(websocket.StatusPolicyViolation, "rate limit exceeded")
			break
		}

		var message clientMessage
		if err := json.Unmarshal(payload, &message); err != nil {
			sendError(outbound, "invalid_json", "invalid json")
			continue
		}

		switch message.Type {
		case "ping":
			sendBestEffort(outbound, serverMessage{
				Type:       "pong",
				ClientTime: message.ClientTime,
				ServerTime: s.runtime.ServerTime(ctx),
			})
		case "join":
			if playerID != 0 {
				sendError(outbound, "already_joined", "already joined")
				continue
			}
			nextStreamID, stream, ok := s.runtime.Subscribe(ctx)
			if !ok {
				sendError(outbound, "join_failed", "join failed")
				continue
			}
			outcome, snapshot, ok := s.runtime.JoinDetailed(ctx, message.Name, message.AvatarID)
			if !ok {
				s.runtime.Unsubscribe(context.Background(), nextStreamID)
				sendError(outbound, "join_failed", "join failed")
				continue
			}
			if !outcome.Accepted {
				s.runtime.Unsubscribe(context.Background(), nextStreamID)
				sendJoinRejected(outbound, outcome)
				continue
			}
			playerID = outcome.PlayerID
			streamID = nextStreamID
			streamActive = true
			arena := s.runtime.Arena()
			rules := game.CurrentRules()
			sendBestEffort(outbound, serverMessage{Type: "joined", PlayerID: outcome.PlayerID, Snapshot: &snapshot, Arena: &arena, Rules: &rules, ServerTime: s.runtime.ServerTime(ctx)})
			go forwardStream(ctx, stream, outbound)
		case "input":
			if playerID == 0 {
				sendError(outbound, "join_required", "join required")
				continue
			}
			outcome, ok := s.runtime.SetInputDetailed(ctx, playerID, message.Input)
			if !ok {
				sendError(outbound, "input_failed", "input failed")
				continue
			}
			if !outcome.Accepted {
				sendInputRejected(outbound, outcome)
				continue
			}
			sendBestEffort(outbound, serverMessage{Type: "input_ack", Sequence: outcome.Sequence, ServerTime: s.runtime.ServerTime(ctx)})
		case "shoot":
			if playerID == 0 {
				sendError(outbound, "join_required", "join required")
				continue
			}
			outcome, ok := s.runtime.ShootDetailed(ctx, playerID, message.EstimatedFireTime)
			if !ok {
				sendError(outbound, "shoot_failed", "shoot failed")
				continue
			}
			if !outcome.Accepted {
				sendShootRejected(outbound, outcome)
				continue
			}
			sendBestEffort(outbound, serverMessage{Type: "shoot_ack", ShotID: outcome.ShotID, ServerTime: s.runtime.ServerTime(ctx)})
		case "shoot_begin":
			if playerID == 0 {
				sendError(outbound, "join_required", "join required")
				continue
			}
			outcome, ok := s.runtime.BeginCharge(ctx, playerID)
			if !ok {
				sendError(outbound, "shoot_failed", "shoot failed")
				continue
			}
			if !outcome.Accepted {
				sendShootRejected(outbound, outcome)
				continue
			}
			sendBestEffort(outbound, serverMessage{Type: "charge_ack", ServerTime: s.runtime.ServerTime(ctx)})
		case "shoot_release":
			if playerID == 0 {
				sendError(outbound, "join_required", "join required")
				continue
			}
			outcome, ok := s.runtime.ReleaseCharge(ctx, playerID, message.EstimatedFireTime)
			if !ok {
				sendError(outbound, "shoot_failed", "shoot failed")
				continue
			}
			if !outcome.Accepted {
				sendShootRejected(outbound, outcome)
				continue
			}
			sendBestEffort(outbound, serverMessage{Type: "shoot_ack", ShotID: outcome.ShotID, ServerTime: s.runtime.ServerTime(ctx)})
		case "shoot_cancel":
			if playerID == 0 {
				sendError(outbound, "join_required", "join required")
				continue
			}
			outcome, ok := s.runtime.CancelCharge(ctx, playerID)
			if !ok {
				sendError(outbound, "shoot_failed", "shoot failed")
				continue
			}
			if !outcome.Accepted {
				sendShootRejected(outbound, outcome)
				continue
			}
			sendBestEffort(outbound, serverMessage{Type: "charge_ack", ServerTime: s.runtime.ServerTime(ctx)})
		case "chat":
			if playerID == 0 {
				sendError(outbound, "join_required", "join required")
				continue
			}
			s.runtime.Chat(ctx, playerID, message.Text)
		case "leave":
			if playerID != 0 {
				s.runtime.LeaveWithReason(ctx, playerID, game.LeaveReasonLeft)
				playerID = 0
			}
			if streamActive {
				s.runtime.Unsubscribe(context.Background(), streamID)
				streamActive = false
				streamID = 0
			}
			sendBestEffort(outbound, serverMessage{Type: "left"})
		default:
			sendError(outbound, "unknown_message_type", "unknown message type")
		}
	}

	if playerID != 0 {
		s.runtime.LeaveWithReason(context.Background(), playerID, leaveReason)
	}
	if streamActive {
		s.runtime.Unsubscribe(context.Background(), streamID)
	}
	cancel()
	<-done
}

func writeSocket(ctx context.Context, conn *websocket.Conn, outbound <-chan serverMessage, done chan<- struct{}) {
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			return
		case message := <-outbound:
			writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			payload, err := json.Marshal(message)
			if err == nil {
				err = conn.Write(writeCtx, websocket.MessageText, payload)
			}
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func forwardStream(ctx context.Context, stream <-chan game.StreamMessage, outbound chan<- serverMessage) {
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-stream:
			if !ok {
				return
			}
			switch message.Type {
			case "snapshot":
				snapshot := message.Snapshot
				sendBestEffort(outbound, serverMessage{Type: "snapshot", Snapshot: &snapshot})
			case "events":
				sendBestEffort(outbound, serverMessage{Type: "events", Events: message.Events})
			}
		}
	}
}

func sendBestEffort(outbound chan<- serverMessage, message serverMessage) bool {
	select {
	case outbound <- message:
		return true
	default:
		return false
	}
}

func sendError(outbound chan<- serverMessage, code, text string) bool {
	return sendBestEffort(outbound, serverMessage{Type: "error", Code: code, Error: text})
}

func sendJoinRejected(outbound chan<- serverMessage, outcome game.JoinOutcome) bool {
	return sendBestEffort(outbound, serverMessage{
		Type:         "error",
		Code:         "join_rejected",
		Error:        "join rejected",
		RejectReason: string(outcome.RejectReason),
	})
}

func sendInputRejected(outbound chan<- serverMessage, outcome game.InputOutcome) bool {
	return sendBestEffort(outbound, serverMessage{
		Type:         "error",
		Code:         "input_rejected",
		Error:        "input rejected",
		Sequence:     outcome.Sequence,
		RejectReason: string(outcome.RejectReason),
	})
}

func sendShootRejected(outbound chan<- serverMessage, outcome game.ShootOutcome) bool {
	return sendBestEffort(outbound, serverMessage{
		Type:          "error",
		Code:          "shoot_rejected",
		Error:         "shoot rejected",
		RejectReason:  string(outcome.RejectReason),
		ReloadReadyAt: outcome.ReloadReadyAt,
	})
}

type messageLimiter struct {
	limit       int
	windowStart time.Time
	count       int
}

func newMessageLimiter(limit int) *messageLimiter {
	return &messageLimiter{limit: limit}
}

func (l *messageLimiter) allow(now time.Time) bool {
	if l.windowStart.IsZero() || now.Sub(l.windowStart) >= time.Second {
		l.windowStart = now
		l.count = 1
		return true
	}
	l.count++
	return l.count <= l.limit
}
