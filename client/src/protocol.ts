export type PlayerId = number;
export type ShotId = number;

export type AvatarId = 'robot_expressive' | 'xbot' | string;

export interface Vec3 {
  x: number;
  y: number;
  z: number;
}

export interface Aabb {
  min: Vec3;
  max: Vec3;
}

export interface JumpPad {
  position: Vec3;
  radius: number;
  jump_speed: number;
  launch_velocity?: Vec3;
}

export interface Portal {
  position: Vec3;
  radius: number;
  destination: Vec3;
}

export interface Arena {
  bounds: Aabb;
  obstacles: Aabb[];
  spawns: Vec3[];
  jump_pads?: JumpPad[];
  portals?: Portal[];
  fog: {
    near: number;
    far: number;
    density: number;
  };
}

export interface Rules {
  protocol_version: number;
  tick_rate: number;
  snapshot_rate: number;
  max_players: number;
  round_seconds: number;
  intermission_seconds: number;
  move_speed: number;
  jump_speed: number;
  gravity: number;
  scoped_move_speed_multiplier: number;
  player_half_width: number;
  player_half_depth: number;
  player_height: number;
  eye_height: number;
  max_health: number;
  body_damage: number;
  head_damage: number;
  body_kill_score: number;
  head_kill_score: number;
  respawn_delay: number;
  bullet_speed: number;
  shot_max_age: number;
  reload_delay: number;
  history_seconds: number;
  max_rewind_seconds: number;
  weapons: WeaponDef[];
  available_avatars: AvatarId[];
}

export type WeaponKind = 'projectile' | 'hitscan' | 'melee' | string;

export interface WeaponDef {
  id: number;
  name: string;
  kind: WeaponKind;
  unlock_streak: number;
  cooldown: number;
  body_damage: number;
  head_damage: number;
  charge_seconds: number;
  move_speed_mul: number;
  scoped_move_mul: number;
  gravity_mul: number;
  jump_mul: number;
  projectile_speed: number;
  gravity_scale: number;
  range: number;
  max_age: number;
  splash_radius: number;
  splash_damage: number;
  penetrates_walls: boolean;
  phase_obstacles: boolean;
  pellet_count: number;
  spread_deg: number;
  scope_mode: string;
  scoped_range_mul: number;
  launch_impulse: number;
  launch_cone_deg: number;
  color: number;
  sound: string;
  view_model: string;
  reveal_mode: string;
}

export interface PlayerInput {
  forward: boolean;
  back: boolean;
  left: boolean;
  right: boolean;
  jump: boolean;
  scoped: boolean;
  yaw: number;
  pitch: number;
  weapon: number;
  sequence: number;
}

export interface PlayerSnapshot {
  id: PlayerId;
  name: string;
  avatar_id: AvatarId;
  position: Vec3;
  velocity: Vec3;
  yaw: number;
  pitch: number;
  scoped: boolean;
  on_ground: boolean;
  health: number;
  alive: boolean;
  respawn_at: number;
  reload_ready_at: number;
  score: number;
  kills: number;
  deaths: number;
  streak: number;
  weapon: number;
  sequence: number;
  is_bot: boolean;
}

export interface ShotSnapshot {
  shot_id: ShotId;
  shooter: PlayerId;
  origin: Vec3;
  velocity: Vec3;
  position: Vec3;
  fired_at: number;
  max_age: number;
  weapon: number;
}

export type MatchPhase = 'playing' | 'intermission' | string;

export interface Snapshot {
  time: number;
  round: number;
  phase: MatchPhase;
  round_time: number;
  intermission_time: number;
  players: PlayerSnapshot[];
  standings: PlayerSnapshot[];
  shots: ShotSnapshot[];
  active_shots: number;
}

export interface PlayerJoinedEvent {
  player: PlayerSnapshot;
}

export interface PlayerLeftEvent {
  player: PlayerId;
  reason: 'left' | 'disconnected' | 'idle_timeout' | 'rate_limited' | 'message_too_large' | 'practice_removed' | string;
}

export interface ShotFiredEvent {
  shot_id: ShotId;
  shooter: PlayerId;
  origin: Vec3;
  velocity: Vec3;
  fired_at: number;
  weapon: number;
}

export type ShotResult = 'hit_head' | 'hit_body' | 'hit_world' | 'expired' | 'rejected' | string;

export interface ShotResolvedEvent {
  shot_id: ShotId;
  shooter: PlayerId;
  target: PlayerId;
  result: ShotResult;
  position: Vec3;
  impact_time: number;
  travel_time: number;
  damage: number;
  target_health: number;
  killed: boolean;
  score_awarded: number;
  players_hit?: number;
  reject_reason?: string;
  reload_ready_at?: number;
}

export interface PlayerDiedEvent {
  player: PlayerId;
  killer: PlayerId;
  shot_id: ShotId;
  result: ShotResult;
  position: Vec3;
  respawn_at: number;
  score_awarded: number;
  killer_score: number;
  killer_streak: number;
}

export interface PlayerRespawnedEvent {
  player: PlayerId;
  position: Vec3;
  health: number;
  reload_ready_at: number;
}

export interface MatchStartedEvent {
  round: number;
  round_ends_at: number;
}

export interface MatchEndedEvent {
  round: number;
  standings: PlayerSnapshot[];
}

export interface ChatEvent {
  player: PlayerId;
  name: string;
  text: string;
}

export interface GameEvent {
  type:
    | 'player_joined'
    | 'player_left'
    | 'shot_fired'
    | 'shot_rejected'
    | 'shot_resolved'
    | 'player_died'
    | 'player_respawned'
    | 'match_started'
    | 'match_ended'
    | 'chat'
    | string;
  time: number;
  player_joined?: PlayerJoinedEvent;
  player_left?: PlayerLeftEvent;
  shot_fired?: ShotFiredEvent;
  shot_resolved?: ShotResolvedEvent;
  player_died?: PlayerDiedEvent;
  player_respawned?: PlayerRespawnedEvent;
  match_started?: MatchStartedEvent;
  match_ended?: MatchEndedEvent;
  chat?: ChatEvent;
}

export interface ServerMessage {
  type: 'joined' | 'pong' | 'input_ack' | 'shoot_ack' | 'charge_ack' | 'snapshot' | 'events' | 'error' | 'left' | string;
  player_id?: PlayerId;
  shot_id?: ShotId;
  sequence?: number;
  snapshot?: Snapshot;
  events?: GameEvent[];
  arena?: Arena;
  rules?: Rules;
  code?: string;
  error?: string;
  reject_reason?: string;
  reload_ready_at?: number;
  client_time?: number;
  server_time?: number;
}

export interface JoinedMessage extends ServerMessage {
  type: 'joined';
  player_id: PlayerId;
  snapshot: Snapshot;
  arena: Arena;
  rules: Rules;
  server_time: number;
}
