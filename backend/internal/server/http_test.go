package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"shoot-backend/internal/game"
)

func TestStatsEndpoint(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodGet, "/debug/stats", nil)
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var stats game.RuntimeStats
	if err := json.NewDecoder(response.Body).Decode(&stats); err != nil {
		t.Fatal(err)
	}
	if stats.Room.Round != 1 {
		t.Fatalf("expected round 1, got %d", stats.Room.Round)
	}
}

func TestReadyEndpointReportsRuntimeAvailable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodGet, "/ready", nil)
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var body struct {
		Status  string `json:"status"`
		Players int    `json:"players"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" {
		t.Fatalf("unexpected ready response: %+v", body)
	}
}

func TestReadyEndpointReportsRuntimeUnavailable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	cancel()
	<-rt.Done()

	request := httptest.NewRequest(http.MethodGet, "/ready", nil)
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", response.Code)
	}
}

func TestDebugRoutesCanBeDisabled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodGet, "/debug/stats", nil)
	response := httptest.NewRecorder()

	New(rt, Options{DebugEnabled: boolRef(false)}).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
}

func TestPartialOptionsKeepDebugRoutesEnabled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodGet, "/debug/stats", nil)
	response := httptest.NewRecorder()

	New(rt, Options{ClientIdle: 50}).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
}

func TestRulesEndpoint(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodGet, "/debug/rules", nil)
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var rules game.Rules
	if err := json.NewDecoder(response.Body).Decode(&rules); err != nil {
		t.Fatal(err)
	}
	if rules.ProtocolVersion != game.ProtocolVersion || rules.TickRate != game.TickRate || rules.BulletSpeed != game.BulletSpeed {
		t.Fatalf("unexpected rules response: %+v", rules)
	}
}

func TestArenaEndpoint(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodGet, "/debug/arena", nil)
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var arena game.Arena
	if err := json.NewDecoder(response.Body).Decode(&arena); err != nil {
		t.Fatal(err)
	}
	if len(arena.Obstacles) == 0 || len(arena.Spawns) == 0 {
		t.Fatalf("expected usable arena geometry, got %+v", arena)
	}
	if arena.Fog.Near <= 0 || arena.Fog.Far <= arena.Fog.Near {
		t.Fatalf("expected usable fog settings, got %+v", arena.Fog)
	}
}

func TestEventsEndpointIsNonDestructive(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	if _, _, ok := rt.Join(ctx, "Events"); !ok {
		t.Fatal("join failed")
	}
	handler := New(rt).Handler()

	firstRequest := httptest.NewRequest(http.MethodGet, "/debug/events", nil)
	firstResponse := httptest.NewRecorder()
	handler.ServeHTTP(firstResponse, firstRequest)
	if firstResponse.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", firstResponse.Code)
	}
	var first []game.Event
	if err := json.NewDecoder(firstResponse.Body).Decode(&first); err != nil {
		t.Fatal(err)
	}

	secondRequest := httptest.NewRequest(http.MethodGet, "/debug/events", nil)
	secondResponse := httptest.NewRecorder()
	handler.ServeHTTP(secondResponse, secondRequest)
	if secondResponse.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", secondResponse.Code)
	}
	var second []game.Event
	if err := json.NewDecoder(secondResponse.Body).Decode(&second); err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 || len(first) != len(second) {
		t.Fatalf("expected non-destructive events, got %d then %d", len(first), len(second))
	}
}

func TestDebugJoinReturnsInitialSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodPost, "/debug/join", bytes.NewBufferString(`{"name":"Debug","avatar_id":"xbot"}`))
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var body struct {
		PlayerID game.PlayerID `json:"player_id"`
		Snapshot game.Snapshot `json:"snapshot"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.PlayerID == 0 {
		t.Fatal("missing player id")
	}
	if len(body.Snapshot.Players) != 4 {
		t.Fatalf("expected human plus practice bots in initial snapshot, got %d players", len(body.Snapshot.Players))
	}
	if body.Snapshot.Players[0].AvatarID != game.AvatarXBot {
		t.Fatalf("expected selected avatar in initial snapshot, got %+v", body.Snapshot.Players[0])
	}
}

