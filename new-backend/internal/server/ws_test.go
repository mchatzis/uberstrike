package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"shoot-backend/internal/game"
)

func TestWebSocketJoinAndSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "join", Name: "Socket", AvatarID: game.AvatarXBot})

	firstCtx, firstCancel := context.WithTimeout(ctx, 2*time.Second)
	defer firstCancel()
	first := readNextMessage(t, firstCtx, conn)
	if first.Type != "joined" || first.PlayerID == 0 {
		t.Fatalf("expected first server message after join to be joined, got %+v", first)
	}
	if first.Arena == nil || len(first.Arena.Obstacles) == 0 {
		t.Fatal("joined message did not include arena geometry")
	}
	if first.Arena.Fog.Near <= 0 || first.Arena.Fog.Far <= first.Arena.Fog.Near {
		t.Fatalf("joined message did not include usable fog settings: %+v", first.Arena.Fog)
	}
	if first.Rules == nil || first.Rules.ProtocolVersion == 0 || first.Rules.TickRate == 0 || first.Rules.BulletSpeed == 0 {
		t.Fatalf("joined message did not include usable rules: %+v", first.Rules)
	}
	if len(first.Rules.AvailableAvatars) == 0 {
		t.Fatalf("joined message did not include available avatars: %+v", first.Rules)
	}
	if first.Snapshot == nil || len(first.Snapshot.Players) < 3 {
		t.Fatalf("joined message did not include usable initial snapshot: %+v", first.Snapshot)
	}
	if first.Snapshot.Players[0].AvatarID != game.AvatarXBot {
		t.Fatalf("joined snapshot did not include selected avatar: %+v", first.Snapshot.Players[0])
	}
	if first.ServerTime < 0 {
		t.Fatalf("joined message had invalid server time: %f", first.ServerTime)
	}

	deadline := time.After(2 * time.Second)
	var sawSnapshot bool
	for !sawSnapshot {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for snapshot")
		default:
		}

		_, payload, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var message serverMessage
		if err := json.Unmarshal(payload, &message); err != nil {
			t.Fatal(err)
		}
		if message.Type == "snapshot" && message.Snapshot != nil && len(message.Snapshot.Players) >= 3 {
			sawSnapshot = true
		}
	}
}

func TestWebSocketPingPongIncludesTimes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "ping", ClientTime: 123.45})

	readCtx, readCancel := context.WithTimeout(ctx, 2*time.Second)
	defer readCancel()
	for {
		_, payload, err := conn.Read(readCtx)
		if err != nil {
			t.Fatal(err)
		}
		var message serverMessage
		if err := json.Unmarshal(payload, &message); err != nil {
			t.Fatal(err)
		}
		if message.Type != "pong" {
			continue
		}
		if message.ClientTime != 123.45 {
			t.Fatalf("expected echoed client time, got %f", message.ClientTime)
		}
		if message.ServerTime < 0 {
			t.Fatalf("expected non-negative server time, got %f", message.ServerTime)
		}
		return
	}
}

func TestWebSocketJoinRejectsRoomFullWithReason(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	for i := 0; i < game.MaxPlayers; i++ {
		if _, _, ok := rt.Join(ctx, "Full"); !ok {
			t.Fatalf("join %d failed early", i)
		}
	}
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "join", Name: "Late"})
	message := readMessageType(t, ctx, conn, "error")
	if message.Code != "join_rejected" || message.RejectReason != string(game.JoinRejectRoomFull) {
		t.Fatalf("expected room-full join rejection, got %+v", message)
	}
}

func TestWebSocketInputAndShootAcknowledgements(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "join", Name: "Ack"})
	joined := readMessageType(t, ctx, conn, "joined")
	if joined.PlayerID == 0 {
		t.Fatalf("expected joined player id, got %+v", joined)
	}

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "input", Input: game.PlayerInput{Forward: true, Yaw: 0.2, Sequence: 42}})
	inputAck := readMessageType(t, ctx, conn, "input_ack")
	if inputAck.Sequence != 42 {
		t.Fatalf("expected input ack sequence 42, got %+v", inputAck)
	}
	if inputAck.ServerTime < 0 {
		t.Fatalf("expected input ack server time, got %+v", inputAck)
	}

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "shoot"})
	shootAck := readMessageType(t, ctx, conn, "shoot_ack")
	if shootAck.ShotID == 0 {
		t.Fatalf("expected shoot ack shot id, got %+v", shootAck)
	}
	if shootAck.ServerTime < 0 {
		t.Fatalf("expected shoot ack server time, got %+v", shootAck)
	}
}

