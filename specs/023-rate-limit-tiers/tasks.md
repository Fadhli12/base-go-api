# Tasks: Rate Limiting Tiers (Per-Plan)

**Input**: Design documents from `/specs/023-rate-limit-tiers/`
**Prerequisites**: plan.md (required), spec.md (required for user stories)

**Tests**: Integration tests included as tasks (spec requires 80% coverage and testcontainers-based integration tests).

**Organization**: Tasks grouped by user story to enable independent implementation and testing.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3, US4)
- Exact file paths included in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Domain entities, migrations, config, and cache interface extension — the foundation all user stories depend on.

- [ ] T001 Create `internal/domain/rate_limit_plan.go` — RateLimitPlan entity with UUID PK, soft delete, DTOs (CreateRateLimitPlanRequest, UpdateRateLimitPlanRequest, RateLimitPlanResponse, RateLimitPlanListResponse, UsageResponse), business methods (IsSystemProtected, ToResponse), event constants (EventRateLimitPlanCreated/Updated/Deleted/Assigned)
- [ ] T002 Create `internal/config/rate_limit_plan.go` — RateLimitPlanConfig struct with env var bindings (RATE_LIMIT_PLAN_CACHE_TTL=300, RATE_LIMIT_DEFAULT_PLAN_ID, RATE_LIMIT_GLOBAL_AUTHENTICATED_LIMIT=10000, RATE_LIMIT_GLOBAL_UNAUTHENTICATED_LIMIT=100)
- [ ] T003 [P] Create `migrations/000029_create_rate_limit_plans.up.sql` — rate_limit_plans table (UUID PK, name unique where deleted_at IS NULL, requests_per_window CHECK, window_seconds CHECK, is_system, is_unlimited, timestamps, soft delete, trigger for updated_at) + seed 3 system plans (free, pro, enterprise)
- [ ] T004 [P] Create `migrations/000029_create_rate_limit_plans.down.sql` — DROP TRIGGER trg_rate_limit_plans_updated_at, DROP FUNCTION update_rate_limit_plans_updated_at, DROP TABLE rate_limit_plans
- [ ] T005 [P] Create `migrations/000030_add_rate_limit_plan_to_organizations.up.sql` — ALTER TABLE organizations ADD COLUMN rate_limit_plan_id UUID NOT NULL DEFAULT 'a0000000-0000-0000-0000-000000000001' REFERENCES rate_limit_plans(id) ON DELETE SET NULL + CREATE INDEX idx_organizations_rate_limit_plan_id
- [ ] T006 [P] Create `migrations/000030_add_rate_limit_plan_to_organizations.down.sql` — DROP INDEX idx_organizations_rate_limit_plan_id, ALTER TABLE organizations DROP COLUMN rate_limit_plan_id
- [ ] T007 Add permissions `rate_limit_plan:view` and `rate_limit_plan:manage` to `config/permissions.yaml`
- [ ] T008 Add `RateLimitPlanID` field to `internal/domain/organization.go` (UUID, gorm tag with FK reference, default to free plan UUID)
- [ ] T009 Extend `internal/cache/cache.go` — Add `IncrBy(ctx context.Context, key string, value int64, ttlSeconds int) (int64, error)` method to Driver interface
- [ ] T010 [P] Extend `internal/cache/redis.go` — Implement IncrBy using Lua script (INCRBY + conditional EXPIRE for atomicity)
- [ ] T011 [P] Extend `internal/cache/memory.go` — Implement IncrBy using sync.Mutex + map with TTL tracking
- [ ] T012 [P] Extend `internal/cache/noop.go` — Implement IncrBy returning (1, nil)
- [ ] T013 Verify `go build ./...` compiles cleanly with all new domain entities and cache interface changes

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Repository and service layer — MUST be complete before ANY user story implementation.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T014 Create `internal/repository/rate_limit_plan.go` — RateLimitPlanRepository interface (6 methods: Create, FindByID, FindByName, List with pagination, Update, SoftDelete) + GORM implementation with context propagation, soft-delete scopes
- [ ] T015 Create `internal/service/rate_limit_plan.go` — RateLimitPlanService with:
  - CRUD: Create, GetByID, GetByName, List, Update, SoftDelete (system plan protection in SoftDelete)
  - GetPlanByID (cache-backed: check ratelimit:plan_config:{planID} → fallback to DB → cache result with 300s TTL)
  - GetPlanByOrgID (org→planID lookup: check ratelimit:orgplan:{orgID} → fallback to Organization.RateLimitPlanID → cache planID with 300s TTL)
  - GetUsageByOrgID (read Redis counter ratelimit:plan:{orgID}, return limit + remaining + reset time)
  - Cache invalidation: invalidatePlanCache(planID) on Update/SoftDelete, invalidateOrgPlanCache(orgID) on plan assignment change
  - AuditService integration for all mutations (before/after JSONB)
  - EventBus: SetEventBus() setter + Publish on Create/Update/Delete/Assign
  - Fail-open on Redis errors (slog warning, proceed without cache)
