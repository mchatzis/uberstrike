package game

import "math"

const (
	movingBotID           PlayerID = 1_000_001
	stationaryBotID       PlayerID = 1_000_002
	jumpingBotID          PlayerID = 1_000_003
	movingBotTurnInterval          = 5.0
)

func (r *Room) manageBots() {
	humans := r.humanCount()
	if humans == 1 {
		if r.players[stationaryBotID] == nil {
			bot := newPlayer(stationaryBotID, "Stationary bot", AvatarXBot, r.chooseSpawn(stationaryBotID), true, BotStationary)
			r.players[bot.ID] = bot
			r.history[bot.ID] = NewPlayerHistory()
			r.recordSample(bot)
			r.events = append(r.events, Event{
				Type:         "player_joined",
				Time:         r.Time,
				PlayerJoined: &PlayerJoinedEvent{Player: snapshotPlayer(bot)},
			})
		}
		if r.players[movingBotID] == nil {
			bot := newPlayer(movingBotID, "Practice bot", AvatarRobotExpressive, r.chooseSpawn(movingBotID), true, BotMoving)
			bot.BotNextAt = r.Time
			r.players[bot.ID] = bot
			r.history[bot.ID] = NewPlayerHistory()
			r.recordSample(bot)
			r.events = append(r.events, Event{
				Type:         "player_joined",
				Time:         r.Time,
				PlayerJoined: &PlayerJoinedEvent{Player: snapshotPlayer(bot)},
			})
		}
		if r.players[jumpingBotID] == nil {
			bot := newPlayer(jumpingBotID, "Jumping bot", AvatarRobotExpressive, r.chooseSpawn(jumpingBotID), true, BotJumping)
			bot.BotNextAt = r.Time
			r.players[bot.ID] = bot
			r.history[bot.ID] = NewPlayerHistory()
			r.recordSample(bot)
			r.events = append(r.events, Event{
				Type:         "player_joined",
				Time:         r.Time,
				PlayerJoined: &PlayerJoinedEvent{Player: snapshotPlayer(bot)},
			})
		}
		return
	}

	if humans != 1 {
		r.removePracticeBot(stationaryBotID)
		r.removePracticeBot(movingBotID)
		r.removePracticeBot(jumpingBotID)
	}
}

func (r *Room) removePracticeBot(id PlayerID) {
	if r.players[id] == nil {
		return
	}
	delete(r.players, id)
	delete(r.history, id)
	r.events = append(r.events, Event{
		Type:       "player_left",
		Time:       r.Time,
		PlayerLeft: &PlayerLeftEvent{Player: id, Reason: LeaveReasonPracticeRemoved},
	})
}

func (r *Room) updateBots() {
	for _, player := range r.players {
		if !player.IsBot || !player.Alive {
			continue
		}
		switch player.BotKind {
		case BotStationary:
			player.Input = PlayerInput{Yaw: player.Yaw, Pitch: player.Pitch}
		case BotMoving, BotJumping:
			if r.Time >= player.BotNextAt {
				player.Yaw += float32(math.Pi / 2)
				player.Input = PlayerInput{Forward: true, Yaw: player.Yaw}
				player.BotNextAt = r.Time + movingBotTurnInterval
			}
			// Forward heads along (sinYaw, cosYaw). Only reverse when actually moving
			// into a wall, so the bot turns around once instead of flipping every tick
			// while it lingers in the border zone.
			sinYaw := float32(math.Sin(float64(player.Yaw)))
			cosYaw := float32(math.Cos(float64(player.Yaw)))
			headingIntoWall := (player.Pos.X < r.Arena.Bounds.Min.X+10 && sinYaw < 0) ||
				(player.Pos.X > r.Arena.Bounds.Max.X-10 && sinYaw > 0) ||
				(player.Pos.Z < r.Arena.Bounds.Min.Z+10 && cosYaw < 0) ||
				(player.Pos.Z > r.Arena.Bounds.Max.Z-10 && cosYaw > 0)
			if headingIntoWall {
				player.Yaw += float32(math.Pi)
				player.Input.Yaw = player.Yaw
			}
			// Hop whenever grounded so it presents a continuously bobbing target.
			if player.BotKind == BotJumping {
				player.Input.Jump = player.OnGround
			}
		}
	}
}
