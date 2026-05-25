# Tasks: Circuit Breaker

**Input**: Design documents from `/specs/026-circuit-breaker/`
**Prerequisites**: plan.md (required), spec.md (required), research.md, data-model.md, contracts/, quickstart.md

**Tests**: Required per constitution (80% unit + integration coverage). Test tasks included.

**Organization**: Tasks grouped by user story for independent implementation and testing.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3, US4)

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project configuration and permissions

- [ ] T001 Add `CircuitBreakerConfig` struct to `internal/config/circuit_breaker.go` with env var defaults (MaxFailures=5, Timeout=30s, HalfOpenMax=3, SuccessThreshold=3, StateTTLSec=30, Names=["sendgrid","ses","s3","webhook"])
- [ ] T002 [P] Add `circuit_breaker:view` and `circuit_breaker:manage` permissions to `config/permissions.yaml`
- [ ] T003 Add `Touch(ctx context.Context, key string, ttlSeconds int) error` method to `cache.Driver` interface in `internal/cache/cache.go` and implement in `redis.go` (PEXPIRE), `memory.go` (update expiresAt), `noop.go` (return nil)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core domain types and error definitions that ALL user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T004 [P] Create `internal/domain/circuit_breaker.go` — define `State` type (closed/open/half_open), `CircuitBreakerMetrics` struct, `CircuitBreakerStateChangedPayload` struct with event constant, `CircuitBreakerResponse`/`ListResponse`/`ResetResponse` DTOs
- [ ] T005 [P] Add `ErrCircuitOpen` sentinel error and `CircuitOpenError` wrapper type to `pkg/errors/errors.go` — Err is `*AppError` with code "CIRCUIT_OPEN", message "Circuit breaker is open", HTTP 503; CircuitOpenError has `Err error`, `BreakerName string`, `State State` fields with `Error()` and `Unwrap()` methods so `errors.Is(err, ErrCircuitOpen)` works
- [ ] T006 Implement `CircuitBreaker` struct in `internal/service/circuit_breaker.go` — in-memory state machine with `sync.Mutex`, Redis persistence via `cache.Driver`, state transitions (Closed→Open, Open→HalfOpen, HalfOpen→Closed, HalfOpen→Open), `Execute(ctx, name, fn func() error) error` method, `NewHTTPClient(name string, ssrfCfg *ssrf.SSRFConfig) *http.Client` method, `GetBreaker`, `ListBreakers`, `ResetBreaker` methods
- [ ] T007 Implement `CircuitBreakerHTTPClient` in `internal/service/circuit_breaker_http_client.go` — struct wrapping `*http.Client` with `Do(req)` that checks circuit state before delegating, uses `CircuitBreaker.Execute()` internally

**Checkpoint**: Foundation ready — state machine, error types, DTOs, cache extension complete. User story implementation can begin.

---

## Phase 3: User Story 1 + 4 — Automatic Failure Protection & HTTP Client Integration (Priority: P1) 🎯 MVP

**Goal**: Circuit breaker state machine (Closed/Open/HalfOpen) that protects outbound HTTP calls via wrapped client and Execute() function. This is the core value — prevent cascading failures.

**Independent Test**: Configure a circuit breaker, simulate repeated failures, verify circuit opens and returns ErrCircuitOpen within 1ms. Verify half-open allows limited test requests. Verify closed circuit allows normal traffic.

### Tests for User Story 1 + 4

- [ ] T008 [P] [US1] Write unit tests for CircuitBreaker state machine transitions in `tests/unit/service/circuit_breaker_test.go` — test Closed→Open (5 failures), Open→HalfOpen (timeout), HalfOpen→Closed (3 successes), HalfOpen→Open (1 failure), HalfOpen→reject (exceed HalfOpenMax), fail-open on Redis error
- [ ] T009 [P] [US1] Write unit tests for CircuitBreakerHTTPClient.Do() in `tests/unit/service/circuit_breaker_http_client_test.go` — test that Open circuit returns CircuitOpenError without making HTTP call, Closed circuit delegates to inner client, HalfOpen circuit limits concurrent requests
- [ ] T010 [P] [US1] Write unit tests for CircuitBreakerService.Execute() in `tests/unit/service/circuit_breaker_test.go` — test that Execute returns CircuitOpenError when circuit is Open, delegates fn when Closed, tracks success/failure metrics
- [ ] T011 [P] [US1] Write unit tests for ErrCircuitOpen / CircuitOpenError in `tests/unit/errors/circuit_breaker_test.go` — test errors.Is(err, ErrCircuitOpen) returns true, errors.As extracts BreakerName and State
- [ ] T012 [US1] Write integration tests for circuit breaker state persistence in Redis in `tests/integration/circuit_breaker_test.go` — test state survives across instances (using testcontainers), TTL expiry resets to Closed, half-open counter atomicity via IncrBy/DecrBy

