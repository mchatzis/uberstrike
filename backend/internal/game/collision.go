package game

func playerAABB(pos Vec3) AABB {
	return AABB{
		Min: Vec3{X: pos.X - PlayerHalfWidth, Y: pos.Y, Z: pos.Z - PlayerHalfDepth},
		Max: Vec3{X: pos.X + PlayerHalfWidth, Y: pos.Y + PlayerHeight, Z: pos.Z + PlayerHalfDepth},
	}
}

func playerBodyAABB(pos Vec3) AABB {
	return AABB{
		Min: Vec3{X: pos.X - PlayerHalfWidth, Y: pos.Y, Z: pos.Z - PlayerHalfDepth},
		Max: Vec3{X: pos.X + PlayerHalfWidth, Y: pos.Y + 2.7, Z: pos.Z + PlayerHalfDepth},
	}
}

func playerHeadAABB(pos Vec3) AABB {
	return AABB{
		Min: Vec3{X: pos.X - 0.65, Y: pos.Y + 2.9, Z: pos.Z - 0.65},
		Max: Vec3{X: pos.X + 0.65, Y: pos.Y + 4.5, Z: pos.Z + 0.65},
	}
}

func (a Arena) collidesPlayer(pos Vec3) (AABB, bool) {
	p := playerAABB(pos)
	for _, obstacle := range a.Obstacles {
		if p.Intersects(obstacle) {
			return obstacle, true
		}
	}
	return AABB{}, false
}

func (a Arena) validSpawn(pos Vec3) bool {
	if !a.Bounds.ContainsPoint(pos) {
		return false
	}
	if !a.Bounds.ContainsPoint(pos.Add(Vec3{Y: PlayerHeight})) {
		return false
	}
	_, collides := a.collidesPlayer(pos)
	return !collides
}

func segmentAABBHit(start, end Vec3, box AABB) (float32, bool) {
	dir := end.Sub(start)
	tmin := float32(0)
	tmax := float32(1)

	for axis := 0; axis < 3; axis++ {
		var s, d, minv, maxv float32
		switch axis {
		case 0:
			s, d, minv, maxv = start.X, dir.X, box.Min.X, box.Max.X
		case 1:
			s, d, minv, maxv = start.Y, dir.Y, box.Min.Y, box.Max.Y
		default:
			s, d, minv, maxv = start.Z, dir.Z, box.Min.Z, box.Max.Z
		}

		if d == 0 {
			if s < minv || s > maxv {
				return 0, false
			}
			continue
		}

		inv := 1 / d
		t1 := (minv - s) * inv
		t2 := (maxv - s) * inv
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tmin {
			tmin = t1
		}
		if t2 < tmax {
			tmax = t2
		}
		if tmin > tmax {
			return 0, false
		}
	}

	return tmin, true
}

func pointAlongSegment(start, end Vec3, fraction float32) Vec3 {
	return start.Add(end.Sub(start).Mul(fraction))
}
