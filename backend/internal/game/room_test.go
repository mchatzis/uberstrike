package game

import (
	"math"
	"testing"
)

func TestNewRoomEmitsInitialMatchStarted(t *testing.T) {
	room := NewRoom(DefaultArena())

	events := room.DrainEvents()
	if len(events) != 1 || events[0].Type != "match_started" || events[0].MatchStarted == nil {
		t.Fatalf("expected initial match_started event, got %+v", events)
	}
	if events[0].MatchStarted.Round != 1 || events[0].MatchStarted.RoundEndsAt != RoundSeconds {
		t.Fatalf("unexpected initial match event payload: %+v", events[0].MatchStarted)
	}
}

func TestRoomJoinAddsPracticeBots(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, ok := room.Join("Player")
	if !ok {
		t.Fatal("join failed")
	}
	if id == 0 {
		t.Fatal("expected non-zero player id")
	}
	snapshot := room.Snapshot()
	if len(snapshot.Players) != 4 {
		t.Fatalf("expected 1 human and 3 bots, got %d players", len(snapshot.Players))
	}
	events := room.DrainEvents()
	var botJoins int
	for _, event := range events {
		if event.Type == "player_joined" && event.PlayerJoined != nil && event.PlayerJoined.Player.IsBot {
			botJoins++
		}
	}
	if botJoins != 3 {
		t.Fatalf("expected three bot join events, got %d in %+v", botJoins, events)
	}
}

func TestPracticeBotsEmitLeaveEventsWhenSecondHumanJoins(t *testing.T) {
	room := NewRoom(DefaultArena())
	if _, ok := room.Join("Solo"); !ok {
		t.Fatal("first join failed")
	}
	room.DrainEvents()
	if _, ok := room.Join("Second"); !ok {
		t.Fatal("second join failed")
	}

	snapshot := room.Snapshot()
	if len(snapshot.Players) != 2 {
		t.Fatalf("expected practice bots removed when second human joins, got %d players", len(snapshot.Players))
	}
	events := room.DrainEvents()
	var botLeaves int
	for _, event := range events {
		if event.Type == "player_left" && event.PlayerLeft != nil && event.PlayerLeft.Reason == LeaveReasonPracticeRemoved {
			botLeaves++
		}
	}
	if botLeaves != 3 {
		t.Fatalf("expected three practice bot leave events, got %d in %+v", botLeaves, events)
	}
}

func TestLeaveReportsMissingPlayer(t *testing.T) {
	room := NewRoom(DefaultArena())
	if room.LeaveWithReason(PlayerID(999), LeaveReasonDisconnected) {
		t.Fatal("expected missing player leave to report false")
	}
}

func TestJoinRejectsWhenRoomIsFull(t *testing.T) {
	room := NewRoom(DefaultArena())
	for i := 0; i < MaxPlayers; i++ {
		if outcome := room.JoinDetailed("Full", ""); !outcome.Accepted {
			t.Fatalf("join %d failed early: %+v", i, outcome)
		}
	}

	outcome := room.JoinDetailed("Too late", "")
	if outcome.Accepted || outcome.RejectReason != JoinRejectRoomFull {
		t.Fatalf("expected room-full rejection, got %+v", outcome)
	}
}

func TestJoinStoresSanitizedAvatar(t *testing.T) {
	room := NewRoom(DefaultArena())
	first, ok := room.JoinWithAvatar("Player", AvatarXBot)
	if !ok {
		t.Fatal("join failed")
	}
	second, ok := room.JoinWithAvatar("Other", "missing_avatar")
	if !ok {
		t.Fatal("second join failed")
	}

	firstSnapshot, _ := room.Player(first)
	if firstSnapshot.AvatarID != AvatarXBot {
		t.Fatalf("expected selected avatar %q, got %+v", AvatarXBot, firstSnapshot)
	}
	secondSnapshot, _ := room.Player(second)
	if secondSnapshot.AvatarID != AvatarRobotExpressive {
		t.Fatalf("expected default avatar %q, got %+v", AvatarRobotExpressive, secondSnapshot)
	}
}

func TestJoinStoresSanitizedName(t *testing.T) {
	room := NewRoom(DefaultArena())
	first, ok := room.Join("  <script>VeryLongPlayerName!!!  ")
	if !ok {
		t.Fatal("join failed")
	}
	second, ok := room.Join(" !!! ")
	if !ok {
		t.Fatal("second join failed")
	}

	firstSnapshot, _ := room.Player(first)
	if firstSnapshot.Name != "scriptVeryLon" {
		t.Fatalf("expected sanitized name, got %+v", firstSnapshot)
	}
	secondSnapshot, _ := room.Player(second)
	if secondSnapshot.Name != "Anonymous" {
		t.Fatalf("expected anonymous fallback, got %+v", secondSnapshot)
	}
}