func TestDebugJoinReturnsRoomFullRejection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	for i := 0; i < game.MaxPlayers; i++ {
		if _, _, ok := rt.Join(ctx, "Full"); !ok {
			t.Fatalf("join %d failed early", i)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/debug/join", bytes.NewBufferString(`{"name":"Late"}`))
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", response.Code)
	}
	var body struct {
		Error        string                `json:"error"`
		RejectReason game.JoinRejectReason `json:"reject_reason"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "join rejected" || body.RejectReason != game.JoinRejectRoomFull {
		t.Fatalf("expected room-full rejection body, got %+v", body)
	}
}

func TestDebugPlayerReturnsSingleSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	id, _, ok := rt.Join(ctx, "Inspect")
	if !ok {
		t.Fatal("join failed")
	}
	request := httptest.NewRequest(http.MethodGet, "/debug/players/1", nil)
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var player game.PlayerSnapshot
	if err := json.NewDecoder(response.Body).Decode(&player); err != nil {
		t.Fatal(err)
	}
	if player.ID != id || player.Name != "Inspect" {
		t.Fatalf("unexpected player response: %+v", player)
	}
}

func TestDebugPlayerReturnsNotFound(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodGet, "/debug/players/999", nil)
	request.SetPathValue("id", "999")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
}

func TestDebugResetReturnsFreshSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	id, _, ok := rt.Join(ctx, "Reset")
	if !ok {
		t.Fatal("join failed")
	}
	if shotID, ok := rt.Shoot(ctx, id, 0); !ok || shotID == 0 {
		t.Fatal("shot failed")
	}
	request := httptest.NewRequest(http.MethodPost, "/debug/reset", nil)
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var body struct {
		Snapshot game.Snapshot `json:"snapshot"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Snapshot.Time != 0 || body.Snapshot.Round != 1 || body.Snapshot.ActiveShots != 0 {
		t.Fatalf("expected fresh reset snapshot, got %+v", body.Snapshot)
	}
	if len(body.Snapshot.Players) != 4 {
		t.Fatalf("expected human plus practice bots after reset, got %d players", len(body.Snapshot.Players))
	}
}

func TestDebugLeaveRemovesPlayer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	id, _, ok := rt.Join(ctx, "Leave")
	if !ok {
		t.Fatal("join failed")
	}
	request := httptest.NewRequest(http.MethodDelete, "/debug/players/1", nil)
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if _, ok := rt.Player(ctx, id); ok {
		t.Fatal("expected debug leave to remove player")
	}
}

func TestDebugLeaveReturnsNotFound(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	request := httptest.NewRequest(http.MethodDelete, "/debug/players/999", nil)
	request.SetPathValue("id", "999")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
}

func TestDebugShootReturnsShotID(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	id, _, ok := rt.Join(ctx, "Shooter")
	if !ok {
		t.Fatal("join failed")
	}
	request := httptest.NewRequest(http.MethodPost, "/debug/players/1/shoot", bytes.NewBufferString(`{"estimated_fire_time":0}`))
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	var body struct {
		Status string      `json:"status"`
		ShotID game.ShotID `json:"shot_id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" || body.ShotID == 0 {
		t.Fatalf("expected shot id for player %d, got %+v", id, body)
	}
}

func TestDebugShootAllowsEmptyBody(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	if _, _, ok := rt.Join(ctx, "Shooter"); !ok {
		t.Fatal("join failed")
	}
	request := httptest.NewRequest(http.MethodPost, "/debug/players/1/shoot", nil)
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
}

func TestDebugShootRejectsInvalidJSON(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	if _, _, ok := rt.Join(ctx, "Shooter"); !ok {
		t.Fatal("join failed")
	}
	request := httptest.NewRequest(http.MethodPost, "/debug/players/1/shoot", bytes.NewBufferString(`{"estimated_fire_time":`))
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", response.Code)
	}
}

func TestDebugInputReturnsStaleRejection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	id, _, ok := rt.Join(ctx, "Input")
	if !ok {
		t.Fatal("join failed")
	}
	if !rt.SetInput(ctx, id, game.PlayerInput{Forward: true, Sequence: 10}) {
		t.Fatal("initial input failed")
	}
	request := httptest.NewRequest(http.MethodPost, "/debug/players/1/input", bytes.NewBufferString(`{"back":true,"sequence":9}`))
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", response.Code)
	}
	var body struct {
		Error        string                 `json:"error"`
		Sequence     uint32                 `json:"sequence"`
		RejectReason game.InputRejectReason `json:"reject_reason"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "input rejected" || body.Sequence != 9 || body.RejectReason != game.InputRejectStale {
		t.Fatalf("expected stale input rejection body, got %+v", body)
	}
}

func TestDebugShootReturnsReloadRejection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	id, _, ok := rt.Join(ctx, "Shooter")
	if !ok {
		t.Fatal("join failed")
	}
	if shotID, ok := rt.Shoot(ctx, id, 0); !ok || shotID == 0 {
		t.Fatal("first shot failed")
	}
	request := httptest.NewRequest(http.MethodPost, "/debug/players/1/shoot", bytes.NewBufferString(`{"estimated_fire_time":0}`))
	request.SetPathValue("id", "1")
	response := httptest.NewRecorder()

	New(rt).Handler().ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", response.Code)
	}
	var body struct {
		Error         string                `json:"error"`
		RejectReason  game.ShotRejectReason `json:"reject_reason"`
		ReloadReadyAt float64               `json:"reload_ready_at"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "shoot rejected" || body.RejectReason != game.ShotRejectReload || body.ReloadReadyAt <= 0 {
		t.Fatalf("expected reload rejection body, got %+v", body)
	}
}

func boolRef(value bool) *bool {
	return &value
}