func TestWebSocketInputRejectsStaleSequenceWithReason(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "join", Name: "Input"})
	joined := readMessageType(t, ctx, conn, "joined")
	if joined.PlayerID == 0 {
		t.Fatalf("expected joined player id, got %+v", joined)
	}

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "input", Input: game.PlayerInput{Forward: true, Sequence: 10}})
	inputAck := readMessageType(t, ctx, conn, "input_ack")
	if inputAck.Sequence != 10 {
		t.Fatalf("expected input ack sequence 10, got %+v", inputAck)
	}

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "input", Input: game.PlayerInput{Back: true, Sequence: 9}})
	message := readMessageType(t, ctx, conn, "error")
	if message.Code != "input_rejected" || message.RejectReason != string(game.InputRejectStale) || message.Sequence != 9 {
		t.Fatalf("expected stale input rejection, got %+v", message)
	}
}

func TestWebSocketShootRejectsReloadWithReason(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "join", Name: "Reload"})
	joined := readMessageType(t, ctx, conn, "joined")
	if joined.PlayerID == 0 {
		t.Fatalf("expected joined player id, got %+v", joined)
	}

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "shoot"})
	shootAck := readMessageType(t, ctx, conn, "shoot_ack")
	if shootAck.ShotID == 0 {
		t.Fatalf("expected accepted first shot, got %+v", shootAck)
	}

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "shoot"})
	message := readMessageType(t, ctx, conn, "error")
	if message.Code != "shoot_rejected" || message.RejectReason != string(game.ShotRejectReload) {
		t.Fatalf("expected reload shoot rejection, got %+v", message)
	}
	if message.ReloadReadyAt <= 0 {
		t.Fatalf("expected reload readiness in rejection, got %+v", message)
	}
}

func TestWebSocketErrorIncludesStableCode(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "input", Input: game.PlayerInput{Forward: true, Sequence: 1}})

	message := readMessageType(t, ctx, conn, "error")
	if message.Code != "join_required" {
		t.Fatalf("expected stable error code join_required, got %+v", message)
	}
	if message.Error != "join required" {
		t.Fatalf("expected human-readable error text, got %+v", message)
	}
}

func TestEventJSONUsesProtocolKeys(t *testing.T) {
	payload, err := json.Marshal(game.Event{
		Type: "shot_fired",
		Time: 1.25,
		ShotFired: &game.ShotFiredEvent{
			ShotID:  7,
			Shooter: 3,
			Origin:  game.Vec3{X: 1, Y: 2, Z: 3},
			FiredAt: 1.25,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(payload)
	for _, key := range []string{`"type"`, `"time"`, `"shot_fired"`, `"shot_id"`, `"fired_at"`} {
		if !strings.Contains(encoded, key) {
			t.Fatalf("expected %s in event json: %s", key, encoded)
		}
	}
	for _, key := range []string{`"Type"`, `"Time"`, `"Data"`, `"data"`, `"ShotFired"`, `"ShotID"`, `"FiredAt"`} {
		if strings.Contains(encoded, key) {
			t.Fatalf("did not expect %s in event json: %s", key, encoded)
		}
	}
}

func TestServerMessageOmitsUnusedPayloads(t *testing.T) {
	payload, err := json.Marshal(serverMessage{Type: "pong", ClientTime: 1, ServerTime: 2})
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(payload)
	for _, key := range []string{`"snapshot"`, `"arena"`, `"rules"`, `"events"`, `"code"`, `"error"`, `"reject_reason"`, `"reload_ready_at"`} {
		if strings.Contains(encoded, key) {
			t.Fatalf("did not expect %s in pong json: %s", key, encoded)
		}
	}
}

func TestMessageLimiterAllowsOnlyConfiguredRate(t *testing.T) {
	limiter := newMessageLimiter(2)
	now := time.Unix(10, 0)
	if !limiter.allow(now) {
		t.Fatal("first message should be allowed")
	}
	if !limiter.allow(now.Add(100 * time.Millisecond)) {
		t.Fatal("second message should be allowed")
	}
	if limiter.allow(now.Add(200 * time.Millisecond)) {
		t.Fatal("third message in same window should be rejected")
	}
	if !limiter.allow(now.Add(time.Second)) {
		t.Fatal("message after window reset should be allowed")
	}
}

func TestWebSocketRejectsOversizedMessage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	large := strings.Repeat("x", maxClientMessageBytes+1)
	if err := conn.Write(ctx, websocket.MessageText, []byte(large)); err != nil {
		t.Fatal(err)
	}
	_, _, err = conn.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusMessageTooBig {
		t.Fatalf("expected message-too-big close, got %v", err)
	}
}

func TestWebSocketClosesOnRateLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt)
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	payload, err := json.Marshal(clientMessage{Type: "input"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxMessagesPerSecond+5; i++ {
		if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
			break
		}
	}
	readCtx, readCancel := context.WithTimeout(ctx, 2*time.Second)
	defer readCancel()
	for {
		_, _, err = conn.Read(readCtx)
		if status := websocket.CloseStatus(err); status != -1 {
			if status != websocket.StatusPolicyViolation {
				t.Fatalf("expected policy-violation close, got %v from %v", status, err)
			}
			return
		}
		if err != nil {
			t.Fatalf("expected policy-violation close, got %v", err)
		}
	}
}

func TestWebSocketClosesIdleConnection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt, Options{ClientIdle: 30 * time.Millisecond})
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	readCtx, readCancel := context.WithTimeout(ctx, time.Second)
	defer readCancel()
	_, _, err = conn.Read(readCtx)
	if err == nil {
		t.Fatal("expected idle connection to close")
	}
	if readCtx.Err() != nil {
		t.Fatalf("timed out waiting for idle close: %v", err)
	}
	if status := websocket.CloseStatus(err); status != -1 && status != websocket.StatusPolicyViolation {
		t.Fatalf("expected idle policy-violation close, got status %v from %v", status, err)
	}
}

