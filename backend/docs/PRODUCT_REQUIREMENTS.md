# Robot Sniper Product Brief

## Summary

Robot Sniper is a desktop browser-based multiplayer first-person shooter. Players control animated robots in a compact 3D arena, using movement, jumping, scoped aiming, and projectile drop to eliminate opponents.

The product should be quick to join, responsive to play, and small enough to run as a focused multiplayer web game without accounts, persistence, or heavy meta-systems.

## Fixed Product Choices

- The client experience should be built with Three.js.
- The existing robot/avatar assets should be reused.
- The existing sound assets should be reused where they still fit the interaction.
- The baseline experience targets desktop browsers only.

This brief does not prescribe backend language, hosting provider, database, network protocol, server architecture, deployment model, or code organization.

## Core Experience

1. A player opens the game in a desktop browser.
2. The player enters a short display name and joins an arena.
3. The player moves, jumps, aims, shoots, takes cover, and fights other players.
4. Hits reduce health; eliminations update score, kills, and deaths.
5. Eliminated players receive clear feedback and respawn after a short delay.
6. If alone, the player can still practice against bot targets.

## Gameplay Requirements

- First-person 3D arena combat.
- Free-for-all multiplayer as the baseline mode.
- Keyboard movement: forward, backward, strafe left, strafe right, jump.
- Mouse look, primary fire, and scoped/aim-down-sights interaction.
- Projectiles should have visible or understandable travel and gravity/drop.
- Shooting should have a cooldown/reload interval.
- Players start with full health.
- Body hits deal partial damage.
- Headshots are lethal or meaningfully more damaging than body hits.
- Dead players are temporarily removed from active combat and then respawn.
- Practice bots should appear when only one human player is present.

## Arena Requirements

- The arena is a bounded 3D space with a floor and solid obstacles/platforms.
- Obstacles should provide cover and vertical play.
- Spawn and respawn locations should be distributed across the playable space.
- Players should not pass through solid geometry or leave the playable area.
- The arena should remain readable at sniper distances.

## Scoring And Status

- Track each player's display name, health, score, kills, deaths, and alive/dead state.
- Award score and kills for eliminations.
- Award more score for headshot eliminations than body-shot eliminations.
- Show a scoreboard sorted by score.
- Highlight the local player in the scoreboard.

## User Interface

- Join screen with game title, name input, and join action.
- In-game health display.
- Crosshair and scoped aiming overlay.
- Hit, damage, kill, score, and death feedback.
- Scoreboard.
- Desktop controls reference.
- Clear transient messages for join errors, disconnects, kicks, or rate limits.
- Name labels for other players when useful and readable.

## Feel And Performance

- Local movement and aiming should feel immediate.
- Remote players should move smoothly enough to track and shoot.
- Hit and death feedback should arrive quickly enough to feel connected to the action.
- The game should tolerate ordinary consumer network latency without severe rubber-banding.
- Performance should be evaluated by player feel, frame rate, latency, bandwidth, and update smoothness, not only server CPU or memory.

## Fairness And Abuse Protection

- Limit arena capacity to a small, readable player count.
- Reject malformed or impossible gameplay input.
- Enforce movement, health, score, firing rate, and hit rules consistently.
- Sanitize player display names before showing them.
- Remove disconnected players cleanly.
- Prevent idle or abusive clients from degrading the match.

## Non-Goals

- Mobile support.
- Account system.
- Persistent progression.
- Teams.
- Chat.
- Discord/community links in the product UI.
- Portal, Vibe Jam, web-ring, or external world navigation flows.
- A mandated backend stack or deployment platform.

## Open Questions

- Should the arena player cap be 10, 15, or configurable?
- Should matches have a fixed time limit or run continuously?
- Should scores reset per match, per server session, or when a player leaves?
- Should bots count toward score exactly like human players?
- Should the arena be fixed, random, seeded, or selectable?
