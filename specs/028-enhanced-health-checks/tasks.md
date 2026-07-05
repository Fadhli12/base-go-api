# Tasks: Enhanced Health Checks

**Input**: Design documents from `/specs/028-enhanced-health-checks/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/api-v1.md
**Tests**: Tests are included per the spec's 80% coverage requirement and Success Criteria SC-004 (panic containment).
**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- Go API Base project: `internal/`, `cmd/api/`, `tests/`, `config/`
- Paths match the plan's project structure section

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Config, permission manifest, and interfaces that all user stories depend on.

- [ ] T001 [P] Create `internal/config/health.go` with `DetailedHealthConfig` struct (8 fields) and `DefaultDetailedHealthConfig()` returning defaults: Enabled=true, OverallTimeout=5s, ComponentTimeout=2s, DBDegradedThreshold=200ms, CacheDegradedThreshold=100ms, StorageDegradedThreshold=500ms, EmailDegradedThreshold=1s, WorkerStaleThreshold=60s
- [ ] T002 [P] Modify `internal/config/config.go` — add `DetailedHealth DetailedHealthConfig` field to `Config` struct, add `parseDetailedHealthConfig(v, cfg)` call in `Load()`, implement parser using `getEnvBoolOrDefault`/`getEnvDurationOrDefault` pattern matching `parseCircuitBreakerConfig` at line 1127
- [ ] T003 [P] Create `internal/service/worker_health.go` defining `WorkerHealth` interface with methods `Name() string`, `IsAlive() bool`, `LastProcessedAt() time.Time`, `QueueDepth() (int64, error)`, plus sentinel `ErrNotSupported = errors.New("worker does not support queue depth metrics")`
- [ ] T004 [P] Modify `internal/service/email_provider.go` — add `HealthCheck(ctx context.Context) error` method to the `EmailProvider` interface (single line addition to interface block at line 10-16), plus sentinel `ErrNotConfigured = errors.New("email provider not configured")`
- [ ] T005 [P] Modify `config/permissions.yaml` — add `- resource: health, action: view, description: View detailed component health status` entry following the existing YAML structure

**Checkpoint**: All shared infrastructure types and config in place. Build must pass (`go build ./...`).

---

## Phase 2: Foundational (EmailProvider HealthCheck Implementations)

**Purpose**: Implement `HealthCheck(ctx)` on all 3 email provider implementations so the interface change compiles. MUST complete before any user story work.

**⚠️ CRITICAL**: T004 changed the `EmailProvider` interface — all implementations MUST satisfy it or the build breaks. This phase makes the build pass again.

- [ ] T006 [P] Implement `HealthCheck(ctx context.Context) error` on `SMTPProvider` in `internal/service/email_smtp_provider.go` — open TCP connection to SMTP server with `net.Dialer.DialContext`, read 220 greeting, send QUIT, close. Return error on timeout or connection failure. Use `s.config.Host` and `s.config.Port`.
- [ ] T007 [P] Implement `HealthCheck(ctx context.Context) error` on `SendGridProvider` in `internal/service/email_sendgrid_provider.go` — use the existing SSRF-safe `*http.Client` to GET `https://api.sendgrid.com/v3/user/account` with `Authorization: Bearer <api_key>` header. Return nil on 2xx, error on non-2xx.
- [ ] T008 [P] Implement `HealthCheck(ctx context.Context) error` on `SESProvider` in `internal/service/email_ses_provider.go` — call `sesv2.NewFromConfig(s.awsCfg).GetSendQuota(ctx, &sesv2.GetSendQuotaInput{})`. Return nil on success, error on failure.

**Checkpoint**: `go build ./...` passes. All 3 email providers satisfy the extended `EmailProvider` interface.

---

## Phase 3: User Story 1 — Detailed Component Health Visibility (Priority: P1) 🎯 MVP

**Goal**: Admin can call `GET /api/v1/health/detailed` and receive the health status of every backend component in a single response.

**Independent Test**: Call the endpoint as an admin and verify the response contains a status entry for database, cache, storage, email, and workers. Verify non-admin gets 403, unauthenticated gets 401. Verify existing `/healthz` and `/readyz` are unchanged.

### Worker Liveness Implementations for User Story 1

