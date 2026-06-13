package game

import (
	"context"
	"testing"
)

func TestRuntimeOwnsRoomState(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	id, snapshot, ok := rt.Join(ctx, "Runtime")
	if !ok {
		t.Fatal("join failed")
	}
	if len(snapshot.Players) != 3 {
		t.Fatalf("expected initial snapshot with human plus practice bots, got %d players", len(snapshot.Players))
	}
	if !rt.SetInput(ctx, id, PlayerInput{Forward: true, Yaw: 0}) {
		t.Fatal("input failed")
	}
	snapshot, ok = rt.Snapshot(ctx)
	if !ok {
		t.Fatal("snapshot failed")
	}
	if len(snapshot.Players) != 3 {
		t.Fatalf("expected human plus practice bots, got %d players", len(snapshot.Players))
	}
}

func TestRuntimeStatsTrackActivity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	id, _, ok := rt.Join(ctx, "Stats")
	if !ok {
		t.Fatal("join failed")
	}
	rt.SetInput(ctx, id, PlayerInput{Forward: true})
	for {
		stats, ok := rt.Stats(ctx)
		if !ok {
			t.Fatal("stats failed")
		}
		if stats.Ticks > 0 && stats.Room.Humans == 1 && stats.Room.Bots == 2 && stats.CommandsHandled > 0 {
			return
		}
	}
}

func TestRuntimeStatsSplitDroppedStreamMessages(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	if _, _, ok := rt.Subscribe(ctx); !ok {
		t.Fatal("subscribe failed")
	}
	for i := 0; i < 70; i++ {
		if _, ok := rt.ResetMatch(ctx); !ok {
			t.Fatalf("reset %d failed", i)
		}
	}

	stats, ok := rt.Stats(ctx)
	if !ok {
		t.Fatal("stats failed")
	}
	if stats.DroppedEventMessages == 0 {
		t.Fatalf("expected dropped event messages, got %+v", stats)
	}
	if stats.DroppedSnapshotMessages != 0 {
		t.Fatalf("expected no deterministic snapshot drops, got %+v", stats)
	}
	if stats.DroppedStreamMessages != stats.DroppedEventMessages+stats.DroppedSnapshotMessages {
		t.Fatalf("expected aggregate drops to match split counters, got %+v", stats)
	}
}

func TestRuntimeReportsRejectedInputAndAcceptedShot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	id, _, ok := rt.Join(ctx, "Commands")
	if !ok {
		t.Fatal("join failed")
	}
	if !rt.SetInput(ctx, id, PlayerInput{Forward: true, Sequence: 10}) {
		t.Fatal("expected fresh input to be accepted")
	}
	outcome, ok := rt.SetInputDetailed(ctx, id, PlayerInput{Back: true, Sequence: 9})
	if !ok {
		t.Fatal("input command failed")
	}
	if outcome.Accepted || outcome.RejectReason != InputRejectStale || outcome.Sequence != 9 {
		t.Fatalf("expected stale input to be rejected, got %+v", outcome)
	}
	shotID, ok := rt.Shoot(ctx, id, 0)
	if !ok || shotID == 0 {
		t.Fatalf("expected accepted shot with id, got id=%d ok=%v", shotID, ok)
	}
}

func TestRuntimeRecentEventsAreNonDestructive(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	if _, _, ok := rt.Join(ctx, "Events"); !ok {
		t.Fatal("join failed")
	}

	first, ok := rt.RecentEvents(ctx)
	if !ok {
		t.Fatal("recent events failed")
	}
	second, ok := rt.RecentEvents(ctx)
	if !ok {
		t.Fatal("second recent events failed")
	}
	if len(first) == 0 {
		t.Fatal("expected recent events")
	}
	if len(first) != len(second) {
		t.Fatalf("expected non-destructive recent events, got %d then %d", len(first), len(second))
	}
}

func TestRuntimeRecentEventsIncludeInitialMatchStarted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	if _, _, ok := rt.Join(ctx, "Events"); !ok {
		t.Fatal("join failed")
	}

	events, ok := rt.RecentEvents(ctx)
	if !ok {
		t.Fatal("recent events failed")
	}
	for _, event := range events {
		if event.Type == "match_started" && event.MatchStarted != nil && event.MatchStarted.Round == 1 {
			return
		}
	}
	t.Fatalf("missing initial match_started event in %+v", events)
}

func TestRuntimePlayerReturnsSingleSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	id, _, ok := rt.Join(ctx, "Inspector")
	if !ok {
		t.Fatal("join failed")
	}

	player, ok := rt.Player(ctx, id)
	if !ok {
		t.Fatal("player lookup failed")
	}
	if player.ID != id || player.Name != "Inspector" {
		t.Fatalf("unexpected player snapshot: %+v", player)
	}
	if _, ok := rt.Player(ctx, PlayerID(999)); ok {
		t.Fatal("expected missing player lookup to fail")
	}
}