### Implementation for User Story 1 + 4

- [ ] T013 [US1] Implement CircuitBreaker state transitions and Execute() method in `internal/service/circuit_breaker.go` — Closed state tracks consecutive failures (opens at MaxFailures), Open state rejects with ErrCircuitOpen, HalfOpen state allows up to HalfOpenMax requests via atomic IncrBy on `cb:{name}:half_open` key, success/failure metrics tracking, Redis state persistence with 30s TTL + Touch() refresh
- [ ] T014 [US1] Implement Redis state persistence in `internal/service/circuit_breaker.go` — persist state+metrics as JSON to `cb:{name}:state`, atomic half-open counter on `cb:{name}:half_open` via IncrBy/DecrBy, load state from Redis on startup (default to Closed if missing/expired), TTL refresh on every Get/Set/Execute
- [ ] T015 [US4] Implement CircuitBreakerHTTPClient in `internal/service/circuit_breaker_http_client.go` — wrap SSRF-safe *http.Client, Do() checks circuit state (Open→CircuitOpenError, HalfOpen→increment counter then delegate, Closed→delegate), record success/failure via Execute()
- [ ] T016 [US1] Add EventBus integration to CircuitBreakerService — SetEventBus() setter, emit `circuit_breaker.state_changed` event on state transitions (includes name, previous_state, new_state, timestamp)
- [ ] T017 [US4] Wire CircuitBreakerService in `cmd/api/main.go` — create service with config, cache, enforcer, audit, logger; create HTTP clients for "sendgrid" and "webhook" breakers; inject via SetHTTPClient() into SendGrid provider and webhook worker; wire Execute() calls for SES and S3

**Checkpoint**: At this point, the circuit breaker fully protects outbound calls. Services wrapped with CircuitBreakerHTTPClient will fast-fail when circuits are open.

---

## Phase 4: User Story 2 — Circuit Breaker Monitoring (Priority: P2)

**Goal**: API endpoints to view circuit breaker states and metrics. Operators can diagnose external service issues.

**Independent Test**: Configure breakers, trigger state changes, call GET endpoints to verify correct state reporting.

### Tests for User Story 2

- [ ] T018 [P] [US2] Write unit tests for CircuitBreakerHandler in `tests/unit/http/handler/circuit_breaker_test.go` — test List returns all breakers with correct state, GetByID returns specific breaker, GetByID returns 404 for unknown name, permission checks (view required)

### Implementation for User Story 2

- [ ] T019 [US2] Create `internal/http/handler/circuit_breaker.go` — handler with List, GetByID methods, RequirePermission middleware for view/manage groups, enforcer reference for permission checks
- [ ] T020 [US2] Create `internal/http/request/circuit_breaker.go` — minimal request DTOs (no create/update since names are pre-registered; just path parameter validation for :name)
- [ ] T021 [US2] Wire handler routes in `internal/http/server.go` — view group with JWT + RequirePermission(circuit_breaker, view) for GET endpoints, manage group with JWT + RequirePermission(circuit_breaker, manage) for POST reset endpoint
- [ ] T022 [US2] Wire handler in `cmd/api/main.go` — create handler, register routes, add to server

**Checkpoint**: Operators can now view circuit breaker state and metrics via API. GET /circuit-breakers and GET /circuit-breakers/:name are functional.

---

## Phase 5: User Story 3 — Manual Circuit Reset (Priority: P3)

**Goal**: Manual reset endpoint for admins to force a circuit breaker back to Closed state during incident response. Includes audit logging.

**Independent Test**: Open a circuit, call POST /reset, verify circuit returns to Closed state, verify audit log entry created.

### Tests for User Story 3

- [ ] T023 [P] [US3] Write unit tests for ResetBreaker in `tests/unit/service/circuit_breaker_test.go` — test reset from Open→Closed, reset from HalfOpen→Closed, reset from Closed (stays Closed, counters reset), reset emits state_changed event, reset creates audit log entry
- [ ] T024 [P] [US3] Write handler tests for POST /reset in `tests/unit/http/handler/circuit_breaker_test.go` — test reset returns previous_state and new_state, 404 for unknown name, permission check (manage required)

### Implementation for User Story 3