- [ ] T009 [P] [US1] Modify `internal/service/webhook_worker.go` — add `running atomic.Bool` field (set true in `Start()`, false in `Stop()`), add `lastProcessedAt atomic.Int64` storing unix-nano (update after each processed delivery in the worker loop), implement `WorkerHealth` interface methods: `Name()` returns "webhook_worker", `IsAlive()` returns `running.Load()`, `LastProcessedAt()` returns `time.Unix(0, lastProcessedAt.Load())`, `QueueDepth()` returns `w.Metrics()["queue_depth"], nil`
- [ ] T010 [P] [US1] Modify `internal/service/email_worker.go` — same pattern as T009: `running atomic.Bool`, `lastProcessedAt atomic.Int64`, `Name()` returns "email_worker", `QueueDepth()` returns `w.GetMetrics()["queue_depth"], nil`
- [ ] T011 [P] [US1] Modify `internal/service/export_worker.go` — same pattern, `Name()` returns "export_worker", `QueueDepth()` returns `w.Metrics()["queue_depth"], nil`
- [ ] T012 [P] [US1] Modify `internal/service/import_worker.go` — same pattern, `Name()` returns "import_worker", `QueueDepth()` returns `w.Metrics()["queue_depth"], nil`
- [ ] T013 [P] [US1] Modify `internal/service/aggregation_worker.go` — same pattern, `Name()` returns "aggregation_worker", `QueueDepth()` returns `0, ErrNotSupported` (no queue, runs on ticker)
- [ ] T014 [P] [US1] Modify `internal/service/job_worker.go` — same pattern, `Name()` returns "job_worker", `QueueDepth()` calls `w.jobRepo.CountPending(ctx)` (see T015)
- [ ] T015 [P] [US1] Modify `internal/repository/job.go` — add `CountPending(ctx context.Context) (int64, error)` to the `JobRepository` interface, implement on the GORM/Redis impl by counting items in the `jobs:queue` Redis sorted set (or equivalent pending query)

### DetailedHealthService for User Story 1

- [ ] T016 [US1] Create `internal/service/detailed_health.go` with: `ComponentStatus` string type + 5 constants (ok/degraded/unhealthy/not_configured/unknown), `ComponentCheckResult` struct (Name, Status, LatencyMs, Error, Metadata), `DetailedHealthReport` struct (Status, Timestamp, Components map, Version), `DetailedHealthService` struct with fields `db *gorm.DB`, `redis *redis.Client`, `storage storage.Driver`, `emailProvider EmailProvider`, `workers []WorkerHealth`, `cfg DetailedHealthConfig`, `log logger.Logger` — NO enforcer field
- [ ] T017 [US1] Implement `NewDetailedHealthService(db, redis, storage, emailProvider, workers, cfg, log)` constructor in `internal/service/detailed_health.go`
- [ ] T018 [US1] Implement `Check(ctx context.Context) (*DetailedHealthReport, error)` in `internal/service/detailed_health.go` — create overall context with `cfg.OverallTimeout`, use `errgroup.WithContext` + `SetLimit(len(checks))`, launch each check in a goroutine with its own `context.WithTimeout(ctx, cfg.ComponentTimeout)`, collect results in a mutex-protected map, call `aggregate(results)` to compute overall status, return report
- [ ] T019 [US1] Implement `checkDB(ctx) ComponentCheckResult` in `internal/service/detailed_health.go` — call `s.db.DB()` then `sqlDB.PingContext(ctx)`, measure latency, return ok/degraded (latency > DBDegradedThreshold) /unhealthy with sanitized error
- [ ] T020 [US1] Implement `checkCache(ctx) ComponentCheckResult` in `internal/service/detailed_health.go` — call `s.redis.Ping(ctx).Err()`, measure latency, return ok/degraded (latency > CacheDegradedThreshold)/unhealthy with sanitized error
- [ ] T021 [US1] Implement `checkStorage(ctx) ComponentCheckResult` in `internal/service/detailed_health.go` — call `s.storage.Exists(ctx, ".health-check-probe")`, measure latency, return ok/degraded (latency > StorageDegradedThreshold)/unhealthy with sanitized error. If storage is nil, return not_configured.
- [ ] T022 [US1] Implement `checkEmail(ctx) ComponentCheckResult` in `internal/service/detailed_health.go` — if `s.emailProvider` is nil, return not_configured. Call `s.emailProvider.HealthCheck(ctx)`, measure latency, return ok/degraded (latency > EmailDegradedThreshold)/unhealthy. Handle `ErrNotConfigured` → not_configured status.
- [ ] T023 [US1] Implement `checkWorkers(ctx) ComponentCheckResult` in `internal/service/detailed_health.go` — iterate `s.workers`, for each check `IsAlive()` (unhealthy if false), check `time.Since(LastProcessedAt()) > cfg.WorkerStaleThreshold` (degraded if true), call `QueueDepth()` (capture in metadata, ignore ErrNotSupported), build metadata map with per-worker details, aggregate worker status (unhealthy if any, degraded if any, ok if all ok)
- [ ] T024 [US1] Implement `sanitizeErrorMessage(err error) string` in `internal/service/detailed_health.go` — classify via `errors.Is` (DeadlineExceeded→"timeout", Canceled→"cancelled") and substring matching on lowercased error ("connection refused"→"connection refused", "no such host"→"unreachable", "auth"→"authentication failed", "permission denied"→"permission denied", "tls"/"certificate"→"tls error", default→"unreachable"). NEVER return raw `err.Error()`. Include unit test asserting `postgres://admin:hunter2@10.0.0.1:5432/db` input does not leak `admin`, `hunter2`, `10.0.0.1`, `5432`, or `postgres://`.
- [ ] T025 [US1] Implement `aggregate(results map[string]ComponentCheckResult) ComponentStatus` in `internal/service/detailed_health.go` — if ANY unhealthy → unhealthy; else if ANY degraded → degraded; else if ALL ok or not_configured → ok; else → degraded
- [ ] T026 [US1] Implement `runCheckSafe(ctx, checkFn) ComponentCheckResult` panic-recovery wrapper in `internal/service/detailed_health.go` — `defer recover()`, on panic return `{Status: unhealthy, Error: "internal check error"}` (sanitized), let the check function run normally otherwise

