package game

import "math"

func stepPlayer(p *Player, arena Arena, dt float32) {
	if !p.Alive {
		return
	}

	p.Yaw = p.Input.Yaw
	p.Pitch = p.Input.Pitch

	moveSpeed := MoveSpeed
	if p.Input.Scoped {
		moveSpeed *= ScopedMoveSpeedMultiplier
	}

	var vx, vz float32
	sinYaw := float32(math.Sin(float64(p.Yaw)))
	cosYaw := float32(math.Cos(float64(p.Yaw)))

	if p.Input.Forward {
		vx += moveSpeed * sinYaw
		vz += moveSpeed * cosYaw
	}
	if p.Input.Back {
		vx -= moveSpeed * sinYaw
		vz -= moveSpeed * cosYaw
	}
	if p.Input.Left {
		vx += moveSpeed * cosYaw
		vz -= moveSpeed * sinYaw
	}
	if p.Input.Right {
		vx -= moveSpeed * cosYaw
		vz += moveSpeed * sinYaw
	}

	speed := float32(math.Sqrt(float64(vx*vx + vz*vz)))
	if speed > moveSpeed && speed > 0 {
		scale := moveSpeed / speed
		vx *= scale
		vz *= scale
	}

	vy := p.Vel.Y - Gravity*dt
	if p.Input.Jump && p.OnGround {
		vy = JumpSpeed
		p.OnGround = false
	}

	pos := p.Pos
	pos.X += vx * dt
	pos = resolveX(pos, vx*dt, arena)

	pos.Z += vz * dt
	pos = resolveZ(pos, vz*dt, arena)

	pos.Y += vy * dt
	pos, vy, p.OnGround = resolveY(pos, vy*dt, vy, arena)
	pos = clampToArena(pos, arena)

	p.Pos = pos
	p.Vel = Vec3{X: vx, Y: vy, Z: vz}
}

func resolveX(pos Vec3, dx float32, arena Arena) Vec3 {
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

func resolveZ(pos Vec3, dz float32, arena Arena) Vec3 {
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

func resolveY(pos Vec3, dy, vy float32, arena Arena) (Vec3, float32, bool) {
	box, ok := arena.collidesPlayer(pos)
	if ok {
		if dy > 0 {
			pos.Y = box.Min.Y - PlayerHeight
			return pos, 0, false
		}
		pos.Y = box.Max.Y
		return pos, 0, true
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
