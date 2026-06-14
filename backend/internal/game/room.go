package game

import (
	"math"
	"sort"
	"strings"
)

type Room struct {
	Arena              Arena
	Time               float64
	RoundEndsAt        float64
	IntermissionEndsAt float64
	Phase              Phase
	Round              int

	players    map[PlayerID]*Player
	history    map[PlayerID]PlayerHistory
	shots      map[ShotID]*Shot
	events     []Event
	nextPlayer PlayerID
	nextShot   ShotID
	spawnIndex int
}

func NewRoom(arena Arena) *Room {
	if len(arena.Spawns) == 0 {
		arena = DefaultArena()
	}
	room := &Room{
		Arena:       arena,
		Round:       1,
		Phase:       PhasePlaying,
		RoundEndsAt: RoundSeconds,
		players:     make(map[PlayerID]*Player),
		history:     make(map[PlayerID]PlayerHistory),
		shots:       make(map[ShotID]*Shot),
		nextPlayer:  1,
		nextShot:    1,
	}
	room.events = append(room.events, Event{
		Type:         "match_started",
		Time:         room.Time,
		MatchStarted: &MatchStartedEvent{Round: room.Round, RoundEndsAt: room.RoundEndsAt},
	})
	return room
}

func (r *Room) Join(name string) (PlayerID, bool) {
	outcome := r.JoinDetailed(name, "")
	return outcome.PlayerID, outcome.Accepted
}

func (r *Room) JoinWithAvatar(name string, avatarID AvatarID) (PlayerID, bool) {
	outcome := r.JoinDetailed(name, avatarID)
	return outcome.PlayerID, outcome.Accepted
}

func (r *Room) JoinDetailed(name string, avatarID AvatarID) JoinOutcome {
	if r.humanCount() >= MaxPlayers {
		return JoinOutcome{RejectReason: JoinRejectRoomFull}
	}
	id := r.nextPlayer
	r.nextPlayer++
	player := newPlayer(id, sanitizeName(name), sanitizeAvatarID(avatarID), r.chooseSpawn(0), false, BotNone)
	r.players[id] = player
	r.history[id] = NewPlayerHistory()
	r.recordSample(player)
	r.events = append(r.events, Event{
		Type:         "player_joined",
		Time:         r.Time,
		PlayerJoined: &PlayerJoinedEvent{Player: snapshotPlayer(player)},
	})
	r.manageBots()
	return JoinOutcome{PlayerID: id, Accepted: true}
}

func (r *Room) Leave(id PlayerID) bool {
	return r.LeaveWithReason(id, LeaveReasonLeft)
}

func (r *Room) LeaveWithReason(id PlayerID, reason LeaveReason) bool {
	if _, ok := r.players[id]; !ok {
		return false
	}
	reason = sanitizeLeaveReason(reason)
	r.removeShotsForPlayer(id)
	delete(r.players, id)
	delete(r.history, id)
	r.events = append(r.events, Event{
		Type:       "player_left",
		Time:       r.Time,
		PlayerLeft: &PlayerLeftEvent{Player: id, Reason: reason},
	})
	r.manageBots()
	return true
}

func (r *Room) ResetMatch() Snapshot {
	r.Time = 0
	r.Round = 1
	r.Phase = PhasePlaying
	r.RoundEndsAt = RoundSeconds
	r.IntermissionEndsAt = 0
	r.shots = make(map[ShotID]*Shot)
	r.history = make(map[PlayerID]PlayerHistory, len(r.players))
	r.nextShot = 1
	r.spawnIndex = 0
	r.events = nil

	positions := r.roundSpawnPositions()
	for id, player := range r.players {
		player.Pos = positions[id]
		player.Vel = Vec3{}
		player.Yaw = 0
		player.Pitch = 0
		player.Input = PlayerInput{}
		player.OnGround = true
		player.Health = MaxHealth
		player.Alive = true
		player.Score = 0
		player.Kills = 0
		player.Deaths = 0
		player.Streak = 0
		player.LastShotAt = newShotTimes(-ReloadDelay)
		player.clearCharge()
		player.RespawnAt = 0
		player.BotNextAt = 0
		if player.BotKind == BotMoving {
			player.BotNextAt = r.Time
		}
		r.history[id] = NewPlayerHistory()
		r.recordSample(player)
	}
	r.events = append(r.events, Event{
		Type:         "match_started",
		Time:         r.Time,
		MatchStarted: &MatchStartedEvent{Round: r.Round, RoundEndsAt: r.RoundEndsAt},
	})
	return r.Snapshot()
}

