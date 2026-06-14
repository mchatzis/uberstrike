package game

type PlayerID uint32
type ShotID uint32

type AvatarID string

const (
	AvatarRobotExpressive AvatarID = "robot_expressive"
	AvatarXBot            AvatarID = "xbot"
)

type JoinRejectReason string

const (
	JoinRejectRoomFull JoinRejectReason = "room_full"
)

type JoinOutcome struct {
	PlayerID     PlayerID         `json:"player_id,omitempty"`
	Accepted     bool             `json:"accepted"`
	RejectReason JoinRejectReason `json:"reject_reason,omitempty"`
}

type PlayerInput struct {
	Forward  bool    `json:"forward"`
	Back     bool    `json:"back"`
	Left     bool    `json:"left"`
	Right    bool    `json:"right"`
	Jump     bool    `json:"jump"`
	Scoped   bool    `json:"scoped"`
	Yaw      float32 `json:"yaw"`
	Pitch    float32 `json:"pitch"`
	Weapon   uint8   `json:"weapon"`
	Sequence uint32  `json:"sequence"`
}

type InputRejectReason string

const (
	InputRejectInvalidPlayer InputRejectReason = "invalid_player"
	InputRejectBot           InputRejectReason = "bot"
	InputRejectStale         InputRejectReason = "stale"
	InputRejectIntermission  InputRejectReason = "intermission"
)

type InputOutcome struct {
	Accepted     bool              `json:"accepted"`
	Sequence     uint32            `json:"sequence,omitempty"`
	RejectReason InputRejectReason `json:"reject_reason,omitempty"`
}

type Player struct {
	ID              PlayerID
	Name            string
	AvatarID        AvatarID
	Pos             Vec3
	Vel             Vec3
	Yaw             float32
	Pitch           float32
	Input           PlayerInput
	OnGround        bool
	Health          int
	Alive           bool
	Score           int
	Kills           int
	Deaths          int
	Streak          int
	LastShotAt      [WeaponCount]float64
	ChargingWeapon  uint8
	ChargeStartedAt float64
	Charging        bool
	RespawnAt       float64
	IsBot           bool
	BotKind         BotKind
	BotNextAt       float64
}

type BotKind int

const (
	BotNone BotKind = iota
	BotStationary
	BotMoving
	BotJumping
)

type Shot struct {
	ID       ShotID
	Shooter  PlayerID
	Origin   Vec3
	Velocity Vec3
	FiredAt  float64
	LastTime float64
	MaxAge   float64
	Weapon   uint8
	Resolved bool
}

type ShotResult string

const (
	ShotHitHead  ShotResult = "hit_head"
	ShotHitBody  ShotResult = "hit_body"
	ShotHitWorld ShotResult = "hit_world"
	ShotExpired  ShotResult = "expired"
	ShotRejected ShotResult = "rejected"
)

type ShotRejectReason string

const (
	ShotRejectInvalidPlayer  ShotRejectReason = "invalid_player"
	ShotRejectNotAlive       ShotRejectReason = "not_alive"
	ShotRejectReload         ShotRejectReason = "reload"
	ShotRejectIntermission   ShotRejectReason = "intermission"
	ShotRejectChargeRequired ShotRejectReason = "charge_required"
)

type Phase string

const (
	PhasePlaying      Phase = "playing"
	PhaseIntermission Phase = "intermission"
)

type ShootOutcome struct {
	ShotID        ShotID           `json:"shot_id,omitempty"`
	Accepted      bool             `json:"accepted"`
	RejectReason  ShotRejectReason `json:"reject_reason,omitempty"`
	ReloadReadyAt float64          `json:"reload_ready_at,omitempty"`
}

type LeaveReason string

const (
	LeaveReasonLeft            LeaveReason = "left"
	LeaveReasonDisconnected    LeaveReason = "disconnected"
	LeaveReasonIdleTimeout     LeaveReason = "idle_timeout"
	LeaveReasonRateLimited     LeaveReason = "rate_limited"
	LeaveReasonMessageTooLarge LeaveReason = "message_too_large"
	LeaveReasonPracticeRemoved LeaveReason = "practice_removed"
)