### Handler + Wiring for User Story 1

- [ ] T027 [US1] Create `internal/http/handler/detailed_health.go` with `DetailedHealthHandler` struct (fields: `service *service.DetailedHealthService`, `auditService *service.AuditService`, `enforcer *permission.Enforcer`), `NewDetailedHealthHandler(service, auditService, enforcer)` constructor, and `RegisterRoutes(api *echo.Group, jwtSecret string)` method registering `GET /health/detailed` with JWT middleware + `middleware.RequirePermission(enforcer, "health", "view")`
- [ ] T028 [US1] Implement `Detailed(c echo.Context) error` handler in `internal/http/handler/detailed_health.go` — call `h.service.Check(c.Request().Context())`, audit log via direct `h.auditService.LogAction()` call (actorID from `middleware.GetUserID`, action="view", resourceType="health", resourceID="system", after=map with overall status, ipAddress, userAgent), return `response.SuccessWithContext(c, report)` for ok/degraded (HTTP 200), `response.ErrorWithContext(c, "UNHEALTHY", "One or more components are unhealthy")` for unhealthy (HTTP 503) with report in details
- [ ] T029 [US1] Modify `internal/http/server.go` — add `detailedHealthService *service.DetailedHealthService` field to `Server`, add `SetDetailedHealthService(svc)` setter, add `detailedHealthHandler *handler.DetailedHealthHandler` field, add `SetDetailedHealthHandler(h)` setter, in `RegisterRoutes()` call `h.detailedHealthHandler.RegisterRoutes(v1, s.config.JWT.Secret)` if non-nil
- [ ] T030 [US1] Modify `cmd/api/main.go` — after workers are created, build `[]service.WorkerHealth` slice containing all 6 workers (webhookWorker, emailWorker, exportWorker, importWorker, aggregationWorker, jobWorker), create `detailedHealthService := service.NewDetailedHealthService(db, redisClient, storageDriver, emailProvider, workers, cfg.DetailedHealth, log)`, create `detailedHealthHandler := handler.NewDetailedHealthHandler(detailedHealthService, auditService, enforcer)`, call `server.SetDetailedHealthHandler(detailedHealthHandler)`

### Tests for User Story 1

