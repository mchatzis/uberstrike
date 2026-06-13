package game

const (
	ProtocolVersion = 1

	TickRate     = 60
	SnapshotRate = 30

	MaxPlayers   = 10
	RoundSeconds = 5 * 60

	MoveSpeed = float32(10)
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

		AvailableAvatars: append([]AvatarID(nil), AvailableAvatars...),
	}
}