func (r *Room) SetInput(id PlayerID, input PlayerInput) bool {
	return r.SetInputDetailed(id, input).Accepted
}

func (r *Room) SetInputDetailed(id PlayerID, input PlayerInput) InputOutcome {
	player := r.players[id]
	if player == nil {
		return InputOutcome{Sequence: input.Sequence, RejectReason: InputRejectInvalidPlayer}
	}
	if player.IsBot {
		return InputOutcome{Sequence: input.Sequence, RejectReason: InputRejectBot}
	}
	if r.Phase == PhaseIntermission {
		return InputOutcome{Sequence: input.Sequence, RejectReason: InputRejectIntermission}
	}
	if input.Sequence != 0 && player.Input.Sequence != 0 && sequenceOlder(input.Sequence, player.Input.Sequence) {
		return InputOutcome{Sequence: input.Sequence, RejectReason: InputRejectStale}
	}
	player.Input = sanitizeInput(input, player.Input)
	if player.Charging && effectiveWeapon(player) != player.ChargingWeapon {
		player.clearCharge()
	}
	return InputOutcome{Accepted: true, Sequence: player.Input.Sequence}
}

func (r *Room) Shoot(id PlayerID, estimatedFireTime float64) (ShotID, bool) {
	outcome := r.ShootDetailed(id, estimatedFireTime)
	return outcome.ShotID, outcome.Accepted
}

func (r *Room) ShootDetailed(id PlayerID, estimatedFireTime float64) ShootOutcome {
	player := r.players[id]
	if player == nil {
		r.recordShotRejected(id, ShotRejectInvalidPlayer, Vec3{}, 0)
		return ShootOutcome{RejectReason: ShotRejectInvalidPlayer}
	}
	if r.Phase == PhaseIntermission {
		r.recordShotRejected(id, ShotRejectIntermission, player.Pos, player.reloadReadyAt(effectiveWeapon(player)))
		return ShootOutcome{RejectReason: ShotRejectIntermission}
	}
	weapon := effectiveWeapon(player)
	if !player.Alive {
		r.recordShotRejected(id, ShotRejectNotAlive, player.Pos, player.reloadReadyAt(weapon))
		return ShootOutcome{RejectReason: ShotRejectNotAlive}
	}
	if r.Time < player.reloadReadyAt(weapon) {
		reloadReadyAt := player.reloadReadyAt(weapon)
		r.recordShotRejected(id, ShotRejectReload, player.Pos, reloadReadyAt)
		return ShootOutcome{RejectReason: ShotRejectReload, ReloadReadyAt: reloadReadyAt}
	}
	def := weaponDef(weapon)
	if def.ChargeSeconds > 0 {
		r.recordShotRejected(id, ShotRejectChargeRequired, player.Pos, player.reloadReadyAt(weapon))
		return ShootOutcome{RejectReason: ShotRejectChargeRequired, ReloadReadyAt: player.reloadReadyAt(weapon)}
	}

	return r.fireWeapon(player, weapon, estimatedFireTime)
}