func TestDefaultArenaSpawnsAreValid(t *testing.T) {
	arena := DefaultArena()
	for _, spawn := range arena.Spawns {
		if !arena.validSpawn(spawn) {
			t.Fatalf("default spawn should be valid: %+v", spawn)
		}
	}
}

func TestDefaultArenaFogSettingsAreUsable(t *testing.T) {
	arena := DefaultArena()
	if arena.Fog.Near <= 0 || arena.Fog.Far <= arena.Fog.Near || arena.Fog.Density <= 0 {
		t.Fatalf("expected usable fog settings, got %+v", arena.Fog)
	}
}

func TestDefaultArenaHasReachableVerticalRoute(t *testing.T) {
	arena := DefaultArena()
	reachable := reachableSurfaces(arena)
	highestReachable := float32(0)
	highestSurface := float32(0)
	for i, surface := range arenaSurfaces(arena) {
		if surface.y > highestSurface {
			highestSurface = surface.y
		}
		if reachable[i] && surface.y > highestReachable {
			highestReachable = surface.y
		}
	}
	if highestSurface < 55 {
		t.Fatalf("expected a tall arena perch, got highest surface %f", highestSurface)
	}
	// Main spiral still reaches the upper catwalk; isolated rim pillars may sit higher.
	if highestReachable < 200 {
		t.Fatalf("expected main vertical route to reach upper arena, got highest reachable %f", highestReachable)
	}
}

func TestChooseSpawnSkipsInvalidAndPrefersDistance(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = []AABB{
		{Min: Vec3{X: -1, Y: 0, Z: -1}, Max: Vec3{X: 1, Y: 5, Z: 1}},
	}
	arena.Spawns = []Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 5, Y: 0, Z: 0},
		{X: 80, Y: 0, Z: 80},
	}
	room := NewRoom(arena)
	room.players[1] = newPlayer(1, "Occupant", AvatarRobotExpressive, Vec3{X: 5, Y: 0, Z: 0}, false, BotNone)

	spawn := room.chooseSpawn(0)
	if spawn != (Vec3{X: 80, Y: 0, Z: 80}) {
		t.Fatalf("expected far valid spawn, got %+v", spawn)
	}
}

func TestPlayerMovesForward(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, _ := room.Join("Player")
	before, _ := room.Player(id)
	for i := 0; i < TickRate; i++ {
		room.SetInput(id, PlayerInput{Forward: true, Yaw: 0, Sequence: uint32(i)})
		room.Step(1.0 / TickRate)
	}
	after, _ := room.Player(id)
	if after.Position.Z <= before.Position.Z {
		t.Fatalf("expected player to move forward on z axis: before=%v after=%v", before.Position, after.Position)
	}
}

func TestScopedMovementIsSlower(t *testing.T) {
	unscopedRoom := NewRoom(DefaultArena())
	unscopedID, _ := unscopedRoom.Join("Unscoped")
	unscopedStart, _ := unscopedRoom.Player(unscopedID)
	for i := 0; i < TickRate; i++ {
		unscopedRoom.SetInput(unscopedID, PlayerInput{Forward: true, Yaw: 0, Sequence: uint32(i + 1)})
		unscopedRoom.Step(1.0 / TickRate)
	}

	scopedRoom := NewRoom(DefaultArena())
	scopedID, _ := scopedRoom.Join("Scoped")
	scopedStart, _ := scopedRoom.Player(scopedID)
	for i := 0; i < TickRate; i++ {
		scopedRoom.SetInput(scopedID, PlayerInput{Forward: true, Scoped: true, Yaw: 0, Sequence: uint32(i + 1)})
		scopedRoom.Step(1.0 / TickRate)
	}

	unscoped, _ := unscopedRoom.Player(unscopedID)
	scoped, _ := scopedRoom.Player(scopedID)
	unscopedDistance := unscoped.Position.Z - unscopedStart.Position.Z
	scopedDistance := scoped.Position.Z - scopedStart.Position.Z
	if scopedDistance >= unscopedDistance {
		t.Fatalf("expected scoped movement to be slower, scoped=%v unscoped=%v", scoped.Position, unscoped.Position)
	}
	ratio := scopedDistance / unscopedDistance
	if math.Abs(float64(ratio-ScopedMoveSpeedMultiplier)) > 0.05 {
		t.Fatalf("expected scoped movement ratio near %f, got %f", ScopedMoveSpeedMultiplier, ratio)
	}
}

