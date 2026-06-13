package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"shoot-backend/internal/game"
)

type Server struct {
	runtime        *game.Runtime
	mux            *http.ServeMux
	allowedOrigins []string
	debugEnabled   bool
	clientIdle     time.Duration
}

type Options struct {
	AllowedOrigins []string
	DebugEnabled   *bool
	ClientIdle     time.Duration
}

func New(runtime *game.Runtime, options ...Options) *Server {
	allowedOrigins := []string{"http://localhost:*", "http://127.0.0.1:*", "http://[::1]:*"}
	debugEnabled := true
	clientIdle := 30 * time.Second
	if len(options) > 0 {
		if options[0].DebugEnabled != nil {
			debugEnabled = *options[0].DebugEnabled
		}
		if len(options[0].AllowedOrigins) > 0 {
			allowedOrigins = options[0].AllowedOrigins
		}
		if options[0].ClientIdle > 0 {
			clientIdle = options[0].ClientIdle
		}
	}
	s := &Server{
		runtime:        runtime,
		mux:            http.NewServeMux(),
		allowedOrigins: allowedOrigins,
		debugEnabled:   debugEnabled,
		clientIdle:     clientIdle,
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /ready", s.ready)
	s.mux.HandleFunc("GET /socket", s.socket)
	if !s.debugEnabled {
		return
	}
	s.mux.HandleFunc("GET /debug/snapshot", s.snapshot)
	s.mux.HandleFunc("GET /debug/events", s.events)
	s.mux.HandleFunc("GET /debug/stats", s.stats)
	s.mux.HandleFunc("GET /debug/rules", s.rules)
	s.mux.HandleFunc("GET /debug/arena", s.arena)
	s.mux.HandleFunc("POST /debug/join", s.join)
	s.mux.HandleFunc("POST /debug/reset", s.reset)
	s.mux.HandleFunc("GET /debug/players/{id}", s.player)
	s.mux.HandleFunc("POST /debug/players/{id}/input", s.input)
	s.mux.HandleFunc("POST /debug/players/{id}/shoot", s.shoot)
	s.mux.HandleFunc("DELETE /debug/players/{id}", s.leave)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r)
	defer cancel()
	stats, ok := s.runtime.Stats(ctx)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": stats.Room.Time, "players": stats.Room.Players})
}

func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r)
	defer cancel()
	snapshot, ok := s.runtime.Snapshot(ctx)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r)
	defer cancel()
	events, ok := s.runtime.RecentEvents(ctx)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r)
	defer cancel()
	stats, ok := s.runtime.Stats(ctx)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "runtime unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) rules(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, game.CurrentRules())
}

func (s *Server) arena(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.runtime.Arena())
}

func (s *Server) player(w http.ResponseWriter, r *http.Request) {
	id, ok := playerIDFromPath(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player id"})
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	player, ok := s.runtime.Player(ctx, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "player not found"})
		return
	}
	writeJSON(w, http.StatusOK, player)
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r)
	defer cancel()
	snapshot, ok := s.runtime.ResetMatch(ctx)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "reset failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshot": snapshot})
}

func (s *Server) join(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name     string        `json:"name"`
		AvatarID game.AvatarID `json:"avatar_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	outcome, snapshot, ok := s.runtime.JoinDetailed(ctx, request.Name, request.AvatarID)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "join failed"})
		return
	}
	if !outcome.Accepted {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":         "join rejected",
			"reject_reason": outcome.RejectReason,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"player_id": outcome.PlayerID, "snapshot": snapshot})
}

func (s *Server) input(w http.ResponseWriter, r *http.Request) {
	id, ok := playerIDFromPath(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player id"})
		return
	}
	var input game.PlayerInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	outcome, ok := s.runtime.SetInputDetailed(ctx, id, input)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "input failed"})
		return
	}
	if !outcome.Accepted {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":         "input rejected",
			"sequence":      outcome.Sequence,
			"reject_reason": outcome.RejectReason,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "sequence": outcome.Sequence})
}

func (s *Server) shoot(w http.ResponseWriter, r *http.Request) {
	id, ok := playerIDFromPath(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player id"})
		return
	}
	var request struct {
		EstimatedFireTime float64 `json:"estimated_fire_time"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	outcome, ok := s.runtime.ShootDetailed(ctx, id, request.EstimatedFireTime)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "shoot failed"})
		return
	}
	if !outcome.Accepted {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":           "shoot rejected",
			"reject_reason":   outcome.RejectReason,
			"reload_ready_at": outcome.ReloadReadyAt,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "shot_id": outcome.ShotID})
}

func (s *Server) leave(w http.ResponseWriter, r *http.Request) {
	id, ok := playerIDFromPath(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid player id"})
		return
	}
	ctx, cancel := requestContext(r)
	defer cancel()
	if _, ok := s.runtime.Player(ctx, id); !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "player not found"})
		return
	}
	if !s.runtime.LeaveWithReason(ctx, id, game.LeaveReasonLeft) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "leave failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func requestContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 500*time.Millisecond)
}

func playerIDFromPath(r *http.Request) (game.PlayerID, bool) {
	value := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseUint(value, 10, 32)
	if err != nil || id == 0 {
		return 0, false
	}
	return game.PlayerID(id), true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