func TestRuntimeResetMatchReturnsFreshSnapshot(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	id, _, ok := rt.Join(ctx, "Reset")
	if !ok {
		t.Fatal("join failed")
	}
	if shotID, ok := rt.Shoot(ctx, id, 0); !ok || shotID == 0 {
		t.Fatal("shot failed")
	}

	snapshot, ok := rt.ResetMatch(ctx)
	if !ok {
		t.Fatal("reset failed")
	}
	if snapshot.Time != 0 || snapshot.Round != 1 || snapshot.ActiveShots != 0 {
		t.Fatalf("expected fresh reset snapshot, got %+v", snapshot)
	}
	player, ok := rt.Player(ctx, id)
	if !ok {
		t.Fatal("player lookup failed after reset")
	}
	if player.ID != id || player.Score != 0 || !player.Alive {
		t.Fatalf("expected reset to preserve fresh player, got %+v", player)
	}

	var events []Event
	for {
		events, ok = rt.RecentEvents(ctx)
		if !ok {
			t.Fatal("recent events failed")
		}
		if len(events) > 0 {
			break
		}
	}
	if len(events) != 1 || events[0].Type != "match_started" || events[0].MatchStarted == nil {
		t.Fatalf("expected reset to clear recent events to match_started boundary, got %+v", events)
	}
}

func TestRuntimeLeaveReasonAppearsInRecentEvents(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	id, _, ok := rt.Join(ctx, "Leaver")
	if !ok {
		t.Fatal("join failed")
	}
	if !rt.LeaveWithReason(ctx, id, LeaveReasonRateLimited) {
		t.Fatal("leave failed")
	}

	events, ok := rt.RecentEvents(ctx)
	if !ok {
		t.Fatal("recent events failed")
	}
	for _, event := range events {
		if event.Type == "player_left" && event.PlayerLeft != nil && event.PlayerLeft.Player == id {
			if event.PlayerLeft.Reason != LeaveReasonRateLimited {
				t.Fatalf("expected rate-limited leave reason, got %+v", event.PlayerLeft)
			}
			return
		}
	}
	t.Fatalf("missing player_left event for %d in %+v", id, events)
}

func TestRuntimeLeaveRemovesActiveShots(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	id, _, ok := rt.Join(ctx, "Leaving shooter")
	if !ok {
		t.Fatal("join failed")
	}
	if shotID, ok := rt.Shoot(ctx, id, 0); !ok || shotID == 0 {
		t.Fatal("shot failed")
	}
	snapshot, ok := rt.Snapshot(ctx)
	if !ok {
		t.Fatal("snapshot failed")
	}
	if snapshot.ActiveShots != 1 {
		t.Fatalf("expected active shot before leave, got %+v", snapshot)
	}
	if !rt.LeaveWithReason(ctx, id, LeaveReasonDisconnected) {
		t.Fatal("leave failed")
	}
	snapshot, ok = rt.Snapshot(ctx)
	if !ok {
		t.Fatal("snapshot after leave failed")
	}
	if snapshot.ActiveShots != 0 {
		t.Fatalf("expected leave to remove active shots, got %+v", snapshot)
	}
}

func TestRuntimeLeaveReportsMissingPlayer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	if rt.LeaveWithReason(ctx, PlayerID(999), LeaveReasonDisconnected) {
		t.Fatal("expected missing player leave to report false")
	}
}

func TestRuntimeJoinDetailedReportsRoomFull(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	for i := 0; i < MaxPlayers; i++ {
		if _, _, ok := rt.Join(ctx, "Full"); !ok {
			t.Fatalf("join %d failed early", i)
		}
	}

	outcome, _, ok := rt.JoinDetailed(ctx, "Too late", "")
	if !ok {
		t.Fatal("join command failed")
	}
	if outcome.Accepted || outcome.RejectReason != JoinRejectRoomFull {
		t.Fatalf("expected room-full rejection, got %+v", outcome)
	}
}

func TestRuntimeServerTime(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt := StartRuntime(ctx, NewRoom(DefaultArena()))
	for {
		serverTime := rt.ServerTime(ctx)
		if serverTime > 0 {
			return
		}
	}
}

func TestCurrentRulesMirrorConstants(t *testing.T) {
	rules := CurrentRules()
	if rules.ProtocolVersion != ProtocolVersion {
		t.Fatalf("unexpected protocol version: %+v", rules)
	}
	if rules.TickRate != TickRate || rules.SnapshotRate != SnapshotRate {
		t.Fatalf("unexpected rates: %+v", rules)
	}
	if rules.MoveSpeed != MoveSpeed || rules.Gravity != Gravity {
		t.Fatalf("unexpected movement constants: %+v", rules)
	}
	if rules.ScopedMoveSpeedMultiplier != ScopedMoveSpeedMultiplier {
		t.Fatalf("unexpected scoped movement constant: %+v", rules)
	}
	if rules.BulletSpeed != BulletSpeed || rules.ReloadDelay != ReloadDelay || rules.MaxRewindSeconds != MaxRewindSeconds {
		t.Fatalf("unexpected shot constants: %+v", rules)
	}
	if len(rules.AvailableAvatars) != len(AvailableAvatars) || rules.AvailableAvatars[0] != AvailableAvatars[0] {
		t.Fatalf("unexpected available avatars: %+v", rules.AvailableAvatars)
	}
}