func TestWebSocketIdleCloseRecordsLeaveReason(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	httpServer, ok := newSocketTestServer(t, rt, Options{ClientIdle: 30 * time.Millisecond})
	if !ok {
		return
	}
	defer httpServer.Close()

	socketURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/socket"
	conn, _, err := websocket.Dial(ctx, socketURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	writeJSONFrame(t, ctx, conn, clientMessage{Type: "join", Name: "Idle"})
	joined := readMessageType(t, ctx, conn, "joined")
	if joined.PlayerID == 0 {
		t.Fatalf("expected joined player id, got %+v", joined)
	}

	readCtx, readCancel := context.WithTimeout(ctx, time.Second)
	defer readCancel()
	for {
		_, _, err = conn.Read(readCtx)
		if status := websocket.CloseStatus(err); status != -1 {
			if status != websocket.StatusPolicyViolation {
				t.Fatalf("expected idle policy-violation close, got status %v from %v", status, err)
			}
			break
		}
		if err != nil {
			if readCtx.Err() != nil {
				t.Fatalf("timed out waiting for idle close: %v", err)
			}
			break
		}
	}

	deadline := time.After(2 * time.Second)
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for idle leave event")
		default:
		}
		events, ok := rt.RecentEvents(ctx)
		if !ok {
			t.Fatal("recent events failed")
		}
		for _, event := range events {
			if event.Type == "player_left" && event.PlayerLeft != nil && event.PlayerLeft.Player == joined.PlayerID {
				if event.PlayerLeft.Reason != game.LeaveReasonIdleTimeout {
					t.Fatalf("expected idle leave reason, got %+v", event.PlayerLeft)
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func writeJSONFrame(t *testing.T, ctx context.Context, conn *websocket.Conn, message clientMessage) {
	t.Helper()
	payload, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
		t.Fatal(err)
	}
}

func readMessageType(t *testing.T, ctx context.Context, conn *websocket.Conn, messageType string) serverMessage {
	t.Helper()
	readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for {
		message := readNextMessage(t, readCtx, conn)
		if message.Type == messageType {
			return message
		}
	}
}

func readNextMessage(t *testing.T, ctx context.Context, conn *websocket.Conn) serverMessage {
	t.Helper()
	_, payload, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var message serverMessage
	if err := json.Unmarshal(payload, &message); err != nil {
		t.Fatal(err)
	}
	return message
}

func newSocketTestServer(t *testing.T, rt *game.Runtime, options ...Options) (*httptest.Server, bool) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("local listener unavailable: %v", err)
		return nil, false
	}
	httpServer := httptest.NewUnstartedServer(New(rt, options...).Handler())
	httpServer.Listener = listener
	httpServer.Start()
	return httpServer, true
}