- [ ] T016 Create `internal/http/request/rate_limit_plan.go` — CreateRateLimitPlanRequest (name regex `^[a-z0-9_-]+$`, 1-100 chars; requests_per_window > 0 unless unlimited; window_seconds > 0 unless unlimited; is_unlimited bool) + UpdateRateLimitPlanRequest (partial updates) + ListRateLimitPlansRequest (pagination with Page, PageSize defaults)
- [ ] T017 Create `internal/http/middleware/plan_aware_rate_limit.go` — PlanAwareRateLimiter with:
  - Constructor: NewPlanAwareRateLimiter(cacheDriver, rateLimitPlanService, logger *slog.Logger)
  - Middleware() returning echo.MiddlewareFunc
  - Plan resolution: extract orgID from context → GetPlanByOrgID → GetPlanByID → apply limits
  - Unlimited plan: set X-RateLimit-Limit: unlimited, skip Redis IncrBy, proceed
  - Rate limit enforcement: IncrBy on ratelimit:plan:{orgID} with TTL=window_seconds
  - On 429: set X-RateLimit-Limit, X-RateLimit-Remaining=0, X-RateLimit-Reset, Retry-After headers
  - On success: set X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset headers
  - Fail-open: on Redis/cache error, log warning and allow request through
- [ ] T018 Reconfigure global rate limiter in `internal/http/middleware/rate_limit.go` — Either scope to public/unauthenticated routes only OR raise limit to ≥10,000 req/min to avoid throttling authenticated high-tier users before PlanAwareRateLimiter runs
- [ ] T019 Register PlanAwareRateLimiter in middleware chain in `internal/http/server.go` — AFTER JWT and ExtractOrganizationID, BEFORE Permission middleware, on protected route group only

**Checkpoint**: Foundation ready — repository, service, middleware all compile and connect.

---

## Phase 3: User Story 1 - Admin Manages Rate Limit Plans (Priority: P1) 🎯 MVP

**Goal**: Admins can create, list, view, update, and soft-delete rate limit plans via CRUD endpoints.

**Independent Test**: Admin creates a "starter" plan with 200 req/hr, views it in list, updates to 300 req/hr, and soft-deletes it. Deleting a system plan returns 403.

### Implementation for User Story 1

- [ ] T020 [US1] Create `internal/http/handler/rate_limit_plan.go` — RateLimitPlanHandler with 5 CRUD endpoints:
  - Create (POST /api/v1/rate-limit-plans) — RequirePermission(rate_limit_plan, manage), validate request, call service.Create, audit log, return 201
  - List (GET /api/v1/rate-limit-plans) — RequirePermission(rate_limit_plan, view), pagination params from query, call service.List
  - GetByID (GET /api/v1/rate-limit-plans/:id) — RequirePermission(rate_limit_plan, view), call service.GetByID
  - Update (PUT /api/v1/rate-limit-plans/:id) — RequirePermission(rate_limit_plan, manage), validate request, call service.Update, audit log, invalidate plan cache
  - SoftDelete (DELETE /api/v1/rate-limit-plans/:id) — RequirePermission(rate_limit_plane, manage), call service.SoftDelete, audit log, invalidate plan cache
- [ ] T021 [US1] Register RateLimitPlanRoutes in `internal/http/server.go` — Mount route group with JWT + RequirePermission middleware, separate manage vs view groups
- [ ] T022 [US1] Wire DI in `cmd/api/main.go` — Create RateLimitPlanRepository, RateLimitPlanService (with cacheDriver, enforcer, auditService, config), RateLimitPlanHandler. Register routes. Start EventBus subscription.
- [ ] T023 [US1] Add migration execution for 000029 and 000030 in `cmd/api/main.go` runMigrations function

**Checkpoint**: Admin can CRUD rate limit plans via API. System plans cannot be deleted. All mutations are audit-logged.

---

## Phase 4: User Story 2 - Organization Gets Tiered Rate Limits (Priority: P1)

**Goal**: When an organization is assigned a rate limit plan, all API requests from its members are rate-limited according to that plan. Default plan (free: 100 req/min) applies when no plan is explicitly set.

**Independent Test**: Create two orgs. Assign one to "pro" plan (1000 req/hr), leave other on default. Make 150 requests/min for each. Pro org succeeds; default org gets 429 after 100.

### Implementation for User Story 2

