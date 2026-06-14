package game

const (
	ProtocolVersion = 1

	TickRate     = 60
	SnapshotRate = 60

	MaxPlayers   = 10
	RoundSeconds = 5 * 60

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
	WeaponCount         = 5

	LaserRange = float32(600)

	// Grenade launcher: a gravity-arcing splash weapon. Detonates on contact or when
	// its fuse (GrenadeFuse, the projectile MaxAge) expires, whichever comes first.
	GrenadeProjectileSpeed = float32(72)
	GrenadeFuse            = 1.5
	GrenadeSplashRadius    = float32(9)
	GrenadeSplashDamage    = 120

	HistorySeconds   = 1.0
	MaxRewindSeconds = 0.25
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

		MaxPlayers:   MaxPlayers,
		RoundSeconds: RoundSeconds,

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