- [ ] T031 [P] [US1] Create `internal/service/detailed_health_test.go` — unit tests for `checkDB` (mock DB), `checkCache` (mock Redis), `checkStorage` (mock storage), `checkEmail` (mock provider returning nil/ErrNotConfigured/error), `checkWorkers` (mock WorkerHealth with alive/dead/stale), `sanitizeErrorMessage` (table-driven with secret-leak assertion), `aggregate` (all combinations), `runCheckSafe` (panic recovery), `Check` (concurrent execution, per-check timeout, overall timeout)
- [ ] T032 [P] [US1] Create `tests/unit/detailed_health_config_test.go` — unit tests for `DefaultDetailedHealthConfig()` (all 8 defaults correct), `parseDetailedHealthConfig` (env var override for each field, invalid values, defaults when unset)
- [ ] T033 [P] [US1] Create `tests/unit/worker_health_test.go` — for each of the 6 workers: `IsAlive()` true after `Start()`, false after `Stop()`, `LastProcessedAt()` updates after processing, `QueueDepth()` returns expected value or ErrNotSupported
- [ ] T034 [P] [US1] Create `tests/integration/detailed_health_handler_test.go` — test the endpoint via testcontainers: 401 without JWT, 403 without `health:view` permission, 200 with all components healthy, 200 with degraded component, 503 with unhealthy component, 200 with `not_configured` email when `EMAIL_PROVIDER=none`, regression test asserting `/healthz` returns exact `{"status":"ok"}` and `/readyz` returns existing shape

**Checkpoint**: User Story 1 fully functional and testable independently. `go build ./...` and `go vet ./...` pass. All tests pass.

---

## Phase 4: User Story 2 — Stable Kubernetes Probes (Priority: P2)

**Goal**: Verify that existing `/healthz` and `/readyz` are byte-for-byte unchanged.

**Independent Test**: Hit `/healthz` and `/readyz` and confirm response body shape, status codes, and component checks match pre-feature behavior.

**Note**: This user story is a regression-safety constraint, not new code. It is verified by the regression tests in T034. No new implementation tasks — only verification.

- [ ] T035 [US2] Run regression verification — execute `tests/integration/detailed_health_handler_test.go` regression assertions (T034 subset), confirm `/healthz` returns exact `{"status":"ok"}` and `/readyz` returns `{"status":"ready","checks":{"database":"ok","redis":"ok"}}` byte-for-byte, document results

**Checkpoint**: Existing Kubernetes probes confirmed unchanged.

---

## Phase 5: User Story 3 — Configurable Degradation Thresholds (Priority: P3)

**Goal**: Operators can tune per-component degraded/unhealthy latency thresholds via environment variables, with sensible defaults.

**Independent Test**: Change a config value, restart, verify the detailed health response reflects the new threshold.

**Note**: The configuration structure (`DetailedHealthConfig` with all 8 fields) was already created in T001 and parsed in T002. The service already uses these thresholds in T019-T023. This user story is satisfied by the implementation already done — it only needs verification tests.

- [ ] T036 [P] [US3] Add threshold-override test cases to `tests/integration/detailed_health_handler_test.go` — set `DETAILED_HEALTH_DB_DEGRADED_THRESHOLD=500ms`, verify a 350ms DB latency reports `ok`; verify a 600ms DB latency reports `degraded`. Set `DETAILED_HEALTH_CACHE_DEGRADED_THRESHOLD=50ms`, verify a 75ms cache latency reports `degraded`.
- [ ] T037 [P] [US3] Add default-threshold test cases to `tests/unit/detailed_health_service_test.go` — verify that when no thresholds are configured, the defaults from `DefaultDetailedHealthConfig()` are used (200ms DB, 100ms cache, 500ms storage, 1s email, 60s worker stale)

**Checkpoint**: Configurability verified. Operators can tune thresholds via env vars.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Documentation updates and final verification.

- [ ] T038 [P] Modify `docs/FEATURE_STATUS.md` — change Enhanced Health Checks (§6.3) status from `❌ NOT IMPLEMENTED` to `✅ FULLY IMPLEMENTED`, add components table listing all new/modified files, add endpoints section, add permissions section, add key design decisions
- [ ] T039 [P] Modify `AGENTS.md` — add Enhanced Health Checks to the WHERE TO LOOK table (Health handler location, config location, worker health interface location), add `DetailedHealthService` and `DetailedHealthHandler` to the CODE MAP
- [ ] T040 Run `go build ./...` and `go vet ./...` — both must pass with zero errors/warnings
- [ ] T041 Run `go test -v ./internal/... -run DetailedHealth` — all unit tests pass
- [ ] T042 Run `go test -v -tags=integration ./tests/integration/... -run DetailedHealth -timeout 5m` — all integration tests pass (requires Docker)
- [ ] T043 Run quickstart.md validation — manually execute the steps in `specs/028-enhanced-health-checks/quickstart.md` to verify the feature works end-to-end