func (r *Room) BeginCharge(id PlayerID) ShootOutcome {
	player := r.players[id]
	if player == nil {
		r.recordShotRejected(id, ShotRejectInvalidPlayer, Vec3{}, 0)
		return ShootOutcome{RejectReason: ShotRejectInvalidPlayer}
	}
	if r.Phase == PhaseIntermission {
		r.recordShotRejected(id, ShotRejectIntermission, player.Pos, player.reloadReadyAt(effectiveWeapon(player)))
		return ShootOutcome{RejectReason: ShotRejectIntermission}
	}
	weapon := effectiveWeapon(player)
	if !player.Alive {
		r.recordShotRejected(id, ShotRejectNotAlive, player.Pos, player.reloadReadyAt(weapon))
		return ShootOutcome{RejectReason: ShotRejectNotAlive}
	}
	if r.Time < player.reloadReadyAt(weapon) {
		reloadReadyAt := player.reloadReadyAt(weapon)
		r.recordShotRejected(id, ShotRejectReload, player.Pos, reloadReadyAt)
		return ShootOutcome{RejectReason: ShotRejectReload, ReloadReadyAt: reloadReadyAt}
	}
	def := weaponDef(weapon)
	if def.ChargeSeconds <= 0 {
		return ShootOutcome{Accepted: true}
	}

	player.Charging = true
	player.ChargingWeapon = weapon
	player.ChargeStartedAt = r.Time
	return ShootOutcome{Accepted: true}
}

func (r *Room) ReleaseCharge(id PlayerID, estimatedFireTime float64) ShootOutcome {
	player := r.players[id]
	if player == nil {
		r.recordShotRejected(id, ShotRejectInvalidPlayer, Vec3{}, 0)
		return ShootOutcome{RejectReason: ShotRejectInvalidPlayer}
	}
	if r.Phase == PhaseIntermission {
		player.clearCharge()
		r.recordShotRejected(id, ShotRejectIntermission, player.Pos, player.reloadReadyAt(effectiveWeapon(player)))
		return ShootOutcome{RejectReason: ShotRejectIntermission}
	}
	weapon := effectiveWeapon(player)
	if !player.Alive {
		player.clearCharge()
		r.recordShotRejected(id, ShotRejectNotAlive, player.Pos, player.reloadReadyAt(weapon))
		return ShootOutcome{RejectReason: ShotRejectNotAlive}
	}
	if !player.Charging || player.ChargingWeapon != weapon {
		player.clearCharge()
		return ShootOutcome{Accepted: true}
	}

	def := weaponDef(weapon)
	if def.ChargeSeconds <= 0 || r.Time-player.ChargeStartedAt < def.ChargeSeconds {
		player.clearCharge()
		return ShootOutcome{Accepted: true}
	}
	if r.Time < player.reloadReadyAt(weapon) {
		player.clearCharge()
		reloadReadyAt := player.reloadReadyAt(weapon)
		r.recordShotRejected(id, ShotRejectReload, player.Pos, reloadReadyAt)
		return ShootOutcome{RejectReason: ShotRejectReload, ReloadReadyAt: reloadReadyAt}
	}

	player.clearCharge()
	return r.fireWeapon(player, weapon, estimatedFireTime)
}

func (r *Room) CancelCharge(id PlayerID) ShootOutcome {
	player := r.players[id]
	if player == nil {
		return ShootOutcome{RejectReason: ShotRejectInvalidPlayer}
	}
	player.clearCharge()
	return ShootOutcome{Accepted: true}
}

