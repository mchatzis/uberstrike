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
	Bounds    AABB      `json:"bounds"`
	Obstacles []AABB    `json:"obstacles"`
	Spawns    []Vec3    `json:"spawns"`
	JumpPads  []JumpPad `json:"jump_pads"`
	Portals   []Portal  `json:"portals"`
	Fog       Fog       `json:"fog"`
}

type JumpPad struct {
	Position       Vec3    `json:"position"`
	Radius         float32 `json:"radius"`
	JumpSpeed      float32 `json:"jump_speed"`
	LaunchVelocity Vec3    `json:"launch_velocity"`
}

// Portal is a ground trigger that instantly teleports a player who steps within Radius
// (at roughly the portal's height) to Destination, zeroing their velocity. Rendered as a
// standing vertical ellipse. Destinations sit on high perches for one-way ascents.
type Portal struct {
	Position    Vec3    `json:"position"`
	Radius      float32 `json:"radius"`
	Destination Vec3    `json:"destination"`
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
			Max: Vec3{X: 90, Y: 220, Z: 90},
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
			box(Vec3{X: 18, Y: 62, Z: 14}, Vec3{X: 14, Y: 4, Z: 12}),
			box(Vec3{X: 34, Y: 72, Z: 2}, Vec3{X: 12, Y: 4, Z: 12}),
			box(Vec3{X: 48, Y: 84, Z: -16}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: 36, Y: 98, Z: -34}, Vec3{X: 18, Y: 4, Z: 12}),
			box(Vec3{X: 16, Y: 112, Z: -46}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: -8, Y: 126, Z: -38}, Vec3{X: 16, Y: 4, Z: 12}),
			box(Vec3{X: -28, Y: 140, Z: -22}, Vec3{X: 18, Y: 4, Z: 14}),
			box(Vec3{X: -46, Y: 154, Z: -2}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: -34, Y: 168, Z: 22}, Vec3{X: 18, Y: 4, Z: 12}),
			box(Vec3{X: -12, Y: 182, Z: 36}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: 14, Y: 196, Z: 30}, Vec3{X: 16, Y: 4, Z: 12}),
			box(Vec3{X: 40, Y: 205, Z: 18}, Vec3{X: 12, Y: 4, Z: 12}),
			box(Vec3{X: -62, Y: 64, Z: 44}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: -48, Y: 78, Z: 62}, Vec3{X: 12, Y: 4, Z: 12}),
			box(Vec3{X: -26, Y: 92, Z: 58}, Vec3{X: 16, Y: 4, Z: 12}),
			box(Vec3{X: -4, Y: 106, Z: 66}, Vec3{X: 12, Y: 4, Z: 12}),
			box(Vec3{X: 18, Y: 120, Z: 58}, Vec3{X: 16, Y: 4, Z: 12}),
			box(Vec3{X: 42, Y: 134, Z: 46}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: 60, Y: 150, Z: 28}, Vec3{X: 12, Y: 4, Z: 12}),
			box(Vec3{X: 58, Y: 166, Z: 2}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: -58, Y: 72, Z: -58}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: -38, Y: 86, Z: -64}, Vec3{X: 12, Y: 4, Z: 12}),
			box(Vec3{X: -18, Y: 100, Z: -54}, Vec3{X: 14, Y: 4, Z: 14}),
			box(Vec3{X: 6, Y: 114, Z: -62}, Vec3{X: 12, Y: 4, Z: 12}),
			box(Vec3{X: 28, Y: 130, Z: -58}, Vec3{X: 14, Y: 4, Z: 14}),
			// Isolated sniper perch on the east rim: tall enough to overlook the arena but
			// too far from the climb routes to reach without shotgun phasing.
			box(Vec3{X: 78, Y: 107.5, Z: -72}, Vec3{X: 8, Y: 215, Z: 8}),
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
			{X: 0, Y: 57, Z: 0},
			{X: 34, Y: 74, Z: 2},
			{X: -62, Y: 66, Z: 44},
		},
		JumpPads: []JumpPad{
			{Position: Vec3{X: -84, Y: 0, Z: -84}, Radius: 2.15, JumpSpeed: 106, LaunchVelocity: Vec3{X: 48, Y: 106, Z: 48}},
			{Position: Vec3{X: 84, Y: 0, Z: -84}, Radius: 2.15, JumpSpeed: 106, LaunchVelocity: Vec3{X: -48, Y: 106, Z: 48}},
			{Position: Vec3{X: -84, Y: 0, Z: 84}, Radius: 2.15, JumpSpeed: 106, LaunchVelocity: Vec3{X: 48, Y: 106, Z: -48}},
			{Position: Vec3{X: 84, Y: 0, Z: 84}, Radius: 2.15, JumpSpeed: 106, LaunchVelocity: Vec3{X: -48, Y: 106, Z: -48}},
			{Position: Vec3{X: 24, Y: 0, Z: -12}, Radius: 2.15, JumpSpeed: 118, LaunchVelocity: Vec3{Y: 118}},
			{Position: Vec3{X: 34, Y: 74, Z: 2}, Radius: 2.15, JumpSpeed: 104, LaunchVelocity: Vec3{Y: 104}},
		},
		Portals: []Portal{
			// Two findable portals tucked at the bases of the central pillar cluster, each
			// blinking high into the climb spiral for a sudden overwatch.
			{Position: Vec3{X: 10, Y: 0, Z: 12}, Radius: 2.2, Destination: Vec3{X: 60, Y: 153, Z: 28}},
			{Position: Vec3{X: -10, Y: 0, Z: -14}, Radius: 2.2, Destination: Vec3{X: -34, Y: 171, Z: 22}},
			// Secret portal buried in the base of the tall central pillar (the 10x50x10 box
			// at -3,-7), whose 50-unit height fully hides the ellipse. Only a shotgun phasing
			// through its wall can reach it; it blinks the finder to the arena summit.
			{Position: Vec3{X: -3, Y: 0, Z: -7}, Radius: 2.4, Destination: Vec3{X: 40, Y: 208, Z: 18}},
		},
		Fog: Fog{
			Near:    45,
			Far:     170,
			Density: 0.01,
		},
	}
}

func box(center, size Vec3) AABB {
	half := size.Mul(0.5)
	return AABB{Min: center.Sub(half), Max: center.Add(half)}
}