- [ ] T024 [US2] Verify PlanAwareRateLimiter middleware works end-to-end — send authenticated request with X-Organization-ID header, confirm rate limit headers appear (X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset)
- [ ] T025 [US2] Verify unlimited plan behavior — assign enterprise plan (is_unlimited=true), confirm X-RateLimit-Limit: unlimited, no Redis counter operations, all requests succeed
- [ ] T026 [US2] Verify default plan fallback — organization with default RateLimitPlanID (free plan UUID) gets 100 req/min limits
- [ ] T027 [US2] Verify 429 response format — exceed rate limit, confirm response includes X-RateLimit-Limit, X-RateLimit-Remaining: 0, X-RateLimit-Reset, Retry-After headers and rate_limit_exceeded error body
- [ ] T028 [US2] Verify fail-open behavior — simulate Redis unavailable, confirm requests still succeed with slog warning logged
- [ ] T029 [US2] Verify global rate limiter doesn't interfere — authenticated users with high-tier plans can exceed 100 req/min without being throttled by the global IP-based limiter

**Checkpoint**: Per-organization rate limiting works. Different orgs get different limits. Unlimited plans skip counting. Fail-open on Redis errors. Global limiter doesn't throttle high-tier users.

---

## Phase 5: User Story 3 - User Views Rate Limit Usage (Priority: P2)

**Goal**: Authenticated users can view their current rate limit usage (plan name, limit, remaining, reset time) via a dedicated endpoint.

**Independent Test**: After making 50 requests, user calls GET /api/v1/rate-limit/usage and sees plan info, limit=1000, remaining=950, and window_reset_at timestamp.

### Implementation for User Story 3

- [ ] T030 [US3] Add Usage endpoint to `internal/http/handler/rate_limit_plan.go` — GET /api/v1/rate-limit/usage:
  - Extract orgID from context (via ExtractOrganizationID middleware)
  - Call service.GetUsageByOrgID(orgID)
  - Return UsageResponse with plan details, limit, remaining, window_reset_at
  - For unlimited plans: return limit="unlimited", remaining="unlimited", window_reset_at=null
- [ ] T031 [US3] Implement GetUsageByOrgID in `internal/service/rate_limit_plan.go` — Read Redis counter ratelimit:plan:{orgID} for current count, compute remaining and reset time, return UsageResponse struct
- [ ] T032 [US3] Register usage route in `internal/http/server.go` — Mount on authenticated route group (no RequirePermission needed, auth-only)

**Checkpoint**: Users can view their rate limit usage via API. Unlimited plans show "unlimited" values.

---

## Phase 6: User Story 4 - Admin Assigns Plan to Organization (Priority: P2)

**Goal**: Admins can assign/reassign rate limit plans to organizations, with the change taking effect on the next rate limit window.

**Independent Test**: Admin assigns "pro" plan to organization X. Members immediately get pro-tier rate limits (up to TTL expiry of cache, then new plan applies).

### Implementation for User Story 4

- [ ] T033 [US4] Add plan assignment support to organization update flow — When Organization.RateLimitPlanID is updated, call RateLimitPlanService to invalidate org plan cache (ratelimit:orgplan:{orgID})
- [ ] T034 [US4] Add EventBus event publishing on plan assignment — OrganizationService publishes "rate_limit_plan.assigned" event with {orgID, oldPlanID, newPlanID}
- [ ] T035 [US4] Verify plan change behavior — assign different plan, confirm cache invalidation, confirm new limits apply on next window (current window serves remaining TTL)

**Checkpoint**: Plan assignment works end-to-end. Cache invalidation ensures prompt plan resolution. Assignment events are published to EventBus.

---

## Phase 7: Integration Tests & Polish

**Purpose**: Integration tests, documentation updates, and cross-cutting concerns.

- [ ] T036 [P] Create `tests/integration/rate_limit_plan_handler_test.go` — Integration tests:
  - Create plan (success + validation errors + duplicate name 409)
  - List plans (pagination, filtering)
  - Get plan by ID (success + not found 404)
  - Update plan (success + system plan name validation)
  - Soft-delete plan (success + system plan 403)
  - Rate limit enforcement (authenticated user with plan, 429 response, rate limit headers)
  - Usage endpoint (plan info + remaining count)
  - Unlimited plan (no rate limit, headers show "unlimited")
- [ ] T037 Create `tests/unit/rate_limit_plan_service_test.go` — Unit tests for:
  - CRUD operations (happy path + error cases)
  - Cache-backed plan lookups (cache hit + cache miss + cache error fail-open)
  - System plan deletion protection
  - Cache invalidation on mutations
- [ ] T038 Create `tests/unit/plan_aware_rate_limit_test.go` — Unit tests for:
  - Plan resolution (cache hit, cache miss, DB fallback)
  - Rate limit enforcement (under limit, over limit, exact limit)
  - Unlimited plan (skip counting, set unlimited headers)
  - Fail-open (Redis error, cache error)
  - Header correctness (X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset, Retry-After)