func (r *Room) fireWeapon(player *Player, weapon uint8, estimatedFireTime float64) ShootOutcome {
	fireTime := r.sanitizeFireTime(estimatedFireTime)

	player.Yaw = player.Input.Yaw
	player.Pitch = player.Input.Pitch
	originPos := player.Pos
	if fireTime < r.Time {
		if h, ok := r.history[player.ID]; ok {
			if sample, ok := h.At(fireTime); ok {
				originPos = sample.Pos
			}
		}
	}
	def := weaponDef(weapon)
	origin := originPos.Add(Vec3{Y: EyeHeight})
	direction := DirectionFromAngles(player.Input.Yaw, player.Input.Pitch)
	projectileSpeed := def.ProjectileSpeed
	if player.Input.Scoped && def.ScopedRangeMul > 1 {
		projectileSpeed *= def.ScopedRangeMul
	}
	velocity := direction.Mul(projectileSpeed)
	shotID := r.nextShot
	r.nextShot++
	player.LastShotAt[weapon] = r.Time
	applySelfLaunch(player, def, direction)

	shot := &Shot{
		ID:       shotID,
		Shooter:  player.ID,
		Origin:   origin,
		Velocity: velocity,
		FiredAt:  fireTime,
		LastTime: fireTime,
		MaxAge:   def.MaxAge,
		Weapon:   weapon,
	}
	r.events = append(r.events, Event{
		Type:      "shot_fired",
		Time:      r.Time,
		ShotFired: &ShotFiredEvent{ShotID: shotID, Shooter: player.ID, Origin: origin, Velocity: velocity, FiredAt: fireTime, Weapon: weapon},
	})

	if def.Kind == KindHitscan || def.Kind == KindMelee {
		switch {
		case def.Kind == KindMelee:
			r.resolveMeleeCone(shot, origin, direction, fireTime)
		case def.PelletCount > 1:
			r.resolveShotgun(shot, origin, direction, fireTime)
		default:
			r.resolveHitscan(shot, origin, direction, fireTime)
		}
		return ShootOutcome{ShotID: shotID, Accepted: true}
	}

	r.shots[shotID] = shot
	if fireTime < r.Time {
		r.advanceShot(shot, r.Time)
	}
	return ShootOutcome{ShotID: shotID, Accepted: true}
}

func (p *Player) clearCharge() {
	p.Charging = false
	p.ChargingWeapon = 0
	p.ChargeStartedAt = 0
}

func (r *Room) recordShotRejected(id PlayerID, reason ShotRejectReason, position Vec3, reloadReadyAt float64) {
	r.events = append(r.events, Event{
		Type: "shot_rejected",
		Time: r.Time,
		ShotResolved: &ShotResolvedEvent{
			Shooter:       id,
			Result:        ShotRejected,
			Position:      position,
			ImpactTime:    r.Time,
			RejectReason:  reason,
			ReloadReadyAt: reloadReadyAt,
		},
	})
}

func (r *Room) Step(dt float64) {
	if dt <= 0 {
		return
	}
	r.Time += dt
	if r.Phase == PhaseIntermission {
		r.processRound()
		return
	}
	r.updateBots()
	for _, player := range r.players {
		if player.Alive {
			stepPlayer(player, r.Arena, float32(dt))
		}
		r.recordSample(player)
	}
	for _, shot := range r.shots {
		r.advanceShot(shot, r.Time)
	}
	for id, shot := range r.shots {
		if shot.Resolved {
			delete(r.shots, id)
		}
	}
	r.processRespawns()
	r.processRound()
}

func (r *Room) Snapshot() Snapshot {
	players := make([]PlayerSnapshot, 0, len(r.players))
	for _, player := range r.players {
		players = append(players, snapshotPlayer(player))
	}
	sort.Slice(players, func(i, j int) bool { return players[i].ID < players[j].ID })
	standings := make([]PlayerSnapshot, len(players))
	copy(standings, players)
	sortStandings(standings)
	shots := make([]ShotSnapshot, 0, len(r.shots))
	for _, shot := range r.shots {
		if shot.Resolved {
			continue
		}
		shots = append(shots, snapshotShot(shot, r.Time))
	}
	sort.Slice(shots, func(i, j int) bool { return shots[i].ShotID < shots[j].ShotID })
	return Snapshot{
		Time:             r.Time,
		Round:            r.Round,
		Phase:            r.Phase,
		RoundTime:        roundTime(r),
		IntermissionTime: intermissionTime(r),
		Players:          players,
		Standings:        standings,
		Shots:            shots,
		ActiveShots:      len(shots),
	}
}