type PlayerSnapshot struct {
	ID            PlayerID `json:"id"`
	Name          string   `json:"name"`
	AvatarID      AvatarID `json:"avatar_id"`
	Position      Vec3     `json:"position"`
	Velocity      Vec3     `json:"velocity"`
	Yaw           float32  `json:"yaw"`
	Pitch         float32  `json:"pitch"`
	Scoped        bool     `json:"scoped"`
	OnGround      bool     `json:"on_ground"`
	Health        int      `json:"health"`
	Alive         bool     `json:"alive"`
	RespawnAt     float64  `json:"respawn_at"`
	ReloadReadyAt float64  `json:"reload_ready_at"`
	Score         int      `json:"score"`
	Kills         int      `json:"kills"`
	Deaths        int      `json:"deaths"`
	Streak        int      `json:"streak"`
	Weapon        uint8    `json:"weapon"`
	Sequence      uint32   `json:"sequence"`
	IsBot         bool     `json:"is_bot"`
}

type Snapshot struct {
	Time             float64          `json:"time"`
	Round            int              `json:"round"`
	Phase            Phase            `json:"phase"`
	RoundTime        float64          `json:"round_time"`
	IntermissionTime float64          `json:"intermission_time"`
	Players          []PlayerSnapshot `json:"players"`
	Standings        []PlayerSnapshot `json:"standings"`
	Shots            []ShotSnapshot   `json:"shots"`
	ActiveShots      int              `json:"active_shots"`
}

type Event struct {
	Type string  `json:"type"`
	Time float64 `json:"time"`

	PlayerJoined    *PlayerJoinedEvent    `json:"player_joined,omitempty"`
	PlayerLeft      *PlayerLeftEvent      `json:"player_left,omitempty"`
	ShotFired       *ShotFiredEvent       `json:"shot_fired,omitempty"`
	ShotResolved    *ShotResolvedEvent    `json:"shot_resolved,omitempty"`
	PlayerDied      *PlayerDiedEvent      `json:"player_died,omitempty"`
	PlayerRespawned *PlayerRespawnedEvent `json:"player_respawned,omitempty"`
	MatchStarted    *MatchStartedEvent    `json:"match_started,omitempty"`
	MatchEnded      *MatchEndedEvent      `json:"match_ended,omitempty"`
	Chat            *ChatEvent            `json:"chat,omitempty"`
}

type ChatEvent struct {
	Player PlayerID `json:"player"`
	Name   string   `json:"name"`
	Text   string   `json:"text"`
}

type StreamMessage struct {
	Type     string
	Snapshot Snapshot
	Events   []Event
}

type Rules struct {
	ProtocolVersion int `json:"protocol_version"`

	TickRate     int `json:"tick_rate"`
	SnapshotRate int `json:"snapshot_rate"`

	MaxPlayers          int     `json:"max_players"`
	RoundSeconds        float64 `json:"round_seconds"`
	IntermissionSeconds float64 `json:"intermission_seconds"`

	MoveSpeed float32 `json:"move_speed"`
	JumpSpeed float32 `json:"jump_speed"`
	Gravity   float32 `json:"gravity"`

	ScopedMoveSpeedMultiplier float32 `json:"scoped_move_speed_multiplier"`

	PlayerHalfWidth float32 `json:"player_half_width"`
	PlayerHalfDepth float32 `json:"player_half_depth"`
	PlayerHeight    float32 `json:"player_height"`
	EyeHeight       float32 `json:"eye_height"`

	MaxHealth     int     `json:"max_health"`
	BodyDamage    int     `json:"body_damage"`
	HeadDamage    int     `json:"head_damage"`
	BodyKillScore int     `json:"body_kill_score"`
	HeadKillScore int     `json:"head_kill_score"`
	RespawnDelay  float64 `json:"respawn_delay"`

	BulletSpeed float32 `json:"bullet_speed"`
	ShotMaxAge  float64 `json:"shot_max_age"`
	ReloadDelay float64 `json:"reload_delay"`

	HistorySeconds   float64 `json:"history_seconds"`
	MaxRewindSeconds float64 `json:"max_rewind_seconds"`

	Weapons []WeaponDef `json:"weapons"`

	AvailableAvatars []AvatarID `json:"available_avatars"`
}