func TestInputSanitizesAimValues(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, _ := room.Join("Player")
	room.SetInput(id, PlayerInput{Yaw: 0.25, Pitch: 0.5, Sequence: 1})
	room.SetInput(id, PlayerInput{Yaw: float32(math.NaN()), Pitch: 99, Sequence: 2})

	player := room.players[id]
	if player.Input.Yaw != 0.25 {
		t.Fatalf("expected NaN yaw to preserve previous yaw, got %f", player.Input.Yaw)
	}
	if player.Input.Pitch < 1.56 || player.Input.Pitch > 1.58 {
		t.Fatalf("expected pitch to clamp near pi/2, got %f", player.Input.Pitch)
	}
}

func TestStaleInputSequenceIsIgnored(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, _ := room.Join("Player")
	room.SetInput(id, PlayerInput{Forward: true, Yaw: 1.0, Sequence: 10})
	outcome := room.SetInputDetailed(id, PlayerInput{Back: true, Yaw: 2.0, Sequence: 9})
	if outcome.Accepted || outcome.RejectReason != InputRejectStale || outcome.Sequence != 9 {
		t.Fatalf("expected stale input outcome, got %+v", outcome)
	}

	player := room.players[id]
	if !player.Input.Forward || player.Input.Back {
		t.Fatalf("expected stale input to be ignored, got %+v", player.Input)
	}
	if player.Input.Yaw != 1.0 {
		t.Fatalf("expected yaw from newer input, got %f", player.Input.Yaw)
	}
}

func TestPlayerSnapshotIncludesHUDState(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, _ := room.Join("Player")
	room.SetInput(id, PlayerInput{Scoped: true, Sequence: 1})

	snapshot, ok := room.Player(id)
	if !ok {
		t.Fatal("player missing")
	}
	if !snapshot.Scoped {
		t.Fatal("expected scoped state in snapshot")
	}
	if !snapshot.OnGround {
		t.Fatal("expected on-ground state in snapshot")
	}
	if snapshot.ReloadReadyAt != 0 {
		t.Fatalf("expected initial reload readiness at 0, got %f", snapshot.ReloadReadyAt)
	}
	if snapshot.RespawnAt != 0 {
		t.Fatalf("expected live player respawn time 0, got %f", snapshot.RespawnAt)
	}
}

func TestResetMatchPreservesRosterAndClearsMatchState(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, _ := room.Join("Player")
	room.players[id].Score = 300
	room.players[id].Kills = 2
	room.players[id].Deaths = 1
	room.players[id].Health = 40
	room.players[id].Alive = false
	room.players[id].RespawnAt = 99
	room.shots[9] = &Shot{ID: 9, Shooter: id, FiredAt: room.Time, LastTime: room.Time, MaxAge: ShotMaxAge}
	room.Step(1)

	snapshot := room.ResetMatch()

	if snapshot.Time != 0 || snapshot.Round != 1 || snapshot.RoundTime != RoundSeconds {
		t.Fatalf("expected fresh round snapshot, got %+v", snapshot)
	}
	if snapshot.ActiveShots != 0 || len(snapshot.Shots) != 0 {
		t.Fatalf("expected reset to clear shots, got %+v", snapshot.Shots)
	}
	player, ok := room.Player(id)
	if !ok {
		t.Fatal("expected reset to preserve player id")
	}
	if player.Score != 0 || player.Kills != 0 || player.Deaths != 0 || player.Health != MaxHealth || !player.Alive || player.RespawnAt != 0 {
		t.Fatalf("expected reset player state, got %+v", player)
	}
	events := room.DrainEvents()
	if len(events) != 1 || events[0].Type != "match_started" || events[0].MatchStarted == nil || events[0].MatchStarted.Round != 1 {
		t.Fatalf("expected reset match_started event, got %+v", events)
	}
}

func TestInputSequenceAllowsWraparound(t *testing.T) {
	maxUint32 := ^uint32(0)
	if !sequenceOlder(maxUint32-1, 2) {
		t.Fatal("expected old pre-wrap sequence to be older than post-wrap sequence")
	}
	if sequenceOlder(2, maxUint32-1) {
		t.Fatal("expected post-wrap sequence to be newer than pre-wrap sequence")
	}
}

type arenaSurface struct {
	y      float32
	minX   float32
	maxX   float32
	minZ   float32
	maxZ   float32
	ground bool
}

func arenaSurfaces(arena Arena) []arenaSurface {
	surfaces := []arenaSurface{{
		y:      arena.Bounds.Min.Y,
		minX:   arena.Bounds.Min.X,
		maxX:   arena.Bounds.Max.X,
		minZ:   arena.Bounds.Min.Z,
		maxZ:   arena.Bounds.Max.Z,
		ground: true,
	}}
	for _, obstacle := range arena.Obstacles {
		if obstacle.Max.Y <= arena.Bounds.Min.Y || obstacle.Max.Y+PlayerHeight > arena.Bounds.Max.Y {
			continue
		}
		surfaces = append(surfaces, arenaSurface{
			y:    obstacle.Max.Y,
			minX: obstacle.Min.X,
			maxX: obstacle.Max.X,
			minZ: obstacle.Min.Z,
			maxZ: obstacle.Max.Z,
		})
	}
	return surfaces
}

