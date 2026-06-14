package game

const (
	ProtocolVersion = 1

	TickRate     = 60
	SnapshotRate = 60

	MaxPlayers          = 10
	RoundSeconds        = 5 * 60
	IntermissionSeconds = 8.0

	maxChatTextLength = 120

	MoveSpeed = float32(14)
	JumpSpeed = float32(36)
	Gravity   = float32(39.2)

	ScopedMoveSpeedMultiplier = float32(0.45)

	PlayerHalfWidth = float32(0.75)
	PlayerHalfDepth = float32(0.75)
	PlayerHeight    = float32(4.5)
	EyeHeight       = float32(3.2)

	MaxHealth     = 100
	BodyDamage    = 40
	HeadDamage    = 100
	BodyKillScore = 100
	HeadKillScore = 150
	RespawnDelay  = 5.0

	BulletSpeed = float32(350)
	ShotMaxAge  = 3.0
	ReloadDelay = 2.7

	WeaponRifle   uint8 = 0
	WeaponLaser   uint8 = 1
	WeaponClub    uint8 = 2
	WeaponCannon  uint8 = 3
	WeaponGrenade uint8 = 4
	WeaponHarpoon uint8 = 5
	WeaponShotgun uint8 = 6
	WeaponLance   uint8 = 7
	WeaponCount         = 8

	LaserRange = float32(600)

	// Harpoon (triaina speargun): an instant trident shot that ignores walls. It is a
	// short-range wall-tap, not a sniper — you switch to it when an enemy is just behind
	// cover. Its real edge is recon: while held, the client reveals every enemy as an
	// X-ray silhouette (see renderer xrayActive), so you can scout, then swap to commit.
	HarpoonRange        = float32(50)
	HarpoonBodyDamage   = 80
	HarpoonHeadDamage   = 100
	HarpoonUnlockStreak = 3

	// Grenade launcher: a gravity-arcing splash weapon. Detonates on contact or when
	// its fuse (GrenadeFuse, the projectile MaxAge) expires, whichever comes first.
	GrenadeProjectileSpeed = float32(72)
	GrenadeFuse            = 1.5
	GrenadeSplashRadius    = float32(15)
	GrenadeSplashDamage    = 200

	// Shotgun: a hitscan blast of ShotgunPellets pellets spread across a cone of
	// ShotgunSpreadDeg (half-angle). Per-pellet damage is small; landing the whole
	// pattern point-blank is lethal, but the cone makes it useless at range. Headshots
	// are irrelevant — every pellet deals body damage regardless of where it lands.
	ShotgunPellets      = 9
	ShotgunSpreadDeg    = float32(6)
	ShotgunBodyDamage   = 32
	ShotgunRange        = float32(110)
	ShotgunCooldown     = 0.9
	ShotgunUnlockStreak = 6

	// Lance Rifle: a long-range wall-piercing hitscan sniper. It deliberately does
	// not grant the harpoon's omniscient X-ray silhouettes; clients only reveal
	// aimed-at name tags for it.
	LanceRange         = float32(900)
	LanceBodyDamage    = 100
	LanceHeadDamage    = 150
	LanceUnlockStreak  = 5
	LanceChargeSeconds = 1.0

	HistorySeconds   = 1.0
	MaxRewindSeconds = 0.25

	// PortalTriggerY is how close (vertically) a grounded player must be to a portal's
	// height for it to trigger. Mirrored on the client.
	PortalTriggerY = float32(0.5)
)

var AvailableAvatars = []AvatarID{
	AvatarRobotExpressive,
	AvatarXBot,
}

func CurrentRules() Rules {
	return Rules{
		ProtocolVersion: ProtocolVersion,

		TickRate:     TickRate,
		SnapshotRate: SnapshotRate,

		MaxPlayers:          MaxPlayers,
		RoundSeconds:        RoundSeconds,
		IntermissionSeconds: IntermissionSeconds,

		MoveSpeed: MoveSpeed,
		JumpSpeed: JumpSpeed,
		Gravity:   Gravity,

		ScopedMoveSpeedMultiplier: ScopedMoveSpeedMultiplier,

		PlayerHalfWidth: PlayerHalfWidth,
		PlayerHalfDepth: PlayerHalfDepth,
		PlayerHeight:    PlayerHeight,
		EyeHeight:       EyeHeight,

		MaxHealth:     MaxHealth,
		BodyDamage:    BodyDamage,
		HeadDamage:    HeadDamage,
		BodyKillScore: BodyKillScore,
		HeadKillScore: HeadKillScore,
		RespawnDelay:  RespawnDelay,

		BulletSpeed: BulletSpeed,
		ShotMaxAge:  ShotMaxAge,
		ReloadDelay: ReloadDelay,

		HistorySeconds:   HistorySeconds,
		MaxRewindSeconds: MaxRewindSeconds,

		Weapons: append([]WeaponDef(nil), weaponCatalog...),

		AvailableAvatars: append([]AvatarID(nil), AvailableAvatars...),
	}
}
