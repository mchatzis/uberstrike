package game

import "math"

// WeaponKind selects how a weapon's shot is resolved. The catalog data is shared
// (shipped to the client in Rules); the behavior keyed off Kind lives in code on
// each side. Adding a weapon that reuses a kind is pure data; a new kind is one
// new resolver per side.
type WeaponKind string

const (
	KindProjectile WeaponKind = "projectile" // travels, gravity-scaled (rifle, cannon)
	KindHitscan    WeaponKind = "hitscan"    // instant ray (laser)
	KindMelee      WeaponKind = "melee"      // instant short-range (club)
)

// WeaponDef is the full data description of a weapon. Movement-affecting fields
// (MoveSpeedMul, ScopedMoveMul) are read by both the client prediction step and
// the server authority step, which is why the catalog is shipped to the client
// rather than kept server-only — both sides must agree exactly.
type WeaponDef struct {
	ID           uint8      `json:"id"`
	Name         string     `json:"name"`
	Kind         WeaponKind `json:"kind"`
	UnlockStreak int        `json:"unlock_streak"` // 0 = base weapon, always available

	Cooldown      float64 `json:"cooldown"` // seconds between shots
	BodyDamage    int     `json:"body_damage"`
	HeadDamage    int     `json:"head_damage"`
	ChargeSeconds float64 `json:"charge_seconds"` // 0 = fires immediately

	MoveSpeedMul  float32 `json:"move_speed_mul"`  // multiplier of base MoveSpeed
	ScopedMoveMul float32 `json:"scoped_move_mul"` // 0 = cannot scope
	GravityMul    float32 `json:"gravity_mul"`     // player jump/fall gravity (NOT projectile drop)
	JumpMul       float32 `json:"jump_mul"`        // jump impulse multiplier

	ProjectileSpeed float32 `json:"projectile_speed"` // KindProjectile
	GravityScale    float32 `json:"gravity_scale"`    // KindProjectile: 0 none, 1 full
	Range           float32 `json:"range"`            // KindHitscan / KindMelee
	MaxAge          float64 `json:"max_age"`          // KindProjectile

	SplashRadius float32 `json:"splash_radius"` // 0 = none
	SplashDamage int     `json:"splash_damage"`

	PenetratesWalls bool `json:"penetrates_walls"` // shot ignores obstacles, not arena bounds (harpoon)
	PhaseObstacles  bool `json:"phase_obstacles"`  // holder walks through obstacles; arena bounds still solid (shotgun)

	// PelletCount > 1 marks a multi-pellet hitscan (shotgun): one trigger fires this many
	// rays in a cone of SpreadDeg (half-angle, degrees), each dealing Body/HeadDamage.
	PelletCount int     `json:"pellet_count"`
	SpreadDeg   float32 `json:"spread_deg"`

	// ScopeMode drives the client aim-down-sights visual: "sniper" = zoom + sniper
	// overlay, "zoom" = camera zoom only (no overlay), "none"/"" = no scoping at all.
	ScopeMode string `json:"scope_mode"`
	// ScopedRangeMul scales projectile speed (hence reach) while scoped; <=1 = unchanged.
	ScopedRangeMul float32 `json:"scoped_range_mul"`

	// Self-launch (rocket-jump): on fire, if grounded AND aim is within LaunchConeDeg
	// of straight-down, add a velocity impulse opposite the aim direction.
	LaunchImpulse float32 `json:"launch_impulse"` // 0 = no self-launch
	LaunchConeDeg float32 `json:"launch_cone_deg"`

	Color     uint32 `json:"color"`
	Sound     string `json:"sound"`
	ViewModel string `json:"view_model"`
	// RevealMode controls client-only target reveal affordances. It is separate
	// from PenetratesWalls so wall-piercing weapons do not automatically get X-ray.
	RevealMode string `json:"reveal_mode"`
}

