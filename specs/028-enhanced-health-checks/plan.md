# Implementation Plan: Enhanced Health Checks

**Branch**: `028-enhanced-health-checks` | **Date**: 2026-07-06 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `/specs/028-enhanced-health-checks/spec.md`

## Summary

Add a new authenticated, admin-only `GET /api/v1/health/detailed` endpoint that returns the health status of every backend component (PostgreSQL, Redis, storage driver, email provider, background workers) in a single response. Existing `/healthz` and `/readyz` endpoints remain byte-for-byte unchanged for Kubernetes compatibility. All component checks run concurrently via `errgroup` with per-check timeouts and an overall response budget. Error messages are sanitized to prevent secret leakage.

## Technical Context

**Language/Version**: Go 1.22+
**Primary Dependencies**: Echo v4, GORM, go-redis/v9, golang.org/x/sync/errgroup, Casbin
**Storage**: PostgreSQL (read-only ping), Redis (read-only ping), storage.Driver (Exists check)
**Testing**: `go test` (unit), testcontainers-go (integration), `go build ./...` + `go vet ./...` (static checks)
**Target Platform**: Linux server (Docker), macOS dev
**Project Type**: Web service (REST API)
**Performance Goals**: Detailed health response < 2s under normal conditions (SC-001), < 5s worst case
**Constraints**: Existing `/healthz` and `/readyz` MUST be unchanged; no secrets in responses; service does NOT hold enforcer; per-component timeout 2s, overall 5s
**Scale/Scope**: 5 component checks, 6 worker health implementations, 4 email provider HealthCheck implementations, ~8 new files, 0 migrations

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Production-Ready Foundation | ✅ PASS | Health checks are explicitly mentioned; structured logging on all checks; graceful degradation via concurrent timeouts |
| II. RBAC Mandatory, Not Hardcoded | ✅ PASS | Uses `health:view` permission via `middleware.RequirePermission`; no hardcoded admin check |
| III. Soft Deletes for Audit | ✅ PASS | No DB entities — not applicable. Audit log uses existing AuditLog entity (soft-deleted by default) |
| IV. Stateless JWT + Revocation | ✅ PASS | Endpoint requires JWT; uses existing auth middleware |
| V. PostgreSQL + Versioned Migrations | ✅ PASS | No migrations needed — all state is ephemeral |
| VI. Multi-Instance Permission Consistency | ✅ PASS | `health:view` permission upserted via `permission:sync`; cached via existing Casbin Redis cache |
| VII. Audit Logging Non-Negotiable | ✅ PASS | Direct `auditService.LogAction()` call in handler (GET endpoints bypass Audit middleware) |
| VIII. Organization-Scoped Multi-Tenancy | ✅ PASS | Health is system-wide, not org-scoped. Permission check uses default domain (no org scope needed) |
| IX. Event-Driven Architecture | ✅ PASS | No EventBus integration needed — health is synchronous, on-demand |
| X. Background Job Processing | ✅ PASS | Workers expose `WorkerHealth` interface; health service reads liveness without affecting worker pools |

**Gate Result**: ✅ PASS — no violations. Proceed to Phase 0.

## Project Structure

### Documentation (this feature)

```text
specs/028-enhanced-health-checks/
├── plan.md              # This file
├── spec.md              # Feature specification
├── research.md          # Phase 0 output — 10 research decisions
├── data-model.md        # Phase 1 output — in-memory entities only (no DB)
├── quickstart.md        # Phase 1 output — usage guide
├── contracts/
│   └── api-v1.md        # Phase 1 output — HTTP API contract
└── tasks.md             # Phase 2 output (created by /speckit.tasks)
```

### Source Code (repository root)

