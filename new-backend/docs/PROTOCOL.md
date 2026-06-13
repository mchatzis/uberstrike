# Backend Protocol

The first client protocol is JSON over WebSocket at `GET /socket`.

The protocol is intentionally small while game feel is still being tuned. Clients send intent; the server owns match state.

## Client Messages

Join:

```json
{"type":"join","name":"Player","avatar_id":"robot_expressive"}
```

Ping:

```json
{"type":"ping","client_time":123.45}
```

Input:

```json
{"type":"input","input":{"forward":true,"yaw":0,"pitch":0,"sequence":1}}
```

Shoot:

```json
{"type":"shoot","estimated_fire_time":12.34}
```

Leave:

```json
{"type":"leave"}
```

## Server Messages

Joined:

```json
{"type":"joined","player_id":1,"server_time":10.5,"arena":{"bounds":{},"obstacles":[],"spawns":[],"fog":{"near":35,"far":150,"density":0.012}},"rules":{"protocol_version":1,"tick_rate":60,"snapshot_rate":30,"move_speed":10,"scoped_move_speed_multiplier":0.45,"bullet_speed":350,"available_avatars":["robot_expressive","xbot"]},"snapshot":{"time":10.5,"round":1,"round_time":289.5,"players":[],"standings":[],"active_shots":0}}
```

Pong:

```json
{"type":"pong","client_time":123.45,"server_time":10.55}
```

Input acknowledged:

```json
{"type":"input_ack","sequence":1,"server_time":10.58}
```

Shot acknowledged:

```json
{"type":"shoot_ack","shot_id":7,"server_time":10.6}
```

Snapshot:

```json
{"type":"snapshot","snapshot":{"time":1.23,"round":1,"round_time":298.77,"players":[],"standings":[],"shots":[{"shot_id":7,"shooter":1,"origin":{"x":0,"y":3.2,"z":0},"velocity":{"x":0,"y":0,"z":350},"position":{"x":0,"y":3.1,"z":17.5},"fired_at":1.18,"max_age":3}],"active_shots":1}}
```

Events:

```json
{"type":"events","events":[{"type":"shot_fired","time":1.23,"shot_fired":{"shot_id":7,"shooter":3,"origin":{"x":1,"y":2,"z":3},"velocity":{"x":0,"y":1,"z":0},"fired_at":1.2}}]}
```

Each event has `type` and `time`, plus one typed payload field named after the event type. Current event types are `player_joined`, `player_left`, `shot_fired`, `shot_rejected`, `shot_resolved`, `player_died`, `player_respawned`, `match_started`, and `match_ended`. `shot_rejected` uses the `shot_resolved` payload with `result: "rejected"`.

`player_left.reason` is one of `left`, `disconnected`, `idle_timeout`, `rate_limited`, `message_too_large`, or `practice_removed`.

Practice bots emit ordinary `player_joined` events when added and `player_left` events with `reason: "practice_removed"` when removed.

`shot_resolved` includes `impact_time`, `travel_time`, `damage`, `target_health`, `killed`, and `score_awarded` so clients can drive projectile impact, hit, damage, kill, and score feedback from events. Damage fields are zero-valued for misses, world impacts, expired shots, and rejected shots.

`shot_rejected` uses the `shot_resolved` payload with `result: "rejected"`, `impact_time` set to the current server-room time, and `reject_reason`. Reload rejections also include `reload_ready_at`.

`player_died` includes the killing shot id, hit result, impact position, respawn time, score awarded, and killer score for killfeed and death HUD feedback. `player_respawned` includes restored health and reload readiness.

Rooms emit `match_started` for round 1 and for each later round reset.

Error:

```json
{"type":"error","code":"join_required","error":"join required"}
```

Current error codes are `invalid_json`, `already_joined`, `join_failed`, `join_rejected`, `join_required`, `input_failed`, `input_rejected`, `shoot_failed`, `shoot_rejected`, and `unknown_message_type`.

Join command errors with `code: "join_rejected"` include `reject_reason`; current join rejection reason is `room_full`.

Input command errors with `code: "input_rejected"` include `sequence` and `reject_reason`. Current input rejection reasons are `invalid_player`, `bot`, and `stale`.

Shoot command errors with `code: "shoot_rejected"` include `reject_reason` and may include `reload_ready_at`. Current shoot rejection reasons are `invalid_player`, `not_alive`, and `reload`.

## Notes

- Snapshots describe continuous state and are disposable.
- Snapshot `players` are stable id-sorted state for interpolation; `standings` are score-sorted for the scoreboard.
- Player snapshots include `avatar_id` so clients can render an existing avatar asset for each player. Unknown join avatars default to `robot_expressive`.
- Player snapshots include `scoped`, `on_ground`, `respawn_at`, and `reload_ready_at` for HUD and prediction feedback.
- Scoped movement is authoritatively slower by `rules.scoped_move_speed_multiplier`; clients should use this for local prediction.
- Snapshot `shots` describe active projectiles that have not resolved yet; `active_shots` is the count.
- Active shots owned by a leaving player are removed when that player leaves.
- Events describe discrete game moments and should drive audio/visual feedback.
- Command acknowledgements describe accepted client commands; snapshots/events remain the source of truth for game state.
- Arena geometry and fog settings are static for a room and are sent on join.
- Game rules/constants are static for a server build and are sent on join so clients can predict movement and render shot timing with the same values as the backend.
- `rules.protocol_version` identifies the wire contract expected by the client.
- After a successful join, `joined` is the first server message for that player. It includes an initial authoritative snapshot so the client can render immediately.
- Clients can estimate server clock offset by sending `ping`, measuring round-trip time, and comparing the echoed `client_time` with `server_time`.
- Clients should send `ping` or gameplay messages regularly; idle WebSocket connections are closed and joined players are removed.
- `shoot.estimated_fire_time` is expressed in server-room seconds. Send `0` if the client does not have a calibrated estimate.
- The server treats `estimated_fire_time` as advisory: invalid, future, or excessively old values are clamped to the authoritative room clock and `rules.max_rewind_seconds`.
- The current format prioritizes readability over bandwidth.