**Checkpoint**: Feature complete, documented, verified. Ready for merge to master.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: No dependencies — can start immediately. All T001-T005 can run in parallel.
- **Phase 2 (Foundational)**: Depends on T004 (EmailProvider interface change). T006-T008 can run in parallel. BLOCKS all user story work because the build is broken until all 3 providers implement HealthCheck.
- **Phase 3 (US1)**: Depends on Phase 1 + Phase 2. T009-T015 (worker health) can run in parallel. T016-T026 (service) are sequential. T027-T030 (handler + wiring) depend on service. T031-T034 (tests) can run in parallel with each other but after implementation.
- **Phase 4 (US2)**: Depends on T034 (regression assertions). No new code — verification only.
- **Phase 5 (US3)**: Depends on Phase 3. T036-T037 can run in parallel. No new code — verification tests only.
- **Phase 6 (Polish)**: Depends on all prior phases. T038-T039 can run in parallel. T040-T043 are sequential verification steps.

### User Story Dependencies

- **US1 (P1)**: Depends on Phase 1 + Phase 2. No dependencies on other stories. This is the MVP.
- **US2 (P2)**: Depends on US1's regression tests (T034). No new implementation — verification only.
- **US3 (P3)**: Depends on US1's service implementation. No new implementation — verification tests only.

### Within User Story 1

- Worker health (T009-T015) → parallel, no dependencies among them
- Service (T016-T026) → sequential, each builds on the previous
- Handler + wiring (T027-T030) → sequential, depend on service
- Tests (T031-T034) → parallel with each other, depend on implementation

### Parallel Opportunities

- Phase 1: T001, T002, T003, T004, T005 all parallel (different files)
- Phase 2: T006, T007, T008 all parallel (different files)
- Phase 3 workers: T009-T015 all parallel (different worker files)
- Phase 3 tests: T031, T032, T033, T034 all parallel (different test files)
- Phase 5: T036, T037 parallel (different test files)
- Phase 6: T038, T039 parallel (different doc files)

---

## Parallel Example: Phase 1 Setup

```bash
# Launch all Phase 1 tasks together (different files, no dependencies):
Task: "Create internal/config/health.go with DetailedHealthConfig"
Task: "Modify internal/config/config.go to wire DetailedHealthConfig"
Task: "Create internal/service/worker_health.go with WorkerHealth interface"
Task: "Modify internal/service/email_provider.go to add HealthCheck to interface"
Task: "Modify config/permissions.yaml to add health:view entry"
```

## Parallel Example: Phase 2 EmailProvider Implementations

```bash
# Launch all 3 provider HealthCheck implementations together:
Task: "Implement HealthCheck on SMTPProvider in email_smtp_provider.go"
Task: "Implement HealthCheck on SendGridProvider in email_sendgrid_provider.go"
Task: "Implement HealthCheck on SESProvider in email_ses_provider.go"
```

## Parallel Example: Phase 3 Worker Liveness

```bash
# Launch all 7 worker health tasks together (different files):
Task: "Modify webhook_worker.go for WorkerHealth"
Task: "Modify email_worker.go for WorkerHealth"
Task: "Modify export_worker.go for WorkerHealth"
Task: "Modify import_worker.go for WorkerHealth"
Task: "Modify aggregation_worker.go for WorkerHealth"
Task: "Modify job_worker.go for WorkerHealth"
Task: "Modify job.go repository for CountPending"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (T001-T005)
2. Complete Phase 2: Foundational (T006-T008) — unblocks the build
3. Complete Phase 3: User Story 1 (T009-T034) — the core feature
4. **STOP and VALIDATE**: Run all US1 tests, verify endpoint works, verify `/healthz` and `/readyz` unchanged
5. Deploy/demo if ready

### Incremental Delivery

1. Setup + Foundational → Foundation ready, build passes
2. Add US1 → Test independently → Deploy/Demo (MVP!) — operators get detailed health
3. Add US2 → Verify regression → Deploy (K8s safety confirmed)
4. Add US3 → Verify configurability → Deploy (thresholds tunable)
5. Polish → Update docs, final verification → Ready for merge

---

## Notes

- [P] tasks = different files, no dependencies on incomplete tasks
- [Story] label maps task to specific user story for traceability
- US2 and US3 are primarily verification stories — the implementation in US1 already satisfies their requirements
- Commit after each task or logical group (e.g., all Phase 1 tasks in one commit, all Phase 2 in another)
- Stop at any checkpoint to validate independently
- The `internal/http/handler/health.go` file is IMMUTABLE — do NOT modify it (per Metis CRIT-03)