func roundTime(r *Room) float64 {
	if r.Phase != PhasePlaying {
		return 0
	}
	return math.Max(0, r.RoundEndsAt-r.Time)
}

func intermissionTime(r *Room) float64 {
	if r.Phase != PhaseIntermission {
		return 0
	}
	return math.Max(0, r.IntermissionEndsAt-r.Time)
}

func (r *Room) Stats() RoomStats {
	stats := RoomStats{
		Time:          r.Time,
		Round:         r.Round,
		RoundTime:     roundTime(r),
		Players:       len(r.players),
		ActiveShots:   len(r.shots),
		PendingEvents: len(r.events),
	}
	for _, player := range r.players {
		if player.IsBot {
			stats.Bots++
		} else {
			stats.Humans++
		}
		if player.Alive {
			stats.Alive++
		}
	}
	return stats
}

func (r *Room) processRound() {
	switch r.Phase {
	case PhasePlaying:
		if r.Time < r.RoundEndsAt {
			return
		}
		standings := r.Snapshot().Standings
		r.shots = make(map[ShotID]*Shot)
		r.Phase = PhaseIntermission
		r.IntermissionEndsAt = r.Time + IntermissionSeconds
		r.events = append(r.events, Event{
			Type:       "match_ended",
			Time:       r.Time,
			MatchEnded: &MatchEndedEvent{Round: r.Round, Standings: standings},
		})
	case PhaseIntermission:
		if r.Time < r.IntermissionEndsAt {
			return
		}
		r.startNextRound()
	}
}

func (r *Room) startNextRound() {
	r.Round++
	r.Phase = PhasePlaying
	r.RoundEndsAt = r.Time + RoundSeconds
	r.IntermissionEndsAt = 0
	r.shots = make(map[ShotID]*Shot)
	positions := r.roundSpawnPositions()
	for _, player := range r.players {
		player.Pos = positions[player.ID]
		player.Vel = Vec3{}
		player.Health = MaxHealth
		player.Alive = true
		player.OnGround = true
		player.Score = 0
		player.Kills = 0
		player.Deaths = 0
		player.Streak = 0
		player.RespawnAt = 0
		player.LastShotAt = newShotTimes(r.Time - ReloadDelay)
		player.clearCharge()
		r.recordSample(player)
	}
	r.events = append(r.events, Event{
		Type:         "match_started",
		Time:         r.Time,
		MatchStarted: &MatchStartedEvent{Round: r.Round, RoundEndsAt: r.RoundEndsAt},
	})
}