func reachableSurfaces(arena Arena) []bool {
	surfaces := arenaSurfaces(arena)
	reachable := make([]bool, len(surfaces))
	reachable[0] = true
	changed := true
	for changed {
		changed = false
		for i, from := range surfaces {
			if !reachable[i] {
				continue
			}
			for j, to := range surfaces {
				if reachable[j] || i == j {
					continue
				}
				if canJumpBetweenSurfaces(from, to) {
					reachable[j] = true
					changed = true
				}
			}
		}
	}
	return reachable
}

func canJumpBetweenSurfaces(from, to arenaSurface) bool {
	vertical := to.y - from.y
	maxJumpHeight := JumpSpeed * JumpSpeed / (2 * Gravity)
	if vertical > maxJumpHeight+0.01 {
		return false
	}
	horizontalReach := MoveSpeed * jumpAirTime(vertical)
	if from.ground && vertical <= maxJumpHeight {
		return true
	}
	return surfaceHorizontalGap(from, to) <= horizontalReach+PlayerHalfWidth
}

func jumpAirTime(vertical float32) float32 {
	discriminant := JumpSpeed*JumpSpeed - 2*Gravity*vertical
	if discriminant < 0 {
		return 0
	}
	return (JumpSpeed + float32(math.Sqrt(float64(discriminant)))) / Gravity
}

func surfaceHorizontalGap(a, b arenaSurface) float32 {
	xGap := intervalGap(a.minX, a.maxX, b.minX, b.maxX)
	zGap := intervalGap(a.minZ, a.maxZ, b.minZ, b.maxZ)
	return float32(math.Sqrt(float64(xGap*xGap + zGap*zGap)))
}

func intervalGap(aMin, aMax, bMin, bMax float32) float32 {
	if aMax < bMin {
		return bMin - aMax
	}
	if bMax < aMin {
		return aMin - bMax
	}
	return 0
}

func TestSnapshotIncludesScoreSortedStandings(t *testing.T) {
	room := NewRoom(DefaultArena())
	room.players[3] = newPlayer(3, "Charlie", AvatarRobotExpressive, Vec3{}, false, BotNone)
	room.players[3].Score = 100
	room.players[3].Kills = 2
	room.players[3].Deaths = 1
	room.players[1] = newPlayer(1, "Alpha", AvatarRobotExpressive, Vec3{}, false, BotNone)
	room.players[1].Score = 200
	room.players[1].Kills = 1
	room.players[1].Deaths = 0
	room.players[2] = newPlayer(2, "Bravo", AvatarRobotExpressive, Vec3{}, false, BotNone)
	room.players[2].Score = 200
	room.players[2].Kills = 3
	room.players[2].Deaths = 2

	snapshot := room.Snapshot()
	if got := []PlayerID{snapshot.Players[0].ID, snapshot.Players[1].ID, snapshot.Players[2].ID}; got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("expected players to remain id-sorted, got %v", got)
	}
	if got := []PlayerID{snapshot.Standings[0].ID, snapshot.Standings[1].ID, snapshot.Standings[2].ID}; got[0] != 2 || got[1] != 1 || got[2] != 3 {
		t.Fatalf("expected standings to be score/kills sorted, got %v", got)
	}
}

