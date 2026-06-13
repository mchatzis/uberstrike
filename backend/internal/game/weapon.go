package game

// laserUnlocked reports whether a player has earned the laser by reaching the
// consecutive-kill streak. Dying resets the streak (see applyHit), which is what
// revokes the weapon.
func laserUnlocked(p *Player) bool {
	return p.Alive && p.Streak >= LaserUnlockStreak
}

// newShotTimes returns a per-weapon last-fired table with every slot set to t.
func newShotTimes(t float64) [WeaponCount]float64 {
	var times [WeaponCount]float64
	for i := range times {
		times[i] = t
	}
	return times
}

// reloadReadyAt is when the given weapon can next fire. Each weapon reloads on
// its own clock, so switching weapons never resets another weapon's cooldown.
func (p *Player) reloadReadyAt(weapon uint8) float64 {
	return p.LastShotAt[weapon] + ReloadDelay
}

// effectiveWeapon resolves the weapon the player actually fires with, clamping a
// requested laser back to the rifle when it is not unlocked.
func effectiveWeapon(p *Player) uint8 {
	if p.Input.Weapon == WeaponLaser && laserUnlocked(p) {
		return WeaponLaser
	}
	return WeaponRifle
}

// resolveLaser performs an instantaneous hitscan trace along the aim direction.
// The laser ignores gravity and reaches its target the moment it is fired.
func (r *Room) resolveLaser(shot *Shot, origin, direction Vec3, fireTime float64) {
	end := origin.Add(direction.Mul(LaserRange))
	if hit, ok := r.nearestShotHit(shot, origin, end, fireTime); ok {
		position := pointAlongSegment(origin, end, hit.fraction)
		outcome := hitOutcome{}
		if hit.target != 0 {
			outcome = r.applyHit(shot.ID, shot.Shooter, hit.target, hit.result, position)
		}
		r.resolveShot(shot, hit.result, hit.target, position, outcome, fireTime)
		return
	}
	r.resolveShot(shot, ShotHitWorld, 0, end, hitOutcome{}, fireTime)
}
