package game

type AABB struct {
	Min Vec3 `json:"min"`
	Max Vec3 `json:"max"`
}

func (a AABB) Intersects(b AABB) bool {
	return a.Min.X < b.Max.X && a.Max.X > b.Min.X &&
		a.Min.Y < b.Max.Y && a.Max.Y > b.Min.Y &&
		a.Min.Z < b.Max.Z && a.Max.Z > b.Min.Z
}

func (a AABB) ContainsPoint(p Vec3) bool {
	return p.X >= a.Min.X && p.X <= a.Max.X &&
		p.Y >= a.Min.Y && p.Y <= a.Max.Y &&
		p.Z >= a.Min.Z && p.Z <= a.Max.Z
}

type Arena struct {
	Bounds    AABB   `json:"bounds"`
	Obstacles []AABB `json:"obstacles"`
	Spawns    []Vec3 `json:"spawns"`
	Fog       Fog    `json:"fog"`
}

type Fog struct {
	Near    float32 `json:"near"`
	Far     float32 `json:"far"`
	Density float32 `json:"density"`
}

func DefaultArena() Arena {
	return Arena{
		Bounds: AABB{
			Min: Vec3{X: -90, Y: 0, Z: -90},
			Max: Vec3{X: 90, Y: 90, Z: 90},
		},
		Obstacles: []AABB{
			box(Vec3{X: 0, Y: 2.5, Z: 0}, Vec3{X: 18, Y: 5, Z: 18}),
			box(Vec3{X: 14, Y: 5, Z: -2}, Vec3{X: 10, Y: 10, Z: 10}),
			box(Vec3{X: 25, Y: 7.5, Z: 6}, Vec3{X: 10, Y: 15, Z: 10}),
			box(Vec3{X: -30, Y: 6, Z: -20}, Vec3{X: 18, Y: 4, Z: 14}),
			box(Vec3{X: 28, Y: 10, Z: 18}, Vec3{X: 16, Y: 4, Z: 16}),
			box(Vec3{X: 22, Y: 10, Z: 19}, Vec3{X: 10, Y: 20, Z: 10}),
			box(Vec3{X: 16, Y: 12.5, Z: 26}, Vec3{X: 10, Y: 25, Z: 10}),
			box(Vec3{X: 10, Y: 15, Z: 24}, Vec3{X: 10, Y: 30, Z: 10}),
			box(Vec3{X: -10, Y: 18, Z: 35}, Vec3{X: 22, Y: 4, Z: 10}),
			box(Vec3{X: 3, Y: 17.5, Z: 26}, Vec3{X: 10, Y: 35, Z: 10}),
			box(Vec3{X: 35, Y: 26, Z: -25}, Vec3{X: 18, Y: 4, Z: 18}),
			box(Vec3{X: -42, Y: 34, Z: 22}, Vec3{X: 16, Y: 4, Z: 20}),
			box(Vec3{X: 5, Y: 42, Z: -42}, Vec3{X: 24, Y: 4, Z: 12}),
			box(Vec3{X: -4, Y: 20, Z: 18}, Vec3{X: 10, Y: 40, Z: 10}),
			box(Vec3{X: -6, Y: 22.5, Z: 8}, Vec3{X: 10, Y: 45, Z: 10}),
			box(Vec3{X: -3, Y: 25, Z: -7}, Vec3{X: 10, Y: 50, Z: 10}),
			box(Vec3{X: 52, Y: 5, Z: 42}, Vec3{X: 8, Y: 10, Z: 8}),
			box(Vec3{X: -55, Y: 5, Z: -48}, Vec3{X: 8, Y: 10, Z: 8}),
			box(Vec3{X: 0, Y: 55, Z: 0}, Vec3{X: 12, Y: 4, Z: 12}),
		},
		Spawns: []Vec3{
			{X: -70, Y: 0, Z: -70},
			{X: 70, Y: 0, Z: -70},
			{X: -70, Y: 0, Z: 70},
			{X: 70, Y: 0, Z: 70},
			{X: 0, Y: 7, Z: -20},
			{X: -30, Y: 10, Z: -20},
			{X: 28, Y: 14, Z: 18},
			{X: -10, Y: 22, Z: 35},
			{X: 35, Y: 30, Z: -25},
			{X: -42, Y: 38, Z: 22},
		},
		Fog: Fog{
			Near:    35,
			Far:     150,
			Density: 0.012,
		},
	}
}

func box(center, size Vec3) AABB {
	half := size.Mul(0.5)
	return AABB{Min: center.Sub(half), Max: center.Add(half)}
}
