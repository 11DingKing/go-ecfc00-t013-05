# 祁连山华隆保护站 · 管护协同调度平台

A self-contained Go backend that coordinates patrol dispatch, fire triage,
infrared-camera verification, livestock-trespass enforcement, and herder voice
feedback for the Qilian Mountain Hualong Protection Station. It serves five
roles (patroller, dispatcher, enforcer, researcher, herder) around four entity
types (patrol task, infrared camera, trespass event, fire/hazard report) and
enforces five time- and concurrency-based business rules with offline failure
recovery.

## Business rules implemented

- Fire triage within 15 minutes, else auto-escalation to the forestry bureau.
- No duplicate patrol dispatch in the same grid and overlapping time slot.
- Patrol track interruption beyond 30 minutes triggers an alarm requiring callback confirmation.
- Infrared images must be verified/archived within 48 hours of capture.
- Trespass events must be assigned to the nearest patroller within 2 hours.
- Concurrent fire reports or work-order grabs are deduplicated by timestamp and
  location: first grabber locks, late grabber becomes a collaborator with trace.
- Offline terminals buffer reports locally and replay them in sequence on
  recovery; failed replays retry three times, then alert the dispatcher for
  manual takeover.

## Project layout

```
cmd/server/         HTTP server entry point + background worker bootstrap
internal/config/    JSON + env configuration with duration parsing
internal/domain/    entities, value objects, state machines, clock/ID/alert types
internal/store/     thread-safe in-memory persistence with atomic rule guards
internal/service/   application orchestration: dispatch, fire, camera, trespass, offline
internal/api/       HTTP handlers, routing, role middleware
internal/worker/    background sweeps for all time-based rules + offline replay
```

## Configuration

Defaults are baked in and overridable via `config.json` (read from the working
directory or `CONFIG_PATH`) and the `HTTP_ADDR`, `TICK_INTERVAL`, and
`FIRE_TRIAGE_TIMEOUT` environment variables. The server listens on `:59596`.

## Running locally

```
go run ./cmd/server
```

Health check:

```
curl http://localhost:59596/healthz
```

## Docker

Build and run (defaults to amd64; supports arm64 via buildx):

```
docker build -t qilian-patrol .
docker run --rm -p 59596:59596 qilian-patrol
```

Multi-arch build:

```
docker buildx build --platform linux/amd64,linux/arm64 -t qilian-patrol .
```

## Main HTTP API

| Method | Path | Role | Description |
| ------ | ---- | ---- | ----------- |
| POST | `/api/patrol-tasks` | dispatcher | Dispatch a patrol task to a grid/slot |
| POST | `/api/patrol-tasks/{id}/accept` | patroller | Grab a task (first locks, late = collaborator) |
| POST | `/api/patrol-tasks/{id}/start` | patroller | Start a task |
| POST | `/api/patrol-tasks/{id}/complete` | patroller | Complete a task |
| POST | `/api/patrol-tasks/{id}/track` | patroller | Report a track breadcrumb |
| POST | `/api/patrol-tasks/{id}/track/confirm` | dispatcher/patroller | Confirm a track interruption callback |
| POST | `/api/officers` | dispatcher | Register a patroller (for nearest selection) |
| POST | `/api/fires` | patroller | Report a fire (auto dedup) |
| POST | `/api/fires/{id}/triage` | dispatcher | Triage a fire within 15 min |
| GET | `/api/fires` / `/api/fires/{id}` | any | List / get fires |
| POST | `/api/cameras` | dispatcher/researcher | Register a camera station |
| POST | `/api/cameras/{id}/images` | any | Upload an infrared capture |
| POST | `/api/images/{id}/claim` | researcher | Claim an image for verification |
| POST | `/api/images/{id}/verify` | researcher | Verify species |
| POST | `/api/images/{id}/archive` | researcher | Archive a verified image |
| POST | `/api/trespass` | patroller/herder | Report a trespass event |
| POST | `/api/trespass/{id}/assign` | dispatcher | Assign a specific patroller |
| POST | `/api/trespass/{id}/assign-nearest` | dispatcher | Assign the nearest patroller |
| POST | `/api/trespass/{id}/arrive` | patroller | Mark patroller on scene |
| POST | `/api/trespass/{id}/remediation` | enforcer | Issue a remediation order |
| POST | `/api/trespass/{id}/fulfill` | enforcer/patroller | Close after remediation |
| POST | `/api/offline/submit` | patroller | Replay a batch of offline events in sequence |
| GET | `/api/offline/status` | any | Outbox status |
| POST | `/api/voice` | herder | Submit a voice message |
| GET | `/api/voice` | dispatcher | List voice messages |
| GET | `/api/alerts` | dispatcher/enforcer | List generated alerts |

Roles are selected with the `X-Role` header (`patroller`, `dispatcher`,
`enforcer`, `researcher`, `herder`).

## Testing

```
go fmt ./...
go mod tidy
go mod verify
go list -mod=readonly -m all
go build ./...
go test -timeout=120s -count=1 ./...
```

Tests cover normal paths, error paths, state transitions, concurrency
(contention on work-order grabs), and failure recovery (offline retry +
dispatcher takeover), with no dependency on external services.
