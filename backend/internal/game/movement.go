package game

import "math"

const airControl = float32(6)

// moveAccel is ground acceleration (units/sec^2) toward the input target velocity.
// Must match MOVE_ACCEL in the client's movement.ts so prediction and authority agree.
const moveAccel = float32(120)

func stepPlayer(p *Player, arena Arena, dt float32) {
	if !p.Alive {
		return
	}

	p.Yaw = p.Input.Yaw
	p.Pitch = p.Input.Pitch

	weapon := weaponDef(effectiveWeapon(p))
	baseMoveSpeed := MoveSpeed * weapon.MoveSpeedMul
	moveSpeed := baseMoveSpeed
	if p.Input.Scoped && weapon.ScopedMoveMul > 0 {
		moveSpeed *= weapon.ScopedMoveMul
	}

	var vx, vz float32
	hasHorizontalInput := false
	sinYaw := float32(math.Sin(float64(p.Yaw)))
	cosYaw := float32(math.Cos(float64(p.Yaw)))

	if p.Input.Forward {
		hasHorizontalInput = true
		vx += moveSpeed * sinYaw
		vz += moveSpeed * cosYaw
	}
	if p.Input.Back {
		hasHorizontalInput = true
		vx -= moveSpeed * sinYaw
		vz -= moveSpeed * cosYaw
	}
	if p.Input.Left {
		hasHorizontalInput = true
		vx += moveSpeed * cosYaw
		vz -= moveSpeed * sinYaw
	}
	if p.Input.Right {
		hasHorizontalInput = true
		vx -= moveSpeed * cosYaw
		vz += moveSpeed * sinYaw
	}

	speed := float32(math.Sqrt(float64(vx*vx + vz*vz)))
	if speed > moveSpeed && speed > 0 {
		scale := moveSpeed / speed
		vx *= scale
		vz *= scale
	}
	if !p.OnGround {
		airborneSpeed := float32(math.Sqrt(float64(p.Vel.X*p.Vel.X + p.Vel.Z*p.Vel.Z)))
		if airborneSpeed > baseMoveSpeed && hasHorizontalInput {
			control := airControl * dt
			if control > 1 {
				control = 1
			}
			vx = p.Vel.X + vx*control
			vz = p.Vel.Z + vz*control
			speed = float32(math.Sqrt(float64(vx*vx + vz*vz)))
			if speed > airborneSpeed && speed > 0 {
				scale := airborneSpeed / speed
				vx *= scale
				vz *= scale
			}
		} else if airborneSpeed > baseMoveSpeed {
			vx = p.Vel.X
			vz = p.Vel.Z
		}
	} else {
		maxDelta := moveAccel * dt
		ddx := vx - p.Vel.X
		ddz := vz - p.Vel.Z
		deltaMag := float32(math.Sqrt(float64(ddx*ddx + ddz*ddz)))
		if deltaMag > maxDelta && deltaMag > 0 {
			scale := maxDelta / deltaMag
			ddx *= scale
			ddz *= scale
		}
		vx = p.Vel.X + ddx
		vz = p.Vel.Z + ddz
	}

	gravityMul := weapon.GravityMul
	if gravityMul <= 0 {
		gravityMul = 1
	}
	vy := p.Vel.Y - Gravity*gravityMul*dt
	if p.Input.Jump && p.OnGround {
		jumpMul := weapon.JumpMul
		if jumpMul <= 0 {
			jumpMul = 1
		}
		vy = JumpSpeed * jumpMul
		p.OnGround = false
	}

	phase := weapon.PhaseObstacles

	pos := p.Pos
	pos.X += vx * dt
	pos = resolveX(pos, vx*dt, arena, phase)

	pos.Z += vz * dt
	pos = resolveZ(pos, vz*dt, arena, phase)

	pos.Y += vy * dt
	pos, vy, p.OnGround = resolveY(pos, vy*dt, vy, arena, phase)
	pos = clampToArena(pos, arena)
	if p.OnGround {
		if dest, ok := portalDestination(pos, arena); ok {
			pos = dest
			vx, vy, vz = 0, 0, 0
			p.OnGround = false
		} else {
			pos, vx, vy, vz, p.OnGround = applyJumpPads(pos, vx, vy, vz, arena)
		}
	}

	p.Pos = pos
	p.Vel = Vec3{X: vx, Y: vy, Z: vz}
}

