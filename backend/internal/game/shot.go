package game

import "math"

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
	playersHit   int
}

func (r *Room) advanceShot(shot *Shot, targetTime float64) {
	if shot.Resolved {
		return
	}
	endAge := targetTime - shot.FiredAt
	if endAge > shot.MaxAge {
		endTime := shot.FiredAt + shot.MaxAge
		position := shotPosition(shot, endTime)
		// Splash weapons fuse-detonate when MaxAge elapses (grenade launcher); others
		// simply expire harmlessly.
		outcome := hitOutcome{}
		if def := weaponDef(shot.Weapon); def.SplashRadius > 0 {
			outcome = r.resolveExplosion(shot.ID, shot.Shooter, def, position, endTime)
		}
		r.resolveShot(shot, ShotExpired, 0, position, outcome, endTime)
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
			def := weaponDef(shot.Weapon)
			outcome := hitOutcome{}
			if def.SplashRadius > 0 {
				outcome = r.resolveExplosion(shot.ID, shot.Shooter, def, position, impactTime)
			} else if hit.target != 0 {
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
	if fraction, ok := r.segmentHitsWorld(start, end, weaponDef(shot.Weapon).PenetratesWalls); ok {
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

// segmentHitsWorld reports where the segment first meets static geometry. When
// ignoreObstacles is set (wall-penetrating weapons), only the arena bounds stop the
// shot, so obstacles no longer occlude players hiding behind them.
func (r *Room) segmentHitsWorld(start, end Vec3, ignoreObstacles bool) (float32, bool) {
	best := float32(2)
	if fraction, ok := segmentAABBExit(start, end, r.Arena.Bounds); ok {
		best = fraction
	}
	if !ignoreObstacles {
		for _, obstacle := range r.Arena.Obstacles {
			if fraction, ok := segmentAABBHit(start, end, obstacle); ok && fraction < best {
				best = fraction
			}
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
	if r.players[shooterID] == nil {
		return hitOutcome{}
	}
	def := weaponDef(weapon)
	damage := def.BodyDamage
	if result == ShotHitHead {
		damage = def.HeadDamage
	}
	return r.dealDamage(shotID, shooterID, targetID, damage, result, position)
}

// resolveShotgun fires PelletCount hitscan pellets in a cone around the aim direction.
// Damage is aggregated per target so a blast lands as a single hit — and a single score
// award — per enemy, counting a headshot if any pellet struck the head. Misses fall back
// to one world resolution so the shooter still gets feedback.
func (r *Room) resolveShotgun(shot *Shot, origin, direction Vec3, fireTime float64) {
	def := weaponDef(shot.Weapon)
	right, up := perpendicularBasis(direction)
	spread := float64(def.SpreadDeg) * math.Pi / 180

	type pelletHit struct {
		damage int
		sumPos Vec3
		count  int
	}
	hits := make(map[PlayerID]*pelletHit)

	for i := 0; i < def.PelletCount; i++ {
		dir := pelletDirection(direction, right, up, i, def.PelletCount, spread)
		end := origin.Add(dir.Mul(def.Range))
		hit, ok := r.nearestShotHit(shot, origin, end, fireTime)
		if !ok || hit.target == 0 {
			continue
		}
		pos := pointAlongSegment(origin, end, hit.fraction)
		agg := hits[hit.target]
		if agg == nil {
			agg = &pelletHit{}
			hits[hit.target] = agg
		}
		// Headshots are irrelevant to the shotgun: every pellet deals body damage and the
		// hit resolves as a body hit, so there is no headshot bonus, sound, or scoring.
		agg.damage += def.BodyDamage
		agg.sumPos = agg.sumPos.Add(pos)
		agg.count++
	}

	if len(hits) == 0 {
		// No pellet hit a player: report the impact along the center axis so the spark
		// lands at the crosshair rather than at a peripheral pellet.
		end := origin.Add(direction.Mul(def.Range))
		pos := end
		if hit, ok := r.nearestShotHit(shot, origin, end, fireTime); ok {
			pos = pointAlongSegment(origin, end, hit.fraction)
		}
		r.resolveShot(shot, ShotHitWorld, 0, pos, hitOutcome{}, fireTime)
		return
	}

	for target, agg := range hits {
		// Report the impact at the centroid of this target's pellet hits so the spark
		// lands at the pattern's center rather than at an arbitrary peripheral pellet.
		pos := agg.sumPos.Mul(1 / float32(agg.count))
		outcome := r.dealDamage(shot.ID, shot.Shooter, target, agg.damage, ShotHitBody, pos)
		r.resolveShot(shot, ShotHitBody, target, pos, outcome, fireTime)
	}
}

// perpendicularBasis returns two unit vectors orthogonal to dir (and each other),
// used to offset pellet directions within the spread cone.
func perpendicularBasis(dir Vec3) (right, up Vec3) {
	right = Cross(Vec3{Y: 1}, dir)
	if right.Len() < 1e-4 {
		right = Cross(Vec3{X: 1}, dir)
	}
	right = right.Normalize()
	up = Cross(dir, right).Normalize()
	return right, up
}

// pelletDirection offsets the aim by a golden-angle point inside the spread cone, giving
// an even, deterministic pattern across the disc with no RNG.
func pelletDirection(dir, right, up Vec3, i, count int, spread float64) Vec3 {
	if count <= 1 {
		return dir
	}
	radius := spread * math.Sqrt((float64(i)+0.5)/float64(count))
	theta := float64(i) * 2.399963 // golden angle
	ox := float32(radius * math.Cos(theta))
	oy := float32(radius * math.Sin(theta))
	return dir.Add(right.Mul(ox)).Add(up.Mul(oy)).Normalize()
}

// resolveExplosion damages every OTHER player within the weapon's splash radius,
// scaled by linear distance falloff, sampled at the impact time for fair lag-comp.
// The shooter is excluded (no self-damage). Knockback is intentionally not applied.
func (r *Room) resolveExplosion(shotID ShotID, shooterID PlayerID, def WeaponDef, center Vec3, impactTime float64) hitOutcome {
	aggregate := hitOutcome{}
	if def.SplashRadius <= 0 {
		return aggregate
	}
	for id, player := range r.players {
		if id == shooterID || !player.Alive {
			continue
		}
		pos := player.Pos
		if impactTime < r.Time {
			if h, ok := r.history[id]; ok {
				if sample, ok := h.At(impactTime); ok {
					if !sample.Alive {
						continue
					}
					pos = sample.Pos
				}
			}
		}
		body := pos.Add(Vec3{Y: PlayerHeight * 0.5})
		dx := float64(center.X - body.X)
		dy := float64(center.Y - body.Y)
		dz := float64(center.Z - body.Z)
		distance := float32(math.Sqrt(dx*dx + dy*dy + dz*dz))
		if distance > def.SplashRadius {
			continue
		}
		damage := int(float32(def.SplashDamage) * (1 - distance/def.SplashRadius))
		if damage <= 0 {
			continue
		}
		outcome := r.dealDamage(shotID, shooterID, id, damage, ShotHitBody, body)
		aggregate.damage += outcome.damage
		aggregate.scoreAwarded += outcome.scoreAwarded
		aggregate.killed = aggregate.killed || outcome.killed
		aggregate.playersHit++
	}
	return aggregate
}

// dealDamage applies an explicit damage amount to a target and handles death,
// scoring, and the player_died event. Shared by direct hits (applyHit) and splash
// (resolveExplosion) so kills/scoring stay consistent regardless of source.
func (r *Room) dealDamage(shotID ShotID, shooterID, targetID PlayerID, damage int, result ShotResult, position Vec3) hitOutcome {
	shooter := r.players[shooterID]
	target := r.players[targetID]
	if target == nil || !target.Alive {
		return hitOutcome{}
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
	target.clearCharge()
	target.RespawnAt = r.Time + RespawnDelay

	killerScore := 0
	killerStreak := 0
	if shooter != nil {
		shooter.Kills++
		shooter.Streak++
		if result == ShotHitHead {
			shooter.Score += HeadKillScore
			outcome.scoreAwarded = HeadKillScore
		} else {
			shooter.Score += BodyKillScore
			outcome.scoreAwarded = BodyKillScore
		}
		killerScore = shooter.Score
		killerStreak = shooter.Streak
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
			KillerScore:  killerScore,
			KillerStreak: killerStreak,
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
			PlayersHit:   outcome.playersHit,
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
		player.clearCharge()
		r.events = append(r.events, Event{
			Type:            "player_respawned",
			Time:            r.Time,
			PlayerRespawned: &PlayerRespawnedEvent{Player: player.ID, Position: player.Pos, Health: player.Health, ReloadReadyAt: player.reloadReadyAt(effectiveWeapon(player))},
		})
	}
}
