# Robot Sniper Design Decisions

## Game Direction

Robot Sniper is a playful vertical sniper arena, not a generic FPS or austere tactical duel.

The core fantasy is climbing through a foggy 3D arena, finding strange angles, hiding among vertical structures, and landing satisfying long-range shots with projectile drop.

## Product Scope

- Desktop browser game.
- Three.js client.
- Reuse existing robot/avatar assets.
- Reuse existing sound assets where they fit.
- Free-for-all multiplayer as the baseline mode.
- Small arena population.
- Practice bots when a player is alone.
- No mobile support for the baseline.
- No Vibe Jam, portal, Discord, or external social/event flows.

## Match Shape

The preferred baseline is short rounds rather than an endless shared session.

Rounds give the game structure, reset stale state, and make score meaningful. Exact round length and player cap remain tunable.

## Arena Direction

Use a designed vertical arena for the first version, not random box generation as the primary experience.

The map should prioritize readable sightlines, high-ground opportunities, useful cover, fair spawn points, and fog-enhanced distance play.

## Movement

Movement should be simple, responsive, and predictable:

- Move.
- Strafe.
- Jump.
- Navigate platforms and vertical routes.

Verticality should come first from map design rather than complex climbing systems.

## Combat

Use one primary sniper-style weapon for the baseline.

- Projectile drop is core to the game identity.
- Shots should have travel time and delayed resolution.
- Headshots should be highly rewarding.
- Body shots should matter but usually not end a fight instantly.
- Reload/cooldown timing is an important tuning lever.

## Shot Model

Shots should be server-owned ballistic trajectories with delayed resolution.

The server validates the shot, creates a trajectory, advances it over time, and resolves hits when the bullet would actually arrive. Clients render shot feedback from events rather than receiving every bullet position as continuous world state.

This keeps bullet travel, drop, suspense, and leading targets without requiring every bullet to be replicated as a constantly synchronized object.

## Multiplayer State Model

Use a clear distinction between snapshots and events.

Snapshots describe continuous state such as player position, rotation, velocity/movement state, health, and alive/dead status.

Events describe discrete moments such as shots, hits, deaths, respawns, score changes, joins, leaves, and match transitions.

## Authority And Responsiveness

The match state should be authoritative, while the local player should still feel immediate.

- Clients send player intent, not trusted final positions.
- The local player uses prediction and reconciliation.
- Remote players use snapshot interpolation.
- Shot validation is authoritative.
- Lag compensation should be bounded and conservative.

## Network Scope

Do not implement interest management in the MVP.

Initially, all active player snapshots can be broadcast to all clients at a sane rate. The protocol should remain compatible with future filtering or prioritization, but visibility filtering, line-of-sight checks, and scoped interest cones are deferred.

This keeps the first version easier to tune and debug.

## Performance Approach

Do not optimize around server CPU or memory alone.

The important measurements are player feel, frame rate, latency, snapshot rate, bandwidth, prediction error, reconciliation corrections, shot travel time, and shot resolution clarity.

## MVP Bias

Prefer simple, observable systems over clever systems.

The first version should prove the feel of climbing, fog, movement, aiming, ballistic shots, headshots, bots, and short rounds before adding scaling features, extra weapons, complex movement, or sophisticated networking optimizations.

## Deferred

- Interest management.
- True visibility or line-of-sight filtering.
- Mobile controls.
- Multiple weapons.
- Advanced climbing.
- Random maps as the primary mode.
- Spectators.
- Persistent accounts or progression.
- Chat.
- Ranked matchmaking.