func (r *Room) roundSpawnPositions() map[PlayerID]Vec3 {
	ids := make([]PlayerID, 0, len(r.players))
	for id := range r.players {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	positions := make(map[PlayerID]Vec3, len(ids))
	occupied := make([]Vec3, 0, len(ids))
	for _, id := range ids {
		positions[id] = r.chooseSpawnAgainst(occupied)
		occupied = append(occupied, positions[id])
	}
	return positions
}

func (r *Room) DrainEvents() []Event {
	events := r.events
	r.events = nil
	return events
}

func (r *Room) Chat(id PlayerID, text string) bool {
	player := r.players[id]
	if player == nil {
		return false
	}
	clean := sanitizeChatText(text)
	if clean == "" {
		return false
	}
	r.events = append(r.events, Event{
		Type: "chat",
		Time: r.Time,
		Chat: &ChatEvent{Player: id, Name: player.Name, Text: clean},
	})
	return true
}

func sanitizeChatText(text string) string {
	text = strings.TrimSpace(text)
	var b strings.Builder
	for _, r := range text {
		if r >= 0x20 && r != 0x7f {
			b.WriteRune(r)
		}
	}
	clean := strings.TrimSpace(b.String())
	if len(clean) > maxChatTextLength {
		clean = clean[:maxChatTextLength]
	}
	return clean
}

func (r *Room) removeShotsForPlayer(id PlayerID) {
	for shotID, shot := range r.shots {
		if shot.Shooter == id {
			delete(r.shots, shotID)
		}
	}
}

func (r *Room) Player(id PlayerID) (PlayerSnapshot, bool) {
	player := r.players[id]
	if player == nil {
		return PlayerSnapshot{}, false
	}
	return snapshotPlayer(player), true
}

func newPlayer(id PlayerID, name string, avatarID AvatarID, pos Vec3, isBot bool, kind BotKind) *Player {
	return &Player{
		ID:         id,
		Name:       name,
		AvatarID:   sanitizeAvatarID(avatarID),
		Pos:        pos,
		OnGround:   true,
		Health:     MaxHealth,
		Alive:      true,
		LastShotAt: newShotTimes(-ReloadDelay),
		IsBot:      isBot,
		BotKind:    kind,
	}
}

func snapshotPlayer(p *Player) PlayerSnapshot {
	return PlayerSnapshot{
		ID:            p.ID,
		Name:          p.Name,
		AvatarID:      p.AvatarID,
		Position:      p.Pos,
		Velocity:      p.Vel,
		Yaw:           p.Yaw,
		Pitch:         p.Pitch,
		Scoped:        p.Input.Scoped,
		OnGround:      p.OnGround,
		Health:        p.Health,
		Alive:         p.Alive,
		RespawnAt:     p.RespawnAt,
		ReloadReadyAt: p.reloadReadyAt(effectiveWeapon(p)),
		Score:         p.Score,
		Kills:         p.Kills,
		Deaths:        p.Deaths,
		Streak:        p.Streak,
		Weapon:        effectiveWeapon(p),
		Sequence:      p.Input.Sequence,
		IsBot:         p.IsBot,
	}
}

func snapshotShot(shot *Shot, roomTime float64) ShotSnapshot {
	return ShotSnapshot{
		ShotID:   shot.ID,
		Shooter:  shot.Shooter,
		Origin:   shot.Origin,
		Velocity: shot.Velocity,
		Position: shotPosition(shot, roomTime),
		FiredAt:  shot.FiredAt,
		MaxAge:   shot.MaxAge,
		Weapon:   shot.Weapon,
	}
}

func sortStandings(standings []PlayerSnapshot) {
	sort.Slice(standings, func(i, j int) bool {
		if standings[i].Score != standings[j].Score {
			return standings[i].Score > standings[j].Score
		}
		if standings[i].Kills != standings[j].Kills {
			return standings[i].Kills > standings[j].Kills
		}
		if standings[i].Deaths != standings[j].Deaths {
			return standings[i].Deaths < standings[j].Deaths
		}
		if standings[i].Name != standings[j].Name {
			return standings[i].Name < standings[j].Name
		}
		return standings[i].ID < standings[j].ID
	})
}

func (r *Room) chooseSpawn(forPlayer PlayerID) Vec3 {
	best := Vec3{}
	bestScore := float32(-1)
	found := false

	for i := 0; i < len(r.Arena.Spawns); i++ {
		spawn := r.Arena.Spawns[(r.spawnIndex+i)%len(r.Arena.Spawns)]
		if !r.Arena.validSpawn(spawn) {
			continue
		}
		score := r.spawnScore(spawn, forPlayer)
		if !found || score > bestScore {
			best = spawn
			bestScore = score
			found = true
		}
	}

	r.spawnIndex++
	if found {
		return best
	}
	return clampToArena(r.Arena.Spawns[(r.spawnIndex-1)%len(r.Arena.Spawns)], r.Arena)
}

func (r *Room) chooseSpawnAgainst(occupied []Vec3) Vec3 {
	best := Vec3{}
	bestScore := float32(-1)
	found := false

	for i := 0; i < len(r.Arena.Spawns); i++ {
		spawn := r.Arena.Spawns[(r.spawnIndex+i)%len(r.Arena.Spawns)]
		if !r.Arena.validSpawn(spawn) {
			continue
		}
		score := minDistanceSquared(spawn, occupied)
		if !found || score > bestScore {
			best = spawn
			bestScore = score
			found = true
		}
	}

	r.spawnIndex++
	if found {
		return best
	}
	return clampToArena(r.Arena.Spawns[(r.spawnIndex-1)%len(r.Arena.Spawns)], r.Arena)
}

func (r *Room) spawnScore(spawn Vec3, forPlayer PlayerID) float32 {
	minDistance := float32(1 << 30)
	hasOther := false
	for id, player := range r.players {
		if id == forPlayer || !player.Alive {
			continue
		}
		hasOther = true
		distance := DistanceSquared(spawn, player.Pos)
		if distance < minDistance {
			minDistance = distance
		}
	}
	if !hasOther {
		return float32(r.spawnIndex)
	}
	return minDistance
}

func minDistanceSquared(pos Vec3, others []Vec3) float32 {
	if len(others) == 0 {
		return float32(1 << 30)
	}
	minDistance := float32(1 << 30)
	for _, other := range others {
		distance := DistanceSquared(pos, other)
		if distance < minDistance {
			minDistance = distance
		}
	}
	return minDistance
}

func (r *Room) recordSample(p *Player) {
	h := r.history[p.ID]
	h.Add(PlayerSample{
		Time:   r.Time,
		Pos:    p.Pos,
		Yaw:    p.Yaw,
		Pitch:  p.Pitch,
		Alive:  p.Alive,
		Health: p.Health,
	})
	r.history[p.ID] = h
}

func sanitizeName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > 15 {
		name = name[:15]
	}
	var b strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ' ' {
			b.WriteRune(r)
		}
	}
	clean := strings.TrimSpace(b.String())
	if clean == "" {
		return "Anonymous"
	}
	return clean
}