```text
internal/
├── config/
│   ├── health.go               # NEW: DetailedHealthConfig + DefaultDetailedHealthConfig()
│   └── config.go               # MODIFIED: add DetailedHealth field + parseDetailedHealthConfig()
├── service/
│   ├── detailed_health.go      # NEW: DetailedHealthService + ComponentCheckResult + DetailedHealthReport
│   ├── detailed_health_test.go # NEW: unit tests
│   ├── worker_health.go        # NEW: WorkerHealth interface + ErrNotSupported
│   ├── email_provider.go       # MODIFIED: add HealthCheck(ctx) error to interface
│   ├── email_smtp_provider.go  # MODIFIED: implement HealthCheck (TCP EHLO)
│   ├── email_sendgrid_provider.go # MODIFIED: implement HealthCheck (GET /v3/user/account)
│   ├── email_ses_provider.go   # MODIFIED: implement HealthCheck (GetSendQuota)
│   ├── webhook_worker.go       # MODIFIED: add atomic.Bool running + lastProcessedAt + WorkerHealth methods
│   ├── email_worker.go         # MODIFIED: same
│   ├── export_worker.go        # MODIFIED: same
│   ├── import_worker.go        # MODIFIED: same
│   ├── aggregation_worker.go   # MODIFIED: same
│   └── job_worker.go           # MODIFIED: same
├── http/
│   ├── handler/
│   │   └── detailed_health.go  # NEW: DetailedHealthHandler + RegisterRoutes
│   └── server.go               # MODIFIED: wire DetailedHealthHandler + pass workers to service
└── domain/
    └── (no changes — no new entities)

cmd/api/
└── main.go                     # MODIFIED: create DetailedHealthService, wire workers, register handler

config/
└── permissions.yaml            # MODIFIED: add health:view entry

tests/
├── unit/
│   ├── detailed_health_service_test.go  # NEW: unit tests for service
│   ├── detailed_health_config_test.go   # NEW: unit tests for config
│   └── worker_health_test.go            # NEW: unit tests for WorkerHealth impls
└── integration/
    └── detailed_health_handler_test.go  # NEW: integration tests for endpoint
```

**Structure Decision**: Follows existing project layout exactly. No new top-level directories. All new code goes into existing `internal/` subpackages. 5 new files, 12 modified files, 0 migrations.

## Complexity Tracking

No constitution violations — table not needed.

## Implementation Phases

### Phase 1: Config + WorkerHealth Interface + EmailProvider Extension

**Files**:
- NEW: `internal/config/health.go`
- NEW: `internal/service/worker_health.go`
- MODIFIED: `internal/config/config.go` (add DetailedHealth field + parser)
- MODIFIED: `internal/service/email_provider.go` (add `HealthCheck(ctx) error` to interface)
- MODIFIED: `internal/service/email_smtp_provider.go` (implement HealthCheck)
- MODIFIED: `internal/service/email_sendgrid_provider.go` (implement HealthCheck)
- MODIFIED: `internal/service/email_ses_provider.go` (implement HealthCheck)
- MODIFIED: `config/permissions.yaml` (add `health:view`)

**Acceptance**:
- `go build ./...` passes
- `DetailedHealthConfig` has all 8 fields with correct defaults
- All 3 email providers implement `HealthCheck(ctx) error`
- `WorkerHealth` interface defined with `Name()`, `IsAlive()`, `LastProcessedAt()`, `QueueDepth()`
- `permissions.yaml` contains `health:view` entry

**Commit**: `feat(028): add detailed health config, WorkerHealth interface, EmailProvider HealthCheck (Phase 1)`

---

### Phase 2: Worker Liveness Implementations

**Files**:
- MODIFIED: `internal/service/webhook_worker.go` (add atomic.Bool running + lastProcessedAt + WorkerHealth methods)
- MODIFIED: `internal/service/email_worker.go` (same)
- MODIFIED: `internal/service/export_worker.go` (same)
- MODIFIED: `internal/service/import_worker.go` (same)
- MODIFIED: `internal/service/aggregation_worker.go` (same, QueueDepth returns ErrNotSupported)
- MODIFIED: `internal/service/job_worker.go` (same, QueueDepth via JobRepository.CountPending)
- MODIFIED: `internal/repository/job.go` (add `CountPending(ctx) (int64, error)` to interface + impl — counts Redis sorted set)

**Acceptance**:
- `go build ./...` passes
- Each worker has `atomic.Bool` running field set in `Start()`/`Stop()`
- Each worker tracks `lastProcessedAt` via atomic timestamp
- Each worker implements `WorkerHealth` interface
- `WebhookWorker.IsAlive()` returns true after `Start()`, false after `Stop()`

**Commit**: `feat(028): implement WorkerHealth for all 6 background workers (Phase 2)`

---

### Phase 3: DetailedHealthService

**Files**:
- NEW: `internal/service/detailed_health.go`
- NEW: `internal/service/detailed_health_test.go`

**Contents**:
- `ComponentStatus` constants (ok/degraded/unhealthy/not_configured/unknown)
- `ComponentCheckResult` struct
- `DetailedHealthReport` struct
- `DetailedHealthService` struct (does NOT hold enforcer)
- `NewDetailedHealthService(db, redis, storage, emailProvider, workers, cfg, log)` constructor
- `Check(ctx)` method — runs all checks concurrently via errgroup
- Individual check methods: `checkDB`, `checkCache`, `checkStorage`, `checkEmail`, `checkWorkers`
- `sanitizeErrorMessage(err) string` — classified error strings, never raw
- `aggregate(results) ComponentStatus` — ok/degraded/unhealthy aggregation
- Panic recovery wrapper around each check

