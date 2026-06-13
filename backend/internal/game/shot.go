package game

type segmentShotHit struct {
	result   ShotResult
	target   PlayerID
	fraction float32
}

type hitOutcome struct {
	damage       int
	targetHealth int
	killed       bool
	scoreAwarded int
}

func (r *Room) advanceShot(shot *Shot, targetTime float64) {
	if shot.Resolved {
		return
	}
	endAge := targetTime - shot.FiredAt
	if endAge > shot.MaxAge {
		endTime := shot.FiredAt + shot.MaxAge
		position := shotPosition(shot, endTime)
		r.resolveShot(shot, ShotExpired, 0, position, hitOutcome{}, endTime)
		return
	}
	if targetTime <= shot.LastTime {
		return
	}

	step := 1.0 / float64(TickRate)
	for t0 := shot.LastTime; t0 < targetTime; {
		t1 := t0 + step
		if t1 > targetTime {
			t1 = targetTime
		}
		start := shotPosition(shot, t0)
		end := shotPosition(shot, t1)

		if hit, ok := r.nearestShotHit(shot, start, end, t1); ok {
			position := pointAlongSegment(start, end, hit.fraction)
			impactTime := t0 + float64(hit.fraction)*(t1-t0)
			outcome := hitOutcome{}
			if hit.target != 0 {
				outcome = r.applyHit(shot.ID, shot.Shooter, hit.target, shot.Weapon, hit.result, position)
			}
			r.resolveShot(shot, hit.result, hit.target, position, outcome, impactTime)
			return
		}
		t0 = t1
	}
	shot.LastTime = targetTime
}

func shotPosition(shot *Shot, absoluteTime float64) Vec3 {
	t := float32(absoluteTime - shot.FiredAt)
	g := Gravity * weaponDef(shot.Weapon).GravityScale
	return shot.Origin.Add(shot.Velocity.Mul(t)).Add(Vec3{Y: -0.5 * g * t * t})
}

func (r *Room) nearestShotHit(shot *Shot, start, end Vec3, sampleTime float64) (segmentShotHit, bool) {
	best := segmentShotHit{fraction: 2}
	if fraction, ok := r.segmentHitsWorld(start, end); ok {
		best = segmentShotHit{result: ShotHitWorld, fraction: fraction}
	}
	if playerHit, ok := r.segmentHitsPlayer(shot, start, end, sampleTime); ok && playerHit.fraction < best.fraction {
		best = playerHit
	}
	if best.fraction <= 1 {
		return best, true
	}
	return segmentShotHit{}, false
}

func (r *Room) segmentHitsWorld(start, end Vec3) (float32, bool) {
	best := float32(2)
	if fraction, ok := segmentAABBExit(start, end, r.Arena.Bounds); ok {
		best = fraction
	}
	for _, obstacle := range r.Arena.Obstacles {
		if fraction, ok := segmentAABBHit(start, end, obstacle); ok && fraction < best {
			best = fraction
		}
	}
	if best <= 1 {
		return best, true
	}
	return 0, false
}

func segmentAABBExit(start, end Vec3, bounds AABB) (float32, bool) {
	if !bounds.ContainsPoint(start) {
		return 0, true
	}
	if bounds.ContainsPoint(end) {
		return 0, false
	}
	dir := end.Sub(start)
	tExit := float32(1)
	axes := []struct {
		start float32
		dir   float32
		min   float32
		max   float32
	}{
		{start: start.X, dir: dir.X, min: bounds.Min.X, max: bounds.Max.X},
		{start: start.Y, dir: dir.Y, min: bounds.Min.Y, max: bounds.Max.Y},
		{start: start.Z, dir: dir.Z, min: bounds.Min.Z, max: bounds.Max.Z},
	}
	for _, axis := range axes {
		if axis.dir > 0 {
			t := (axis.max - axis.start) / axis.dir
			if t >= 0 && t < tExit {
				tExit = t
			}
		}
		if axis.dir < 0 {
			t := (axis.min - axis.start) / axis.dir
			if t >= 0 && t < tExit {
				tExit = t
			}
		}
	}
	return tExit, true
}