// portalDestination reports the teleport target if pos is within a portal's radius at
// roughly its height. Mirrored exactly in the client prediction step (movement.ts).
func portalDestination(pos Vec3, arena Arena) (Vec3, bool) {
	for _, portal := range arena.Portals {
		if float32(math.Abs(float64(pos.Y-portal.Position.Y))) > PortalTriggerY {
			continue
		}
		dx := pos.X - portal.Position.X
		dz := pos.Z - portal.Position.Z
		if dx*dx+dz*dz <= portal.Radius*portal.Radius {
			return portal.Destination, true
		}
	}
	return Vec3{}, false
}

func applyJumpPads(pos Vec3, vx, vy, vz float32, arena Arena) (Vec3, float32, float32, float32, bool) {
	for _, pad := range arena.JumpPads {
		if float32(math.Abs(float64(pos.Y-pad.Position.Y))) > 0.25 {
			continue
		}
		dx := pos.X - pad.Position.X
		dz := pos.Z - pad.Position.Z
		if dx*dx+dz*dz <= pad.Radius*pad.Radius {
			pos.Y = pad.Position.Y + 0.05
			if pad.LaunchVelocity.Y != 0 || pad.LaunchVelocity.X != 0 || pad.LaunchVelocity.Z != 0 {
				return pos, pad.LaunchVelocity.X, pad.LaunchVelocity.Y, pad.LaunchVelocity.Z, false
			}
			return pos, vx, pad.JumpSpeed, vz, false
		}
	}
	return pos, vx, vy, vz, true
}

func resolveX(pos Vec3, dx float32, arena Arena, phase bool) Vec3 {
	if phase {
		return pos
	}
	box, ok := arena.collidesPlayer(pos)
	if !ok {
		return pos
	}
	if dx > 0 {
		pos.X = box.Min.X - PlayerHalfWidth
	} else if dx < 0 {
		pos.X = box.Max.X + PlayerHalfWidth
	}
	return pos
}

func resolveZ(pos Vec3, dz float32, arena Arena, phase bool) Vec3 {
	if phase {
		return pos
	}
	box, ok := arena.collidesPlayer(pos)
	if !ok {
		return pos
	}
	if dz > 0 {
		pos.Z = box.Min.Z - PlayerHalfDepth
	} else if dz < 0 {
		pos.Z = box.Max.Z + PlayerHalfDepth
	}
	return pos
}

func resolveY(pos Vec3, dy, vy float32, arena Arena, phase bool) (Vec3, float32, bool) {
	if !phase {
		if box, ok := arena.collidesPlayer(pos); ok {
			if dy > 0 {
				pos.Y = box.Min.Y - PlayerHeight
				return pos, 0, false
			}
			pos.Y = box.Max.Y
			return pos, 0, true
		}
	}
	if pos.Y <= arena.Bounds.Min.Y {
		pos.Y = arena.Bounds.Min.Y
		return pos, 0, true
	}
	return pos, vy, false
}

func clampToArena(pos Vec3, arena Arena) Vec3 {
	if pos.X < arena.Bounds.Min.X+PlayerHalfWidth {
		pos.X = arena.Bounds.Min.X + PlayerHalfWidth
	}
	if pos.X > arena.Bounds.Max.X-PlayerHalfWidth {
		pos.X = arena.Bounds.Max.X - PlayerHalfWidth
	}
	if pos.Z < arena.Bounds.Min.Z+PlayerHalfDepth {
		pos.Z = arena.Bounds.Min.Z + PlayerHalfDepth
	}
	if pos.Z > arena.Bounds.Max.Z-PlayerHalfDepth {
		pos.Z = arena.Bounds.Max.Z - PlayerHalfDepth
	}
	if pos.Y < arena.Bounds.Min.Y {
		pos.Y = arena.Bounds.Min.Y
	}
	if pos.Y > arena.Bounds.Max.Y-PlayerHeight {
		pos.Y = arena.Bounds.Max.Y - PlayerHeight
	}
	return pos
}