func TestShotCanKillStationaryBot(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 40}, {X: 10, Y: 0, Z: 0}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	for i := 0; i < 10; i++ {
		room.Step(1.0 / TickRate)
	}
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	shotID, ok := room.Shoot(shooter, room.Time)
	if !ok || shotID == 0 {
		t.Fatal("expected shot to be accepted")
	}
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}
	var resolved bool
	var resolvedEvent ShotResolvedEvent
	var died bool
	var diedEvent PlayerDiedEvent
	for _, event := range room.DrainEvents() {
		if event.Type == "shot_resolved" {
			resolved = true
			if event.ShotResolved != nil {
				resolvedEvent = *event.ShotResolved
			}
		}
		if event.Type == "player_died" {
			died = true
			if event.PlayerDied != nil {
				diedEvent = *event.PlayerDied
			}
		}
	}
	if !resolved {
		t.Fatal("expected shot to resolve")
	}
	if !died {
		t.Fatal("expected stationary bot to die")
	}
	if resolvedEvent.Damage != HeadDamage || resolvedEvent.TargetHealth != 0 || !resolvedEvent.Killed || resolvedEvent.ScoreAwarded != HeadKillScore {
		t.Fatalf("expected lethal headshot feedback, got %+v", resolvedEvent)
	}
	if diedEvent.Player != resolvedEvent.Target || diedEvent.Killer != shooter || diedEvent.ShotID != shotID || diedEvent.Result != ShotHitHead {
		t.Fatalf("expected death event to identify shot and players, got %+v", diedEvent)
	}
	if diedEvent.ScoreAwarded != HeadKillScore || diedEvent.KillerScore != HeadKillScore || diedEvent.RespawnAt <= room.Time {
		t.Fatalf("expected death event to include score and respawn timing, got %+v at room time %f", diedEvent, room.Time)
	}
	shooterSnapshot, ok := room.Player(shooter)
	if !ok {
		t.Fatal("shooter missing")
	}
	if shooterSnapshot.ReloadReadyAt <= room.Time {
		t.Fatalf("expected shooter reload time in the future, got %f at room time %f", shooterSnapshot.ReloadReadyAt, room.Time)
	}
	targetSnapshot, ok := room.Player(stationaryBotID)
	if !ok {
		t.Fatal("target missing")
	}
	if targetSnapshot.Alive || targetSnapshot.RespawnAt <= room.Time {
		t.Fatalf("expected dead target with future respawn time, got %+v at room time %f", targetSnapshot, room.Time)
	}

	room.Step(RespawnDelay + 1.0/TickRate)
	var respawned PlayerRespawnedEvent
	for _, event := range room.DrainEvents() {
		if event.Type == "player_respawned" && event.PlayerRespawned != nil {
			respawned = *event.PlayerRespawned
		}
	}
	if respawned.Player != targetSnapshot.ID || respawned.Health != MaxHealth || respawned.ReloadReadyAt > room.Time {
		t.Fatalf("expected respawn event with restored player state, got %+v at room time %f", respawned, room.Time)
	}
}

func TestShootRejectsReloadWithFeedback(t *testing.T) {
	room := NewRoom(DefaultArena())
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	if shotID, ok := room.Shoot(shooter, room.Time); !ok || shotID == 0 {
		t.Fatal("expected first shot to be accepted")
	}
	if shotID, ok := room.Shoot(shooter, room.Time); ok || shotID != 0 {
		t.Fatalf("expected second shot to be rejected during reload, got id=%d ok=%v", shotID, ok)
	}

	var rejected ShotResolvedEvent
	for _, event := range room.DrainEvents() {
		if event.Type == "shot_rejected" && event.ShotResolved != nil {
			rejected = *event.ShotResolved
		}
	}
	if rejected.Result != ShotRejected || rejected.RejectReason != ShotRejectReload {
		t.Fatalf("expected reload rejection feedback, got %+v", rejected)
	}
	if rejected.ReloadReadyAt <= room.Time || rejected.Shooter != shooter {
		t.Fatalf("expected rejection to include shooter and future reload readiness, got %+v at room time %f", rejected, room.Time)
	}
}

func TestShootRejectsInvalidPlayerWithEvent(t *testing.T) {
	room := NewRoom(DefaultArena())
	outcome := room.ShootDetailed(PlayerID(999), room.Time)
	if outcome.Accepted || outcome.RejectReason != ShotRejectInvalidPlayer {
		t.Fatalf("expected invalid player rejection, got %+v", outcome)
	}

	rejected := lastShotRejected(room.DrainEvents())
	if rejected.Shooter != PlayerID(999) || rejected.Result != ShotRejected || rejected.RejectReason != ShotRejectInvalidPlayer {
		t.Fatalf("expected invalid player rejection event, got %+v", rejected)
	}
	if rejected.ImpactTime != room.Time {
		t.Fatalf("expected rejection impact time to use room time, got %+v at %f", rejected, room.Time)
	}
}

func TestShootRejectsDeadPlayerWithEvent(t *testing.T) {
	room := NewRoom(DefaultArena())
	player, _ := room.Join("Dead")
	room.players[player].Alive = false
	room.players[player].RespawnAt = room.Time + RespawnDelay

	outcome := room.ShootDetailed(player, room.Time)
	if outcome.Accepted || outcome.RejectReason != ShotRejectNotAlive {
		t.Fatalf("expected not-alive rejection, got %+v", outcome)
	}

	rejected := lastShotRejected(room.DrainEvents())
	if rejected.Shooter != player || rejected.Result != ShotRejected || rejected.RejectReason != ShotRejectNotAlive {
		t.Fatalf("expected not-alive rejection event, got %+v", rejected)
	}
	if rejected.ImpactTime != room.Time {
		t.Fatalf("expected rejection impact time to use room time, got %+v at %f", rejected, room.Time)
	}
}

func TestShotHitsPlayerBeforeWall(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = []AABB{
		{Min: Vec3{X: -10, Y: 0, Z: 60}, Max: Vec3{X: 10, Y: 10, Z: 62}},
	}
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 40}, {X: 20, Y: 0, Z: 0}, {X: -20, Y: 0, Z: 0}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	room.Shoot(shooter, room.Time)
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}

	resolved := lastShotResolved(room.DrainEvents())
	if resolved.Result != ShotHitHead {
		t.Fatalf("expected player head hit before wall, got %+v", resolved)
	}
	if resolved.Target == 0 {
		t.Fatalf("expected target id, got %+v", resolved)
	}
}