// weaponCatalog is the single source of truth for weapon data. It currently
// reproduces the previously hardcoded rifle and laser exactly.
var weaponCatalog = []WeaponDef{
	{
		ID: WeaponRifle, Name: "Rifle", Kind: KindProjectile, UnlockStreak: 0,
		Cooldown: ReloadDelay, BodyDamage: BodyDamage, HeadDamage: HeadDamage,
		MoveSpeedMul: 1, ScopedMoveMul: ScopedMoveSpeedMultiplier, GravityMul: 1, JumpMul: 1,
		ProjectileSpeed: BulletSpeed, GravityScale: 1, MaxAge: ShotMaxAge,
		ScopeMode: "sniper",
		Color:     0xffd36b, Sound: "shot", ViewModel: "rifle",
	},
	{
		ID: WeaponLaser, Name: "Laser", Kind: KindHitscan, UnlockStreak: 4,
		Cooldown: ReloadDelay, BodyDamage: BodyDamage, HeadDamage: HeadDamage,
		MoveSpeedMul: 1, ScopedMoveMul: ScopedMoveSpeedMultiplier, GravityMul: 1, JumpMul: 1,
		Range: LaserRange, GravityScale: 0,
		ScopeMode: "sniper",
		Color:     0xb44cff, Sound: "laser", ViewModel: "laser",
	},
	{
		ID: WeaponClub, Name: "Club", Kind: KindMelee, UnlockStreak: 1,
		Cooldown: 1.5, BodyDamage: MaxHealth, HeadDamage: MaxHealth,
		MoveSpeedMul: 2.5, ScopedMoveMul: 0,
		GravityMul: 2.4, JumpMul: 1.3,
		Range: 10, SpreadDeg: 20,
		ScopeMode: "none",
		Color:     0xc78a4b, Sound: "baseball-hit", ViewModel: "club",
	},
	{
		ID: WeaponCannon, Name: "Cannon", Kind: KindProjectile, UnlockStreak: 2,
		Cooldown: 2.5, MoveSpeedMul: 0.85, ScopedMoveMul: 0, GravityMul: 1, JumpMul: 1,
		ProjectileSpeed: 100, GravityScale: 0, MaxAge: 4,
		SplashRadius: 10, SplashDamage: 150,
		LaunchImpulse: 75, LaunchConeDeg: 60,
		ScopeMode: "zoom",
		Color:     0xff7a2f, Sound: "explosion", ViewModel: "cannon",
	},
	{
		ID: WeaponGrenade, Name: "Grenade Launcher", Kind: KindProjectile, UnlockStreak: 7,
		Cooldown: 4.0, MoveSpeedMul: 1, ScopedMoveMul: 0, GravityMul: 1, JumpMul: 1,
		ProjectileSpeed: GrenadeProjectileSpeed, GravityScale: 1, MaxAge: GrenadeFuse,
		SplashRadius: GrenadeSplashRadius, SplashDamage: GrenadeSplashDamage,
		ScopeMode: "zoom", ScopedRangeMul: 2,
		Color: 0xde3163, Sound: "explosion", ViewModel: "grenade",
	},
	{
		ID: WeaponHarpoon, Name: "Harpoon", Kind: KindHitscan, UnlockStreak: HarpoonUnlockStreak,
		Cooldown: 1.3, BodyDamage: HarpoonBodyDamage, HeadDamage: HarpoonHeadDamage,
		MoveSpeedMul: 0.9, ScopedMoveMul: ScopedMoveSpeedMultiplier, GravityMul: 1, JumpMul: 1,
		Range: HarpoonRange, GravityScale: 0, PenetratesWalls: true,
		ScopeMode: "sniper",
		Color:     0x29d4c4, Sound: "harpoon", ViewModel: "harpoon", RevealMode: "xray_all",
	},
	{
		ID: WeaponShotgun, Name: "Shotgun", Kind: KindHitscan, UnlockStreak: ShotgunUnlockStreak,
		Cooldown: ShotgunCooldown, BodyDamage: ShotgunBodyDamage, HeadDamage: ShotgunBodyDamage,
		MoveSpeedMul: 1, ScopedMoveMul: 0, GravityMul: 1, JumpMul: 1,
		Range: ShotgunRange, GravityScale: 0,
		PhaseObstacles: true,
		PelletCount:    ShotgunPellets, SpreadDeg: ShotgunSpreadDeg,
		// ProjectileSpeed is unused by hitscan resolution; it only encodes the aim
		// direction in the shot_fired event for the client's muzzle-spread visual.
		ProjectileSpeed: 300,
		ScopeMode:       "none",
		Color:           0xf2b14c, Sound: "shotgun", ViewModel: "shotgun",
	},
	{
		ID: WeaponLance, Name: "Lance Rifle", Kind: KindHitscan, UnlockStreak: LanceUnlockStreak,
		Cooldown: ReloadDelay, BodyDamage: LanceBodyDamage, HeadDamage: LanceHeadDamage, ChargeSeconds: LanceChargeSeconds,
		MoveSpeedMul: 0.9, ScopedMoveMul: ScopedMoveSpeedMultiplier, GravityMul: 1, JumpMul: 1,
		Range: LanceRange, GravityScale: 0, PenetratesWalls: true,
		ScopeMode: "sniper",
		Color:     0x66f2ff, Sound: "lance", ViewModel: "lance", RevealMode: "aim_tag_through_walls",
	},
}

func weaponDef(id uint8) WeaponDef {
	for i := range weaponCatalog {
		if weaponCatalog[i].ID == id {
			return weaponCatalog[i]
		}
	}
	return weaponCatalog[0]
}

func weaponExists(id uint8) bool {
	for i := range weaponCatalog {
		if weaponCatalog[i].ID == id {
			return true
		}
	}
	return false
}

// weaponUnlocked reports whether a player has earned the given weapon by reaching
// its kill-streak threshold. Dying resets the streak (see applyHit), which revokes
// every non-base weapon.
func weaponUnlocked(p *Player, id uint8) bool {
	return p.Alive && p.Streak >= weaponDef(id).UnlockStreak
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
	return p.LastShotAt[weapon] + weaponDef(weapon).Cooldown
}

// effectiveWeapon resolves the weapon the player actually fires with, falling back
// to the base weapon when the requested one is not unlocked.
func effectiveWeapon(p *Player) uint8 {
	if p.Input.Weapon != WeaponRifle && weaponUnlocked(p, p.Input.Weapon) {
		return p.Input.Weapon
	}
	return WeaponRifle
}