- [ ] T039 Verify `go test -v -race ./tests/unit/...` passes
- [ ] T040 Verify `go test -v -tags=integration ./tests/integration/... -timeout 5m` passes (requires Docker)
- [ ] T041 Update `docs/FEATURE_STATUS.md` — Add Rate Limiting Tiers section with ✅ FULLY IMPLEMENTED status
- [ ] T042 Update `AGENTS.md` — Add rate limit tiers to WHERE TO LOOK table and CODE MAP
- [ ] T043 Verify `go build ./...` + `go vet ./...` clean

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 completion — BLOCKS all user stories
- **US1 (Phase 3)**: Depends on Phase 2 — can start after foundational phase
- **US2 (Phase 4)**: Depends on Phase 2 + US1 (handler routes must exist for rate limiting to apply)
- **US3 (Phase 5)**: Depends on Phase 2 + US1 (handler + service must exist)
- **US4 (Phase 6)**: Depends on Phase 2 + US1 (service and plan mechanics must exist)
- **Polish (Phase 7)**: Depends on all user stories complete

### User Story Dependencies

- **US1 (Admin CRUD)**: Foundational → US1. No dependency on other stories.
- **US2 (Tiered Rate Limiting)**: Foundational + US1 (middleware needs working routes). Can overlap with US3/US4.
- **US3 (Usage Endpoint)**: Foundational + US1 (service layer must exist). Can overlap with US2/US4.
- **US4 (Plan Assignment)**: Foundational + US1 (service and events must exist). Can overlap with US2/US3.

### Within Each Phase

- Migrations before domain entities
- Domain entities before repositories
- Repositories before services
- Services before handlers
- Handlers before route registration
- Route registration before DI wiring
- DI wiring before integration tests

### Parallel Opportunities

Phase 1:
- T003/T004 (migration up/down) can run in parallel
- T005/T006 (org migration up/down) can run in parallel
- T010/T011/T012 (cache IncrBy implementations) can run in parallel

Phase 2:
- T014 (repo) and T016 (request DTOs) can run in parallel
- T018 (reconfigure global limiter) can run in parallel with T014-T017

Phase 7:
- T036/T037/T038 (test files) can run in parallel
- T041/T042 (doc updates) can run in parallel

---

## Parallel Example: Phase 1

```bash
# Launch all cache IncrBy implementations in parallel:
Task T010: "Implement IncrBy in internal/cache/redis.go"
Task T011: "Implement IncrBy in internal/cache/memory.go"
Task T012: "Implement IncrBy in internal/cache/noop.go"

# Launch migration pairs in parallel:
Task T003: "Create 000029_create_rate_limit_plans.up.sql"
Task T004: "Create 000029_create_rate_limit_plans.down.sql"
Task T005: "Create 000030_add_rate_limit_plan_to_organizations.up.sql"
Task T006: "Create 000030_add_rate_limit_plan_to_organizations.down.sql"
```

## Parallel Example: Phase 7

```bash
# Launch all test files in parallel:
Task T036: "Create tests/integration/rate_limit_plan_handler_test.go"
Task T037: "Create tests/unit/rate_limit_plan_service_test.go"
Task T038: "Create tests/unit/plan_aware_rate_limit_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (domain, migrations, cache extension)
2. Complete Phase 2: Foundational (repo, service, middleware)
3. Complete Phase 3: User Story 1 (CRUD endpoints)
4. **STOP and VALIDATE**: Test admin can create, list, view, update, and soft-delete plans
5. Deploy/demo if ready

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US1 (CRUD endpoints) → Test independently → Deploy/Demo (MVP!)
3. Add US2 (per-org rate limiting) → Test with real requests → Deploy/Demo
4. Add US3 (usage endpoint) → Test usage visibility → Deploy/Demo
5. Add US4 (plan assignment) → Test end-to-end → Deploy/Demo
6. Phase 7 Polish → Full feature complete

---

## Notes

- All entities use UUID PKs with `gen_random_uuid()` and `gorm.DeletedAt` for soft delete
- Service layer does NOT hold enforcer — handlers use `RequirePermission` middleware
- EventBus integration uses `SetEventBus()` setter, not constructor injection
- Cache keys follow pattern: `ratelimit:{type}:{identifier}` (ratelimit:plan:{orgID}, ratelimit:orgplan:{orgID}, ratelimit:plan_config:{planID})
- IncrBy is atomic in Redis (Lua script), mutex-guaranteed in Memory, no-op in Noop
- Global rate limiter must NOT throttle authenticated users before PlanAwareRateLimiter runs
- Fail-open on all Redis/cache errors (consistent with existing rate limiter behavior)
- Plan changes take effect on next window (current TTL serves out)
- System plans (is_system=true) are protected from deletion
- RateLimitPlanID on Organization is NOT NULL with default FK to "free" plan