func sanitizeAvatarID(avatarID AvatarID) AvatarID {
	for _, available := range AvailableAvatars {
		if avatarID == available {
			return avatarID
		}
	}
	return AvatarRobotExpressive
}

func sanitizeLeaveReason(reason LeaveReason) LeaveReason {
	switch reason {
	case LeaveReasonLeft, LeaveReasonDisconnected, LeaveReasonIdleTimeout, LeaveReasonRateLimited, LeaveReasonMessageTooLarge, LeaveReasonPracticeRemoved:
		return reason
	default:
		return LeaveReasonDisconnected
	}
}

func sanitizeInput(input PlayerInput, previous PlayerInput) PlayerInput {
	if !finite32(input.Yaw) {
		input.Yaw = previous.Yaw
	}
	if !finite32(input.Pitch) {
		input.Pitch = previous.Pitch
	}
	input.Yaw = normalizeAngle(input.Yaw)
	input.Pitch = clamp(input.Pitch, -math.Pi/2, math.Pi/2)
	if !weaponExists(input.Weapon) {
		input.Weapon = WeaponRifle
	}
	return input
}

func (r *Room) sanitizeFireTime(estimatedFireTime float64) float64 {
	if !finite64(estimatedFireTime) || estimatedFireTime <= 0 || estimatedFireTime > r.Time {
		return r.Time
	}
	if r.Time-estimatedFireTime > MaxRewindSeconds {
		return r.Time - MaxRewindSeconds
	}
	return estimatedFireTime
}

func finite32(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

func finite64(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func normalizeAngle(value float32) float32 {
	full := float32(2 * math.Pi)
	for value > math.Pi {
		value -= full
	}
	for value < -math.Pi {
		value += full
	}
	return value
}

func clamp(value float32, minValue, maxValue float64) float32 {
	min32 := float32(minValue)
	max32 := float32(maxValue)
	if value < min32 {
		return min32
	}
	if value > max32 {
		return max32
	}
	return value
}

func sequenceOlder(incoming, current uint32) bool {
	return int32(incoming-current) < 0
}

func (r *Room) humanCount() int {
	count := 0
	for _, player := range r.players {
		if !player.IsBot {
			count++
		}
	}
	return count
}