func TestShotResolvedIncludesImpactTiming(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 40}, {X: 20, Y: 0, Z: 0}, {X: -20, Y: 0, Z: 0}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	room.Shoot(shooter, room.Time)
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}

	events := room.DrainEvents()
	fired := lastShotFired(events)
	resolved := lastShotResolved(events)
	if fired.ShotID == 0 || resolved.ShotID != fired.ShotID {
		t.Fatalf("expected matching fired/resolved events, fired=%+v resolved=%+v", fired, resolved)
	}
	if resolved.ImpactTime <= fired.FiredAt {
		t.Fatalf("expected impact after fire time, fired=%f impact=%f", fired.FiredAt, resolved.ImpactTime)
	}
	if math.Abs((resolved.ImpactTime-fired.FiredAt)-resolved.TravelTime) > 0.0001 {
		t.Fatalf("expected travel time to match impact-fire, fired=%f resolved=%+v", fired.FiredAt, resolved)
	}
	if resolved.TravelTime <= 0 || resolved.TravelTime > ShotMaxAge {
		t.Fatalf("expected useful travel time, got %+v", resolved)
	}
}

func TestLeavingPlayerRemovesActiveShots(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 50, Y: 0, Z: 50}, {X: -50, Y: 0, Z: 50}, {X: 0, Y: 0, Z: -50}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	shotID, ok := room.Shoot(shooter, room.Time)
	if !ok || shotID == 0 {
		t.Fatal("expected shot to be accepted")
	}
	if room.Snapshot().ActiveShots != 1 {
		t.Fatalf("expected active shot before leave, got %+v", room.Snapshot())
	}

	room.LeaveWithReason(shooter, LeaveReasonDisconnected)

	if room.Snapshot().ActiveShots != 0 {
		t.Fatalf("expected active shot to be removed after leave, got %+v", room.Snapshot())
	}
	room.Step(ShotMaxAge + 1.0/TickRate)
	for _, event := range room.DrainEvents() {
		if event.Type == "shot_resolved" && event.ShotResolved != nil && event.ShotResolved.ShotID == shotID {
			t.Fatalf("expected no ghost shot resolution after shooter left, got %+v", event.ShotResolved)
		}
	}
}

func TestShotHitsWallBeforePlayer(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = []AABB{
		{Min: Vec3{X: -10, Y: 0, Z: 20}, Max: Vec3{X: 10, Y: 10, Z: 22}},
	}
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 40}, {X: 20, Y: 0, Z: 0}, {X: -20, Y: 0, Z: 0}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	room.Shoot(shooter, room.Time)
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}

	resolved := lastShotResolved(room.DrainEvents())
	if resolved.Result != ShotHitWorld {
		t.Fatalf("expected wall hit before player, got %+v", resolved)
	}
	if resolved.Target != 0 {
		t.Fatalf("expected no target for wall hit, got %+v", resolved)
	}
}

func TestBodyShotDamagesButDoesNotKill(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 40}, {X: 20, Y: 0, Z: 0}, {X: -20, Y: 0, Z: 0}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: -0.04})
	room.Shoot(shooter, room.Time)
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}

	resolved := lastShotResolved(room.DrainEvents())
	if resolved.Result != ShotHitBody {
		t.Fatalf("expected body hit, got %+v", resolved)
	}
	if resolved.Damage != BodyDamage || resolved.TargetHealth != MaxHealth-BodyDamage || resolved.Killed || resolved.ScoreAwarded != 0 {
		t.Fatalf("expected non-lethal body shot feedback, got %+v", resolved)
	}
	target, ok := room.Player(resolved.Target)
	if !ok {
		t.Fatal("target missing")
	}
	if !target.Alive {
		t.Fatal("body shot should not kill at full health")
	}
	if target.Health != MaxHealth-BodyDamage {
		t.Fatalf("expected health %d, got %d", MaxHealth-BodyDamage, target.Health)
	}
}

func TestShootUsesLatestInputAim(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 40}, {X: 20, Y: 0, Z: 0}, {X: -20, Y: 0, Z: 0}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)

	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: -0.04})
	room.Shoot(shooter, room.Time)
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}

	resolved := lastShotResolved(room.DrainEvents())
	if resolved.Result != ShotHitBody {
		t.Fatalf("expected latest pitch input to produce body shot, got %+v", resolved)
	}
}

