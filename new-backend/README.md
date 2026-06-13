# Robot Sniper Backend

Go backend for the Robot Sniper rewrite.

## Run

```sh
go run ./cmd/server
```

Default address: `:8080`.

Useful endpoints:

- `GET /health`
- `GET /ready`
- `GET /socket`
- `GET /debug/stats`
- `GET /debug/snapshot`
- `GET /debug/events`
- `GET /debug/rules`
- `GET /debug/arena`
- `GET /debug/players/{id}`
- `POST /debug/join`
- `POST /debug/reset`
- `POST /debug/players/{id}/input`
- `POST /debug/players/{id}/shoot`
- `DELETE /debug/players/{id}`

## Configuration

Environment variables:

- `ADDR`: listen address, default `:8080`
- `ALLOWED_ORIGINS`: comma-separated WebSocket origin patterns
- `DEBUG_ENDPOINTS`: `true`/`false`, default `true`
- `CLIENT_IDLE_TIMEOUT`: Go duration before an idle WebSocket is closed, default `30s`

Default WebSocket origins allow localhost development only.
`GET /debug/events` returns a recent non-destructive event log.
`GET /debug/stats` includes runtime tick/publish counters plus split dropped snapshot/event stream counters for backpressure checks.
`POST /debug/reset` restarts round 1, preserves connected players, clears active shots and scores, and starts a fresh debug event log.
`POST /debug/players/{id}/shoot` accepts an empty body to shoot at the current server time, or JSON with `estimated_fire_time`.
`DELETE /debug/players/{id}` returns `404` when the player is not present.

Example:

```sh
ADDR=:8080 \
ALLOWED_ORIGINS=https://shoot.example.com \
DEBUG_ENDPOINTS=false \
CLIENT_IDLE_TIMEOUT=30s \
go run ./cmd/server
```

## Protocol

See [docs/PROTOCOL.md](docs/PROTOCOL.md).

## Simulation

Run a headless fake-player simulation:

```sh
go run ./cmd/loadsim -players 10 -duration 5s
```

## Docker

```sh
docker build -t robot-sniper-backend .
docker run --rm -p 8080:8080 robot-sniper-backend
```