**Acceptance**:
- `go build ./...` passes
- `go test ./internal/service/... -run DetailedHealth` passes
- All 5 component checks implemented
- Concurrent execution via errgroup with per-check timeouts
- `sanitizeErrorMessage` never returns raw `err.Error()`
- Panic in one check does not crash others
- Service struct does NOT have `enforcer` field

**Commit**: `feat(028): add DetailedHealthService with concurrent component checks (Phase 3)`

---

### Phase 4: Handler + Route Registration + Wiring

**Files**:
- NEW: `internal/http/handler/detailed_health.go`
- MODIFIED: `internal/http/server.go` (wire handler + pass workers to service)
- MODIFIED: `cmd/api/main.go` (create service, register handler, pass workers)

**Contents**:
- `DetailedHealthHandler` struct (service + auditService + enforcer)
- `NewDetailedHealthHandler(service, auditService, enforcer)` constructor
- `RegisterRoutes(api *echo.Group, jwtSecret string)` method
- `Detailed(c echo.Context)` handler — calls service.Check(), audit logs, returns envelope
- Route: `GET /api/v1/health/detailed`
- Middleware: JWT → RequirePermission(enforcer, "health", "view")
- Response: `response.SuccessWithContext()` for 200, `response.ErrorWithContext()` for 503
- Direct `auditService.LogAction()` call (not Audit middleware — GET is skipped)

**Acceptance**:
- `go build ./...` passes
- `go vet ./...` passes
- `GET /api/v1/health/detailed` returns 401 without JWT
- Returns 403 with JWT but without `health:view` permission
- Returns 200 with envelope when all components healthy
- Returns 503 when at least one component unhealthy
- Audit log entry created on each call
- Existing `/healthz` and `/readyz` unchanged (regression test)

**Commit**: `feat(028): add DetailedHealthHandler, route registration, and service wiring (Phase 4)`

---

### Phase 5: Tests + Documentation

**Files**:
- NEW: `tests/unit/detailed_health_service_test.go`
- NEW: `tests/unit/detailed_health_config_test.go`
- NEW: `tests/unit/worker_health_test.go`
- NEW: `tests/integration/detailed_health_handler_test.go`
- MODIFIED: `docs/FEATURE_STATUS.md` (mark Enhanced Health as ✅ FULLY IMPLEMENTED)
- MODIFIED: `AGENTS.md` (add to WHERE TO LOOK table)

**Test coverage**:
- Unit: service layer (all 5 checks, aggregation, sanitization, panic recovery, concurrent execution)
- Unit: config parsing (all env vars, defaults, validation)
- Unit: WorkerHealth implementations (IsAlive, LastProcessedAt, QueueDepth for each worker)
- Integration: handler endpoint (401, 403, 200 ok, 200 degraded, 503 unhealthy, not_configured email)
- Regression: `/healthz` and `/readyz` byte-for-byte unchanged

**Acceptance**:
- `go test ./internal/... -run DetailedHealth` passes
- `go test -tags=integration ./tests/integration/... -run DetailedHealth -timeout 5m` passes
- `go build ./...` passes
- `go vet ./...` passes
- `docs/FEATURE_STATUS.md` updated
- `AGENTS.md` updated

**Commit**: `feat(028): add unit + integration tests, update docs (Phase 5)`

---

## Key Design Decisions

1. **No DB migrations** — all health state is ephemeral, computed from live probes
2. **No new domain entities** — data structures live in service layer, not persisted
3. **Concurrent checks via errgroup** — per-check timeout 2s, overall 5s, no sequential blocking
4. **Error sanitization** — classified strings only, never raw `err.Error()`, prevents secret leakage
5. **Service does NOT hold enforcer** — permission check via `middleware.RequirePermission` on route group
6. **EmailProvider.HealthCheck()** — justified interface extension (4 implementations: smtp, sendgrid, ses, mock)
7. **WorkerHealth interface** — `atomic.Bool` + `lastProcessedAt` for race-free liveness; reuses existing `Metrics()` for queue depth
8. **Storage check via `Exists()`** — soft connectivity check, no interface modification (avoids scope creep)
9. **Redis check via direct `*redis.Client`** — matches existing `HealthHandler` pattern, no cache.Driver modification
10. **HTTP 200 for degraded** — monitoring tools can distinguish "up but slow" from "down"
11. **Direct `auditService.LogAction()`** — GET endpoints bypass Audit middleware's DefaultAuditSkipper
12. **Existing `/healthz` and `/readyz` IMMUTABLE** — new code in separate files, zero modifications to `health.go`