func TestSnapshotIncludesActiveShotState(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 50, Y: 0, Z: 50}, {X: -50, Y: 0, Z: 50}, {X: 0, Y: 0, Z: -50}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	shotID, ok := room.Shoot(shooter, room.Time)
	if !ok {
		t.Fatal("shot failed")
	}
	room.Step(0.05)

	snapshot := room.Snapshot()
	if snapshot.ActiveShots != 1 || len(snapshot.Shots) != 1 {
		t.Fatalf("expected one active shot, got count=%d shots=%d", snapshot.ActiveShots, len(snapshot.Shots))
	}
	shot := snapshot.Shots[0]
	if shot.ShotID != shotID || shot.Shooter != shooter {
		t.Fatalf("unexpected shot snapshot identity: %+v", shot)
	}
	if shot.FiredAt <= 0 || shot.MaxAge != ShotMaxAge {
		t.Fatalf("unexpected shot timing: %+v", shot)
	}
	if distance(shot.Position, shot.Origin) <= 0 {
		t.Fatalf("expected shot position to advance from origin: %+v", shot)
	}
}

func TestBackdatedShotUsesHistoricalOrigin(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 30, Y: 0, Z: 30}, {X: -30, Y: 0, Z: 30}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.SetInput(shooter, PlayerInput{Forward: true, Yaw: 0})
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}
	fireTime := room.Time - 0.2
	historical, ok := room.history[shooter].At(fireTime)
	if !ok {
		t.Fatal("missing historical sample")
	}

	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	room.Shoot(shooter, fireTime)
	fired := lastShotFired(room.DrainEvents())
	if fired.ShotID == 0 {
		t.Fatal("missing shot fired event")
	}
	if distance(fired.Origin, historical.Pos.Add(Vec3{Y: EyeHeight})) > 0.02 {
		t.Fatalf("expected historical origin %v, got %v", historical.Pos.Add(Vec3{Y: EyeHeight}), fired.Origin)
	}
}

func TestShootSanitizesInvalidFireTime(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 30, Y: 0, Z: 30}, {X: -30, Y: 0, Z: 30}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	room.Shoot(shooter, math.NaN())

	fired := lastShotFired(room.DrainEvents())
	if fired.ShotID == 0 {
		t.Fatal("missing shot fired event")
	}
	if fired.FiredAt != room.Time {
		t.Fatalf("expected invalid fire time to use room time %f, got %f", room.Time, fired.FiredAt)
	}
}

func TestShootClampsExcessiveRewind(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 30, Y: 0, Z: 30}, {X: -30, Y: 0, Z: 30}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	for i := 0; i < TickRate; i++ {
		room.Step(1.0 / TickRate)
	}
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	room.Shoot(shooter, room.Time-MaxRewindSeconds-0.1)

	fired := lastShotFired(room.DrainEvents())
	expected := room.Time - MaxRewindSeconds
	if math.Abs(fired.FiredAt-expected) > 0.0001 {
		t.Fatalf("expected fire time %f, got %f", expected, fired.FiredAt)
	}
}

func TestShootRejectsFutureFireTime(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{{X: 0, Y: 0, Z: 0}, {X: 30, Y: 0, Z: 30}, {X: -30, Y: 0, Z: 30}}
	room := NewRoom(arena)
	shooter, _ := room.Join("Shooter")
	room.Step(1.0 / TickRate)
	room.SetInput(shooter, PlayerInput{Yaw: 0, Pitch: 0})
	room.Shoot(shooter, room.Time+10)

	fired := lastShotFired(room.DrainEvents())
	if fired.FiredAt != room.Time {
		t.Fatalf("expected future fire time to use room time %f, got %f", room.Time, fired.FiredAt)
	}
}

func TestSegmentAABBHitReportsEntryFraction(t *testing.T) {
	fraction, ok := segmentAABBHit(
		Vec3{X: 0, Y: 0, Z: 0},
		Vec3{X: 0, Y: 0, Z: 10},
		AABB{Min: Vec3{X: -1, Y: -1, Z: 4}, Max: Vec3{X: 1, Y: 1, Z: 6}},
	)
	if !ok {
		t.Fatal("expected segment hit")
	}
	if fraction < 0.39 || fraction > 0.41 {
		t.Fatalf("expected entry fraction around 0.4, got %f", fraction)
	}
}