- [ ] T025 [US3] Implement ResetBreaker in `internal/service/circuit_breaker.go` — reset state to Closed, clear all counters, reset half_open counter to 0, persist to Redis, emit state_changed event with previous/new state, create audit log entry with actor/breaker/previous_state
- [ ] T026 [US3] Add Reset handler method in `internal/http/handler/circuit_breaker.go` — POST /circuit-breakers/:name/reset, extract :name param, call ResetBreaker with actorID from JWT, return CircuitBreakerResetResponse with previous_state/new_state/message

**Checkpoint**: Admins can now manually reset circuit breakers. Full feature set complete.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Documentation, AGENTS.md update, final validation

- [ ] T027 [P] Update `AGENTS.md` with circuit breaker feature section (WHERE TO LOOK table, CODE MAP, COMMANDS, CONVENTIONS, KEY ENTITIES)
- [ ] T028 [P] Update `cmd/api/main.go` graceful shutdown sequence — add circuit breaker service shutdown (stop EventBus subscription, cleanup) after analyticsReaper and before workers
- [ ] T029 Run `permission:sync` command and verify circuit_breaker:view and circuit_breaker:manage permissions are in the database
- [ ] T030 Validate quickstart.md — run through all steps, verify configuration, API calls, integration patterns work as documented
- [ ] T031 Add `cache.Driver.Touch()` unit tests in `tests/unit/cache/` — test TTL refresh for Redis, Memory, Noop implementations

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 completion — BLOCKS all user stories
- **US1+US4 (Phase 3)**: Depends on Phase 2 — core state machine and integration
- **US2 (Phase 4)**: Depends on Phase 2 (handler needs service), CAN run in parallel with Phase 3
- **US3 (Phase 5)**: Depends on Phase 2 + Phase 3 (reset needs handler service)
- **Polish (Phase 6)**: Depends on all user stories being complete

### User Story Dependencies

- **US1 (P1)**: Core state machine — blocks US4 (HTTP client needs Execute())
- **US4 (P1)**: Integration — depends on US1 (needs CircuitBreakerService.Execute())
- **US2 (P2)**: Monitoring — depends on US1 (handler needs service methods), CAN start after Phase 2
- **US3 (P3)**: Reset — depends on US1 (reset method) + US2 (handler setup)

### Parallel Opportunities

- T001, T002, T003 can run in parallel (Phase 1: config, permissions, cache extension — different files)
- T004, T005 can run in parallel (domain types + error types — different files)
- T008, T009, T010, T011 can run in parallel (unit tests — different test files)
- US2 handler (T019-T022) can start after Phase 2, in parallel with US1 implementation

---

## Parallel Example: Phase 1 + Phase 2

```bash
# Phase 1 — all tasks can run in parallel (different files):
Task T001: "Add CircuitBreakerConfig to internal/config/circuit_breaker.go"
Task T002: "Add permissions to config/permissions.yaml"
Task T003: "Add Touch() to cache.Driver interface and implementations"

# Phase 2 — T004 and T005 can run in parallel, T006+T007 after both complete:
Task T004: "Create domain types in internal/domain/circuit_breaker.go"
Task T005: "Add ErrCircuitOpen and CircuitOpenError to pkg/errors/errors.go"
# Then:
Task T006: "Implement CircuitBreakerService state machine"
Task T007: "Implement CircuitBreakerHTTPClient decorator"
```

---

## Implementation Strategy

### MVP First (User Story 1 + 4 Only)

1. Complete Phase 1: Setup (config, permissions, cache extension)
2. Complete Phase 2: Foundational (domain types, errors, state machine)
3. Complete Phase 3: US1+US4 (state machine + HTTP client integration + wiring)
4. **STOP and VALIDATE**: Run unit + integration tests, verify circuit opens/closes/half-opens correctly
5. Deploy/demo — circuit breakers now protect outbound calls

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. US1+US4 → Circuit breaker protects HTTP calls → Deploy (MVP!)
3. US2 → API endpoints for monitoring → Deploy
4. US3 → Manual reset endpoint → Deploy
5. Polish → Full feature complete with docs

### Parallel Team Strategy

With multiple developers:
1. Team completes Setup + Foundational together
2. Once Foundational done:
   - Developer A: US1 state machine (T013, T014, T016)
   - Developer B: US4 HTTP client (T015) + US2 handler (T019-T022)
3. Developer C: Unit tests (T008-T011) in parallel with implementation
4. US3 (T023-T026) after US1+US2 complete

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story is independently completable and testable
- No SQL migration needed — circuit breaker state is Redis-backed
- cache.Driver.Touch() is a breaking interface change — all three implementations must be updated
- Half-open request counting uses separate atomic Redis key (IncrBy/DecrBy), NOT the JSON state value
- CircuitOpenError wraps ErrCircuitOpen via Unwrap() — errors.Is() and errors.As() both work
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently