# Implementation Plan: Scheduled Tasks

**Branch**: `030-scheduled-tasks` | **Date**: 2026-09-01 | **Spec**: [030-scheduled-tasks/spec.md](spec.md)
**Input**: Feature specification from `/specs/030-scheduled-tasks/spec.md`

## Summary

The Scheduled Tasks system introduces an automated background recurring job runner. It is designed to evaluate, queue, and track standard cron expressions, generating tasks dynamically and dispatching them into the existing worker queue infrastructure. This system will also provide full CRUD, RBAC integration, and multi-tenant constraints for comprehensive administration.

## Technical Context

**Language/Version**: Go 1.22
**Primary Dependencies**: 
- `github.com/robfig/cron/v3` (for cron expression parsing and next run calculation)
- Echo v4 (HTTP handlers)
- GORM (Data tier)
- Casbin (RBAC)
**Storage**: PostgreSQL
**Testing**: testify, testcontainers-go (integration testing)
**Target Platform**: Linux server/Docker container
**Project Type**: REST API Backend
**Constraints**: 
- Must ensure atomic distributed execution (no double-dispatch across horizontal pods).
- Sub-second scheduler evaluation jitter.
- Multi-tenancy aware (`OrganizationID`).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- [x] **I. Production-Ready Foundation**: Graceful shutdown applied to scheduler routines, full `slog` context.
- [x] **II. RBAC is Mandatory**: `scheduler:manage`, `scheduler:view`, and `scheduler:trigger` will be added to the permissions model mapping.
- [x] **III. Soft Deletes**: Entirely covered by incorporating GORM's `deleted_at` scoping.
- [x] **VIII. Organization-Scoped Multi-Tenancy**: The domain uses an optional `OrganizationID`. Global tasks are handled when `uuid.Nil` is applied.
- [x] **IX. Event-Driven Architecture**: Standard `EventBus` signals emitted on create, update, delete, and execution trigger.
- [x] **X. Background Job Processing**: Dedicated background Goroutine (`SchedulerEngine`) manages interval checks and job dispatch asynchronously.

## Project Structure

### Documentation (this feature)

```text
specs/030-scheduled-tasks/
├── plan.md              # This file
├── data-model.md        # Data entities and ER diagram
└── spec.md              # Feature specification
```

### Source Code (repository root)

```text
cmd/
└── api/
    └── main.go                               # Wire up Scheduler && Engine

config/
└── permissions.yaml                          # Add scheduler permissions

internal/
├── config/
│   └── scheduler.go                          # Config mappings
├── domain/
│   ├── scheduled_task.go                     # Entity & DTOs
│   └── scheduler_events.go                   # Event constants
├── http/
│   ├── handler/
│   │   └── scheduler.go                      # Echo handler methods
│   ├── request/
│   │   └── scheduler.go                      # Validated request payloads
│   └── server.go                             # Dependency wiring & routing setup
├── repository/
│   └── scheduled_task.go                     # CRUD repository interface & GORM impl
└── service/
    ├── scheduler.go                          # Business logic CRUD + Manual Trigger
    └── scheduler_engine.go                   # Background Ticker evaluating Cron rules

migrations/
└── 000036_scheduled_tasks.up.sql             # Database schemas (UP)
└── 000036_scheduled_tasks.down.sql           # Database schemas (DOWN)
```

**Structure Decision**: The implementation expands the single-project backend monolith, fitting perfectly into the existing Clean Architecture layering approach (Domain, Repository, Service, HTTP Handler).

## Phased Implementation Plan

### Phase 1: Config, Domain, EventBus, Migration
- Create `internal/config/scheduler.go` with interval settings.
- Implement `internal/domain/scheduled_task.go` containing GORM representations and JSON/REST DTO entities.
- Integrate event constants to `internal/domain/scheduler_events.go`.
- Write `migrations/000036_scheduled_tasks.up.sql` (Note: Uses 36 to continue the migration sequence) & `.down.sql` to instantiate physical schema.
- Update `config/permissions.yaml` with:
  - `scheduler:view`
  - `scheduler:manage`
  - `scheduler:trigger`