type RoomStats struct {
	Time          float64 `json:"time"`
	Round         int     `json:"round"`
	RoundTime     float64 `json:"round_time"`
	Players       int     `json:"players"`
	Humans        int     `json:"humans"`
	Bots          int     `json:"bots"`
	Alive         int     `json:"alive"`
	ActiveShots   int     `json:"active_shots"`
	PendingEvents int     `json:"pending_events"`
}

type RuntimeStats struct {
	Room RoomStats `json:"room"`

	Subscribers  int `json:"subscribers"`
	CommandQueue int `json:"command_queue"`

	Ticks                   uint64 `json:"ticks"`
	SnapshotsPublished      uint64 `json:"snapshots_published"`
	EventBatchesPublished   uint64 `json:"event_batches_published"`
	EventsPublished         uint64 `json:"events_published"`
	CommandsHandled         uint64 `json:"commands_handled"`
	DroppedSnapshotMessages uint64 `json:"dropped_snapshot_messages"`
	DroppedEventMessages    uint64 `json:"dropped_event_messages"`
	DroppedStreamMessages   uint64 `json:"dropped_stream_messages"`

	LastTickSeconds float64 `json:"last_tick_seconds"`
	MaxTickSeconds  float64 `json:"max_tick_seconds"`
	RecentEvents    int     `json:"recent_events"`
}

type PlayerJoinedEvent struct {
	Player PlayerSnapshot `json:"player"`
}

type PlayerLeftEvent struct {
	Player PlayerID    `json:"player"`
	Reason LeaveReason `json:"reason"`
}

type ShotSnapshot struct {
	ShotID   ShotID   `json:"shot_id"`
	Shooter  PlayerID `json:"shooter"`
	Origin   Vec3     `json:"origin"`
	Velocity Vec3     `json:"velocity"`
	Position Vec3     `json:"position"`
	FiredAt  float64  `json:"fired_at"`
	MaxAge   float64  `json:"max_age"`
	Weapon   uint8    `json:"weapon"`
}

type ShotFiredEvent struct {
	ShotID   ShotID   `json:"shot_id"`
	Shooter  PlayerID `json:"shooter"`
	Origin   Vec3     `json:"origin"`
	Velocity Vec3     `json:"velocity"`
	FiredAt  float64  `json:"fired_at"`
	Weapon   uint8    `json:"weapon"`
}

type ShotResolvedEvent struct {
	ShotID        ShotID           `json:"shot_id"`
	Shooter       PlayerID         `json:"shooter"`
	Target        PlayerID         `json:"target"`
	Result        ShotResult       `json:"result"`
	Position      Vec3             `json:"position"`
	ImpactTime    float64          `json:"impact_time"`
	TravelTime    float64          `json:"travel_time"`
	Damage        int              `json:"damage"`
	TargetHealth  int              `json:"target_health"`
	Killed        bool             `json:"killed"`
	ScoreAwarded  int              `json:"score_awarded"`
	PlayersHit    int              `json:"players_hit,omitempty"`
	RejectReason  ShotRejectReason `json:"reject_reason,omitempty"`
	ReloadReadyAt float64          `json:"reload_ready_at,omitempty"`
}

type PlayerDiedEvent struct {
	Player       PlayerID   `json:"player"`
	Killer       PlayerID   `json:"killer"`
	ShotID       ShotID     `json:"shot_id"`
	Result       ShotResult `json:"result"`
	Position     Vec3       `json:"position"`
	RespawnAt    float64    `json:"respawn_at"`
	ScoreAwarded int        `json:"score_awarded"`
	KillerScore  int        `json:"killer_score"`
	KillerStreak int        `json:"killer_streak"`
}

type PlayerRespawnedEvent struct {
	Player        PlayerID `json:"player"`
	Position      Vec3     `json:"position"`
	Health        int      `json:"health"`
	ReloadReadyAt float64  `json:"reload_ready_at"`
}

type MatchStartedEvent struct {
	Round       int     `json:"round"`
	RoundEndsAt float64 `json:"round_ends_at"`
}

type MatchEndedEvent struct {
	Round     int              `json:"round"`
	Standings []PlayerSnapshot `json:"standings"`
}