func (r *Room) segmentHitsPlayer(shot *Shot, start, end Vec3, sampleTime float64) (segmentShotHit, bool) {
	best := segmentShotHit{fraction: 2}
	for id, player := range r.players {
		if id == shot.Shooter || !player.Alive {
			continue
		}
		pos := player.Pos
		if sampleTime < r.Time {
			if h, ok := r.history[id]; ok {
				if sample, ok := h.At(sampleTime); ok {
					if !sample.Alive {
						continue
					}
					pos = sample.Pos
				}
			}
		}
		if fraction, ok := segmentAABBHit(start, end, playerHeadAABB(pos)); ok && fraction < best.fraction {
			best = segmentShotHit{result: ShotHitHead, target: id, fraction: fraction}
		}
		if fraction, ok := segmentAABBHit(start, end, playerBodyAABB(pos)); ok && fraction < best.fraction {
			best = segmentShotHit{result: ShotHitBody, target: id, fraction: fraction}
		}
	}
	if best.fraction <= 1 {
		return best, true
	}
	return segmentShotHit{}, false
}

func (r *Room) applyHit(shotID ShotID, shooterID, targetID PlayerID, weapon uint8, result ShotResult, position Vec3) hitOutcome {
	shooter := r.players[shooterID]
	target := r.players[targetID]
	if shooter == nil || target == nil || !target.Alive {
		return hitOutcome{}
	}
	def := weaponDef(weapon)
	damage := def.BodyDamage
	if result == ShotHitHead {
		damage = def.HeadDamage
	}
	target.Health -= damage
	outcome := hitOutcome{
		damage:       damage,
		targetHealth: target.Health,
	}
	if target.Health > 0 {
		return outcome
	}

	target.Health = 0
	outcome.targetHealth = 0
	outcome.killed = true
	target.Alive = false
	target.Vel = Vec3{}
	target.Deaths++
	target.Streak = 0
	target.RespawnAt = r.Time + RespawnDelay

	shooter.Kills++
	shooter.Streak++
	if result == ShotHitHead {
		shooter.Score += HeadKillScore
		outcome.scoreAwarded = HeadKillScore
	} else {
		shooter.Score += BodyKillScore
		outcome.scoreAwarded = BodyKillScore
	}
	r.events = append(r.events, Event{
		Type: "player_died",
		Time: r.Time,
		PlayerDied: &PlayerDiedEvent{
			Player:       targetID,
			Killer:       shooterID,
			ShotID:       shotID,
			Result:       result,
			Position:     position,
			RespawnAt:    target.RespawnAt,
			ScoreAwarded: outcome.scoreAwarded,
			KillerScore:  shooter.Score,
			KillerStreak: shooter.Streak,
		},
	})
	return outcome
}

func (r *Room) resolveShot(shot *Shot, result ShotResult, target PlayerID, position Vec3, outcome hitOutcome, impactTime float64) {
	shot.Resolved = true
	travelTime := impactTime - shot.FiredAt
	if travelTime < 0 {
		travelTime = 0
	}
	r.events = append(r.events, Event{
		Type: "shot_resolved",
		Time: r.Time,
		ShotResolved: &ShotResolvedEvent{
			ShotID:       shot.ID,
			Shooter:      shot.Shooter,
			Target:       target,
			Result:       result,
			Position:     position,
			ImpactTime:   impactTime,
			TravelTime:   travelTime,
			Damage:       outcome.damage,
			TargetHealth: outcome.targetHealth,
			Killed:       outcome.killed,
			ScoreAwarded: outcome.scoreAwarded,
		},
	})
}

func (r *Room) processRespawns() {
	for _, player := range r.players {
		if player.Alive || player.RespawnAt <= 0 || r.Time < player.RespawnAt {
			continue
		}
		player.Pos = r.chooseSpawn(player.ID)
		player.Vel = Vec3{}
		player.Health = MaxHealth
		player.Alive = true
		player.OnGround = true
		player.RespawnAt = 0
		r.events = append(r.events, Event{
			Type:            "player_respawned",
			Time:            r.Time,
			PlayerRespawned: &PlayerRespawnedEvent{Player: player.ID, Position: player.Pos, Health: player.Health, ReloadReadyAt: player.reloadReadyAt(effectiveWeapon(player))},
		})
	}
}