### Phase 2: Repository Layer
- Create `internal/repository/scheduled_task.go`.
- Implement `ScheduledTaskRepository` interface supporting:
  - `Create`, `Update`, `FindByID`, `FindAllPaginated`, `SoftDelete`.
  - `FindDueTasks(limit time.Time)` -> Polls `next_run_at <= time.Now()`.
  - Ensure operations inject `ctx` for tracing and use correct atomic `.WithContext(ctx)` scope chains.

### Phase 3: Scheduler Engine (Background Worker)
- Create `internal/service/scheduler_engine.go`.
- Implement `SchedulerEngine` using a standard Go `ticker` mechanism mapping against DB fetches.
- Integrate locking/idempotency guard rails to guarantee exactly-once dispatch out to the queuing platform.
- Write unit tests validating tick logic and offset polling capabilities.
- **QA Scenario**: Verify Exactly-Once Dispatch
  - **Tool/Setup**: Go unit/integration test mimicking cluster deployment (two overlapping `SchedulerEngine` instances).
  - **Action**: Both engines tick simultaneously requesting identical tasks where `next_run_at <= time.Now()`.
  - **Expected**: Standard Go/GORM concurrency safeguards or Redis lock ensure exactly one instance dispatches the job payload onto the event bus or queue. Validate via a mocked counter asserting `Count == 1`.

### Phase 4: Service Layer 
- Create `internal/service/scheduler.go`.
- Build application logic containing permission pre-checks via existing context metadata injection mappings (User, Org).
- Compute `next_run_at` logic upon Create/Update mapping against standard cron (via `robfig/cron`).
- Hook triggers firing manual dispatches natively.
- Enforce Audit Log emission covering Creation, Modification, Toggling, and Trigger events.
- **QA Scenario**: Verify CRUD Business Logic & Audit Emissions
  - **Tool/Setup**: In-memory Service test suite (`scheduler_test.go`) bound to mocked `EventBus` and `AuditService`.
  - **Action**: Fire a `Create` request supplying `"@daily"`. Fetch it. Fire an `Update` request changing cron to `"@hourly"`.
  - **Expected**: Computed `next_run_at` maps correctly to `00:00` and subsequently the next top-of-hour. Furthermore, assertions must verify `auditService.LogAction` receives exactly two payloads describing the creation and modification.

### Phase 5: HTTP Handler
- Create `internal/http/handler/scheduler.go`.
- Attach `POST`, `GET`, `PUT`, `DELETE` pathways mapping to corresponding service routes on `/api/v1/scheduled-tasks`.
- Implement `POST /api/v1/scheduled-tasks/:id/trigger` mapped to 202 Accepted.
- Implement strict payload request validation in `internal/http/request/scheduler.go`.
- Enforce casbin authorization filters on route groupings.
- **QA Scenario**: End-to-End API Integration
  - **Tool/Setup**: Local API running on `:8080` (or `testcontainers` integration suite). Valid Admin JWT required.
  - **Action**:
    1. `curl -X POST -H "Authorization: Bearer $JWT" -d '{"name":"test", "cron_expression":"@every 5m", "action_payload":"{}"}' /api/v1/scheduled-tasks`
    2. `curl -X POST -H "Authorization: Bearer $JWT" /api/v1/scheduled-tasks/:id/trigger`
  - **Expected**:
    1. Steps yield `201 Created` returning the task DTO.
    2. Trigger yields `202 Accepted` responding immediately before processing. Unauthorized inputs yield `403 Forbidden` backing Casbin logic.

### Phase 6: Server Wiring & Integration
- Wire components via constructor chaining inside `cmd/api/main.go`.
- Ensure gracefully orchestrated Start/Stop callbacks on `SchedulerEngine`.
- Hook handler route registrations up in `internal/http/server.go`.
- Implement Integration Tests targeting Scheduler logic within `tests/integration/scheduler_test.go` firing real queries out toward testcontainers infrastructure.