// applySelfLaunch implements the cannon rocket-jump: when grounded and aiming within
// LaunchConeDeg of straight-down, add a velocity impulse exactly opposite the aim. The
// grounded gate means a blast only launches you off a real floor, never mid-air.
func applySelfLaunch(p *Player, def WeaponDef, direction Vec3) {
	if def.LaunchImpulse <= 0 || !p.OnGround {
		return
	}
	// angle(aim, straight-down) <= cone  <=>  -direction.Y >= cos(cone)
	cosThreshold := float32(math.Cos(float64(def.LaunchConeDeg) * math.Pi / 180))
	if -direction.Y < cosThreshold {
		return
	}
	p.Vel = p.Vel.Add(direction.Mul(-def.LaunchImpulse))
	p.OnGround = false
}

// resolveMeleeCone makes a melee swing connect with the closest enemy inside a forgiving
// cone in front of the shooter, rather than requiring a precise ray hit. SpreadDeg is the
// cone half-angle. Targets behind walls are ignored unless the weapon penetrates.
func (r *Room) resolveMeleeCone(shot *Shot, origin, direction Vec3, fireTime float64) {
	def := weaponDef(shot.Weapon)
	cosLimit := float32(math.Cos(float64(def.SpreadDeg) * math.Pi / 180))

	var bestTarget PlayerID
	var bestPos Vec3
	bestDist := float32(math.MaxFloat32)
	for id, player := range r.players {
		if id == shot.Shooter || !player.Alive {
			continue
		}
		pos := player.Pos
		if fireTime < r.Time {
			if h, ok := r.history[id]; ok {
				if sample, ok := h.At(fireTime); ok {
					if !sample.Alive {
						continue
					}
					pos = sample.Pos
				}
			}
		}
		// Measure the cone to the nearest point on the target's vertical axis (feet to
		// head) rather than a fixed center, so the angular slack is uniform around the
		// whole tall silhouette instead of generous sideways but strict up/down.
		feet := Vec3{X: pos.X, Y: pos.Y, Z: pos.Z}
		head := Vec3{X: pos.X, Y: pos.Y + PlayerHeight, Z: pos.Z}
		target := closestSegmentPointToRay(feet, head, origin, direction)
		to := target.Sub(origin)
		dist := to.Len()
		if dist > def.Range || dist < 1e-4 {
			continue
		}
		if Dot(to.Mul(1/dist), direction) < cosLimit {
			continue
		}
		if !def.PenetratesWalls {
			if _, blocked := r.segmentHitsWorld(origin, target, false); blocked {
				continue
			}
		}
		if dist < bestDist {
			bestDist = dist
			bestTarget = id
			bestPos = target
		}
	}

	if bestTarget != 0 {
		outcome := r.applyHit(shot.ID, shot.Shooter, bestTarget, shot.Weapon, ShotHitBody, bestPos)
		r.resolveShot(shot, ShotHitBody, bestTarget, bestPos, outcome, fireTime)
		return
	}

	end := origin.Add(direction.Mul(def.Range))
	pos := end
	if fraction, ok := r.segmentHitsWorld(origin, end, def.PenetratesWalls); ok {
		pos = pointAlongSegment(origin, end, fraction)
	}
	r.resolveShot(shot, ShotHitWorld, 0, pos, hitOutcome{}, fireTime)
}

// closestSegmentPointToRay returns the point on segment [b0,b1] nearest to the ray from
// rayOrigin along rayDir (which must be unit length), clamped to the segment ends.
func closestSegmentPointToRay(b0, b1, rayOrigin, rayDir Vec3) Vec3 {
	u := b1.Sub(b0)
	w0 := b0.Sub(rayOrigin)
	a := Dot(u, u)
	b := Dot(u, rayDir)
	d := Dot(u, w0)
	e := Dot(rayDir, w0)
	denom := a - b*b
	var s float32
	if denom > 1e-6 {
		s = (b*e - d) / denom
	}
	if s < 0 {
		s = 0
	} else if s > 1 {
		s = 1
	}
	return b0.Add(u.Mul(s))
}

// resolveHitscan performs an instantaneous trace along the aim direction out to the
// weapon's range. Hitscan weapons ignore gravity and reach the target on fire.
func (r *Room) resolveHitscan(shot *Shot, origin, direction Vec3, fireTime float64) {
	end := origin.Add(direction.Mul(weaponDef(shot.Weapon).Range))
	if hit, ok := r.nearestShotHit(shot, origin, end, fireTime); ok {
		position := pointAlongSegment(origin, end, hit.fraction)
		outcome := hitOutcome{}
		if hit.target != 0 {
			outcome = r.applyHit(shot.ID, shot.Shooter, hit.target, shot.Weapon, hit.result, position)
		}
		r.resolveShot(shot, hit.result, hit.target, position, outcome, fireTime)
		return
	}
	r.resolveShot(shot, ShotHitWorld, 0, end, hitOutcome{}, fireTime)
}