func TestRoundResetEmitsMatchEventsAndClearsScores(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, _ := room.Join("Player")
	player := room.players[id]
	player.Score = 150
	player.Kills = 1
	player.Deaths = 2
	player.Streak = 5
	room.Time = room.RoundEndsAt
	room.Step(1.0 / TickRate)

	snapshot := room.Snapshot()
	if snapshot.Phase != PhaseIntermission {
		t.Fatalf("expected intermission after round end, got phase=%q", snapshot.Phase)
	}
	if snapshot.Round != 1 {
		t.Fatalf("expected round 1 during intermission, got %d", snapshot.Round)
	}
	playerSnapshot, ok := room.Player(id)
	if !ok {
		t.Fatal("player missing after round end")
	}
	if playerSnapshot.Score != 150 || playerSnapshot.Kills != 1 || playerSnapshot.Streak != 5 {
		t.Fatalf("expected stats preserved during intermission, got score=%d kills=%d streak=%d", playerSnapshot.Score, playerSnapshot.Kills, playerSnapshot.Streak)
	}

	events := room.DrainEvents()
	var ended bool
	for _, event := range events {
		if event.Type == "match_ended" {
			ended = true
		}
	}
	if !ended {
		t.Fatalf("expected match_ended event during intermission, got %+v", events)
	}

	finishIntermission(room)

	snapshot = room.Snapshot()
	if snapshot.Round != 2 {
		t.Fatalf("expected round 2 after intermission, got %d", snapshot.Round)
	}
	if snapshot.Phase != PhasePlaying {
		t.Fatalf("expected playing phase after intermission, got %q", snapshot.Phase)
	}
	playerSnapshot, ok = room.Player(id)
	if !ok {
		t.Fatal("player missing after round reset")
	}
	if playerSnapshot.Score != 0 || playerSnapshot.Kills != 0 || playerSnapshot.Deaths != 0 || playerSnapshot.Streak != 0 {
		t.Fatalf("expected reset stats, got score=%d kills=%d deaths=%d streak=%d", playerSnapshot.Score, playerSnapshot.Kills, playerSnapshot.Deaths, playerSnapshot.Streak)
	}

	events = room.DrainEvents()
	var started bool
	for _, event := range events {
		if event.Type == "match_started" {
			started = true
		}
	}
	if !started {
		t.Fatalf("expected match_started after intermission, got %+v", events)
	}
}

func TestRoundResetAssignsDistinctSpawnPositions(t *testing.T) {
	arena := DefaultArena()
	arena.Obstacles = nil
	arena.Portals = nil
	arena.Spawns = []Vec3{
		{X: -20, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 0},
		{X: 20, Y: 0, Z: 0},
	}
	room := NewRoom(arena)
	first, _ := room.Join("First")
	second, _ := room.Join("Second")
	room.Time = room.RoundEndsAt
	room.Step(1.0 / TickRate)
	finishIntermission(room)

	firstPlayer, _ := room.Player(first)
	secondPlayer, _ := room.Player(second)
	if firstPlayer.Position == secondPlayer.Position {
		t.Fatalf("expected distinct round reset spawns, both got %+v", firstPlayer.Position)
	}
}

func lastShotResolved(events []Event) ShotResolvedEvent {
	var resolved ShotResolvedEvent
	for _, event := range events {
		if event.Type != "shot_resolved" {
			continue
		}
		if event.ShotResolved != nil {
			resolved = *event.ShotResolved
		}
	}
	return resolved
}

func lastShotFired(events []Event) ShotFiredEvent {
	var fired ShotFiredEvent
	for _, event := range events {
		if event.Type != "shot_fired" {
			continue
		}
		if event.ShotFired != nil {
			fired = *event.ShotFired
		}
	}
	return fired
}

func lastShotRejected(events []Event) ShotResolvedEvent {
	var rejected ShotResolvedEvent
	for _, event := range events {
		if event.Type != "shot_rejected" {
			continue
		}
		if event.ShotResolved != nil {
			rejected = *event.ShotResolved
		}
	}
	return rejected
}

func finishIntermission(room *Room) {
	room.Time = room.IntermissionEndsAt
	room.Step(1.0 / TickRate)
}

func TestIntermissionFreezesGameplay(t *testing.T) {
	room := NewRoom(DefaultArena())
	id, _ := room.Join("Player")
	player := room.players[id]
	player.Score = 200
	room.Time = room.RoundEndsAt
	room.Step(1.0 / TickRate)

	posBefore := player.Pos
	player.Input.Forward = true
	outcome := room.SetInputDetailed(id, player.Input)
	if outcome.Accepted {
		t.Fatal("expected input rejected during intermission")
	}
	if outcome.RejectReason != InputRejectIntermission {
		t.Fatalf("expected intermission reject reason, got %q", outcome.RejectReason)
	}
	room.Step(1.0 / TickRate)
	if player.Pos != posBefore {
		t.Fatalf("expected player frozen during intermission, moved from %+v to %+v", posBefore, player.Pos)
	}
	shootOutcome := room.ShootDetailed(id, room.Time)
	if shootOutcome.Accepted {
		t.Fatal("expected shoot rejected during intermission")
	}
	if shootOutcome.RejectReason != ShotRejectIntermission {
		t.Fatalf("expected intermission shoot reject, got %q", shootOutcome.RejectReason)
	}
}

func distance(a, b Vec3) float32 {
	return a.Sub(b).Len()
}
