# Implementation Plan: Rate Limiting Tiers (Per-Plan)

**Branch**: `023-rate-limit-tiers` | **Date**: 2026-05-18 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/023-rate-limit-tiers/spec.md`

## Summary

Add per-organization rate limit plans to the Go API, replacing the current flat IP-based rate limiter with a tiered system where organizations are assigned plans (free/pro/enterprise) that determine their API rate limits. The existing global IP-based rate limiter is retained for unauthenticated routes. A new `PlanAwareRateLimiter` middleware runs after JWT + ExtractOrganizationID on authenticated routes, reading the organization's assigned plan from a cached lookup and enforcing per-org rate limits using atomic `IncrBy` operations. The feature includes full CRUD for rate limit plans, plan assignment to organizations, a usage endpoint, and 3 seeded default plans via migration.

## Technical Context

**Language/Version**: Go 1.22+
**Primary Dependencies**: Echo v4, GORM, Casbin, Redis (via `cache.Driver`)
**Storage**: PostgreSQL (plans + organizations), Redis (rate limit counters + plan metadata cache)
**Testing**: Go `testing` + `testify` (unit), `testcontainers-go` (integration)
**Target Platform**: Linux server (Docker)
**Project Type**: Web service (REST API)
**Performance Goals**: ≤2ms overhead per request for plan-aware rate limiting; ≥1000 req/s sustained
**Constraints**: Fail-open on Redis errors; atomic counters required for correctness; plan cache 300s TTL
**Scale/Scope**: Multi-tenant with per-org rate limits; 3 seeded plans + unlimited custom plans; 6 API endpoints

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Production-Ready | ✅ PASS | Structured logging via `slog`, graceful shutdown, health checks, edge cases handled in spec |
| II. RBAC Mandatory | ✅ PASS | Uses `RequirePermission(enforcer, "rate_limit_plan", "view/manage")` on route groups; service does NOT hold enforcer |
| III. Soft Deletes | ✅ PASS | `deleted_at gorm.DeletedAt` on RateLimitPlan; system plans protected from deletion |
| IV. Stateless JWT | ✅ PASS | No JWT changes; rate limiting is independent of token lifecycle |
| V. PostgreSQL + Migrations | ✅ PASS | Two migration files: `000029_create_rate_limit_plans.up.sql`, `000030_add_rate_limit_plan_to_organizations.up.sql` |
| VI. Multi-Instance Consistency | ✅ PASS | Plan metadata cached in Redis (300s TTL); cache invalidated on plan update/assignment; rate limit counters in Redis |
| VII. Audit Logging | ✅ PASS | Mutations (CRUD, assignment) via AuditService with before/after JSONB; 429 events via slog (not audit trail) |
| VIII. Org-Scoped Multi-Tenancy | ✅ PASS | Plans are global resources; assignment is org-scoped via FK; rate limit key includes orgID |
| IX. Event-Driven Architecture | ✅ PASS | EventBus events for plan CRUD and assignment via `SetEventBus()` setter |
| X. Background Job Processing | N/A | No background workers needed for this feature |

**No constitution violations. Gate passed.**

## Project Structure

### Documentation (this feature)

```text
specs/023-rate-limit-tiers/
├── plan.md              # This file
├── spec.md              # Feature specification
├── research.md          # Phase 0 output (research)
├── data-model.md        # Phase 1 output (entity model)
├── quickstart.md        # Phase 1 output (usage guide)
├── contracts/           # Phase 1 output (interface contracts)
│   └── rate-limit-plan.md
└── checklists/
    └── requirements.md  # Quality checklist (all pass)
```

### Source Code (repository root)

```text
internal/
├── domain/
│   └── rate_limit_plan.go          # RateLimitPlan entity, DTOs, business methods, response types
├── repository/
│   └── rate_limit_plan.go           # RateLimitPlanRepository interface + GORM implementation
├── service/
│   └── rate_limit_plan.go           # RateLimitPlanService: CRUD + plan caching + audit + EventBus
├── http/
│   ├── handler/
│   │   └── rate_limit_plan.go       # RateLimitPlanHandler: 6 endpoints + RequirePermission
│   ├── middleware/
│   │   └── plan_aware_rate_limit.go  # PlanAwareRateLimiter: per-org rate limit middleware
│   └── request/
│       └── rate_limit_plan.go        # Request DTOs with validation
├── config/
│   └── rate_limit_plan.go           # RateLimitPlanConfig: environment variable defaults
└── cache/
    ├── cache.go                      # Extended: IncrBy method on Driver interface
    ├── redis.go                      # Extended: IncrBy implementation (Lua script)
    ├── memory.go                     # Extended: IncrBy implementation (mutex + map)
    └── noop.go                       # Extended: IncrBy implementation (returns 1, nil)

migrations/
├── 000029_create_rate_limit_plans.up.sql
├── 000029_create_rate_limit_plans.down.sql
├── 000030_add_rate_limit_plan_to_organizations.up.sql
└── 000030_add_rate_limit_plan_to_organizations.down.sql

tests/
├── unit/
│   ├── rate_limit_plan_service_test.go
│   └── plan_aware_rate_limit_test.go
└── integration/
    └── rate_limit_plan_handler_test.go
```

**Structure Decision**: Follows existing project pattern exactly — domain entities, repository interfaces + GORM implementations, service layer with setter injection, HTTP handlers with `RequirePermission` middleware, request DTOs with validation, and config structs. The `cache.Driver` interface extension (`IncrBy`) is a minimal additive change to an existing file.

## Complexity Tracking

> No constitution violations to justify. This section is empty.

---

## Architecture

### Request Flow (Authenticated)

```
Request
  → Recover
  → RequestID
  → StructuredLogging
  → CORS
  → RateLimit(global, IP-based, 10000/min or public-only)    ← existing, reconfigured
  → JWT                                                        ← existing
  → ExtractOrganizationID                                      ← existing
  → PlanAwareRateLimiter                                       ← NEW
  → Permission                                                 ← existing
  → Audit                                                      ← existing (mutations only)
  → Handler
```

### Plan Resolution Flow

```
Request arrives (authenticated)
  → Extract orgID from context (X-Organization-ID header)
  → Check plan cache: ratelimit:orgplan:{orgID}
    → Cache hit: use planID
    → Cache miss: query DB for Organization.RateLimitPlanID
      → Cache result with 300s TTL
  → Check plan config cache: ratelimit:plan_config:{planID}
    → Cache hit: use {requests_per_window, window_seconds, is_unlimited}
    → Cache miss: query DB for RateLimitPlan
      → Cache result with 300s TTL
  → If is_unlimited:
    → Set X-RateLimit-Limit: unlimited, skip Redis counter, proceed
  → Else:
    → Redis IncrBy on ratelimit:plan:{orgID} with TTL = window_seconds
    → If count > requests_per_window: return 429 + headers
    → Else: set X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset, proceed
```

### Plan Caching Strategy

```
ratelimit:orgplan:{orgID}           → UUID (plan ID)     | TTL: 300s
ratelimit:plan_config:{planID}      → JSON {r: int, w: int, u: bool} | TTL: 300s
ratelimit:plan:{orgID}              → int (counter)      | TTL: window_seconds

Invalidation triggers:
- Plan CRUD → Delete ratelimit:plan_config:{planID}
- Plan assignment change → Delete ratelimit:orgplan:{orgID}
- Plan soft-delete → Delete ratelimit:plan_config:{planID} + ratelimit:orgplan:{orgID} for affected orgs
```

### EventBus Events

```go
// internal/domain/rate_limit_plan_events.go
const (
    EventRateLimitPlanCreated = "rate_limit_plan.created"
    EventRateLimitPlanUpdated = "rate_limit_plan.updated"
    EventRateLimitPlanDeleted = "rate_limit_plan.deleted"
    EventRateLimitPlanAssigned = "rate_limit_plan.assigned"
)
```

### Graceful Shutdown Order

```
server → eventBus → rateLimitPlanService (cache invalidation goroutine) → workers → enforcer → db → redis
```

---

## Data Model

### RateLimitPlan

```sql
CREATE TABLE rate_limit_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    requests_per_window INTEGER NOT NULL CHECK (requests_per_window > 0),
    window_seconds INTEGER NOT NULL CHECK (window_seconds > 0),
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    is_unlimited BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP WITH TIME ZONE,

    CONSTRAINT uq_rate_limit_plans_name UNIQUE (name) WHERE deleted_at IS NULL,
    CONSTRAINT chk_requests_or_unlimited CHECK (is_unlimited = TRUE OR requests_per_window > 0)
);

-- Seed system plans
INSERT INTO rate_limit_plans (id, name, requests_per_window, window_seconds, is_system, is_unlimited) VALUES
    ('a0000000-0000-0000-0000-000000000001', 'free', 100, 60, TRUE, FALSE),
    ('a0000000-0000-0000-0000-000000000002', 'pro', 1000, 3600, TRUE, FALSE),
    ('a0000000-0000-0000-0000-000000000003', 'enterprise', 0, 0, TRUE, TRUE);

-- Auto-update trigger
CREATE OR REPLACE FUNCTION update_rate_limit_plans_updated_at()
RETURNS TRIGGER AS $$
BEGIN NEW.updated_at = NOW(); RETURN NEW; END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_rate_limit_plans_updated_at
    BEFORE UPDATE ON rate_limit_plans
    FOR EACH ROW EXECUTE FUNCTION update_rate_limit_plans_updated_at();
```

### Organization Extension (000030)

```sql
-- Add NOT NULL FK to organizations with default to 'free' plan
ALTER TABLE organizations
    ADD COLUMN rate_limit_plan_id UUID NOT NULL
        DEFAULT 'a0000000-0000-0000-0000-000000000001'
        REFERENCES rate_limit_plans(id) ON DELETE SET NULL;

-- Index for plan lookups
CREATE INDEX idx_organizations_rate_limit_plan_id ON organizations(rate_limit_plan_id);
```

### Key Relationships

```
RateLimitPlan 1 ←→ N Organization (many orgs share one plan)
Organization has exactly 1 RateLimitPlan (NOT NULL FK)
```

---

## API Contracts

### Endpoints

| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| POST | `/api/v1/rate-limit-plans` | `rate_limit_plan:manage` | Create plan |
| GET | `/api/v1/rate-limit-plans` | `rate_limit_plan:view` | List plans (paginated) |
| GET | `/api/v1/rate-limit-plans/:id` | `rate_limit_plan:view` | Get plan by ID |
| PUT | `/api/v1/rate-limit-plans/:id` | `rate_limit_plan:manage` | Update plan |
| DELETE | `/api/v1/rate-limit-plans/:id` | `rate_limit_plan:manage` | Soft-delete plan (non-system only) |
| GET | `/api/v1/rate-limit/usage` | (authenticated only) | Current user's rate limit usage |

### Create Plan

```json
POST /api/v1/rate-limit-plans
Authorization: Bearer <token>
X-Organization-ID: <org-id>

{
  "name": "starter",
  "requests_per_window": 200,
  "window_seconds": 3600,
  "is_unlimited": false
}
```

**Response**:
```json
{
  "data": {
    "id": "uuid",
    "name": "starter",
    "requests_per_window": 200,
    "window_seconds": 3600,
    "is_system": false,
    "is_unlimited": false,
    "created_at": "2026-05-18T10:00:00Z",
    "updated_at": "2026-05-18T10:00:00Z"
  }
}
```

### Update Plan

```json
PUT /api/v1/rate-limit-plans/:id
Authorization: Bearer <token>

{
  "requests_per_window": 300,
  "window_seconds": 3600
}
```

### Get Rate Limit Usage

```json
GET /api/v1/rate-limit/usage
Authorization: Bearer <token>
X-Organization-ID: <org-id>
```

**Response**:
```json
{
  "data": {
    "plan": {
      "id": "uuid",
      "name": "pro",
      "requests_per_window": 1000,
      "window_seconds": 3600,
      "is_unlimited": false
    },
    "limit": 1000,
    "remaining": 950,
    "window_reset_at": "2026-05-18T15:00:00Z"
  }
}
```

**For unlimited plans**:
```json
{
  "data": {
    "plan": {
      "id": "uuid",
      "name": "enterprise",
      "requests_per_window": 0,
      "window_seconds": 0,
      "is_unlimited": true
    },
    "limit": "unlimited",
    "remaining": "unlimited",
    "window_reset_at": null
  }
}
```

### Error Responses

| Code | Error Code | Description |
|------|-----------|-------------|
| 400 | VALIDATION_ERROR | Invalid request body (name format, requests_per_window ≤ 0, etc.) |
| 403 | CANNOT_DELETE_SYSTEM_PLAN | Attempted to delete a plan with `is_system=true` |
| 404 | NOT_FOUND | Plan ID not found |
| 409 | CONFLICT | Plan name already exists |
| 429 | RATE_LIMIT_EXCEEDED | Rate limit exceeded (from PlanAwareRateLimiter) |

### Validation Rules

- `name`: Required, 1-100 chars, unique (case-insensitive where `deleted_at IS NULL`), regex `^[a-z0-9_-]+$`
- `requests_per_window`: Required if `is_unlimited=false`, must be > 0
- `window_seconds`: Required if `is_unlimited=false`, must be > 0
- `is_system`: Cannot be set on create (system flag set via migration only)
- `is_unlimited`: If true, `requests_per_window` and `window_seconds` are ignored

### Rate Limit Response Headers

On ALL responses from rate-limited endpoints:

| Header | Value | Description |
|--------|-------|-------------|
| `X-RateLimit-Limit` | `1000` or `unlimited` | Maximum requests per window |
| `X-RateLimit-Remaining` | `950` or `unlimited` | Remaining requests in current window |
| `X-RateLimit-Reset` | Unix timestamp | When the current window resets |
| `Retry-After` | Seconds (only on 429) | Seconds until retry is allowed |

---

## Implementation Phases

### Phase 1: Domain Entities, Config, Migrations, Permissions

**Commit**: `feat(023): add rate limit plan domain entities, config, migrations, and permissions seed`

- Create `internal/domain/rate_limit_plan.go` — RateLimitPlan entity, DTOs (CreateRequest, UpdateRequest, RateLimitPlanResponse, RateLimitPlanListResponse, UsageResponse), business methods (IsSystemProtected, ToResponse), event types
- Create `internal/config/rate_limit_plan.go` — RateLimitPlanConfig struct with env var defaults (default plan ID, cache TTL, global rate limit for authenticated routes)
- Create `migrations/000029_create_rate_limit_plans.up.sql` — rate_limit_plans table with seed data, trigger, constraints
- Create `migrations/000029_create_rate_limit_plans.down.sql` — drop trigger, drop table
- Create `migrations/000030_add_rate_limit_plan_to_organizations.up.sql` — add NOT NULL FK column with default to 'free' plan UUID, create index
- Create `migrations/000030_add_rate_limit_plan_to_organizations.down.sql` — drop column, restore previous state
- Add permissions to `config/permissions.yaml` (rate_limit_plan:view, rate_limit_plan:manage)
- Add migration run to `cmd/api/main.go`
- Verify: `go build ./...` passes

### Phase 2: Cache Interface Extension + Repository

**Commit**: `feat(023): add IncrBy to cache driver interface and implement rate limit plan repository`

- Extend `internal/cache/cache.go` — Add `IncrBy(ctx context.Context, key string, value int64, ttlSeconds int) (int64, error)` to Driver interface
- Extend `internal/cache/redis.go` — Implement IncrBy using `INCRBY` + `EXPIRE` (or Lua script for atomicity)
- Extend `internal/cache/memory.go` — Implement IncrBy using `sync.Mutex` + map (with TTL tracking)
- Extend `internal/cache/noop.go` — Implement IncrBy returning `(1, nil)`
- Add unit tests for IncrBy in all 3 backends
- Create `internal/repository/rate_limit_plan.go` — RateLimitPlanRepository interface (6 methods: Create, FindByID, FindByName, List, Update, SoftDelete) + GORM implementation
- Verify: `go build ./...` + unit tests pass

### Phase 3: Service Layer

**Commit**: `feat(023): add rate limit plan service with CRUD, caching, and EventBus integration`

- Create `internal/service/rate_limit_plan.go` — RateLimitPlanService with:
  - CRUD: Create, GetByID, GetByName, List, Update, SoftDelete
  - Plan caching: GetPlanByID (cache-backed), GetPlanByOrgID (org→planID lookup)
  - Cache invalidation: invalidatePlanCache, invalidateOrgPlanCache on mutations
  - Audit logging: LogAction for all mutations with before/after JSONB
  - EventBus: SetEventBus() setter + SubscribeToEventBus for potential future cross-service reactions
  - System plan protection: Reject delete if is_system=true
- Verify: `go build ./...` + unit tests for caching and CRUD logic

### Phase 4: Plan-Aware Rate Limit Middleware

**Commit**: `feat(023): add PlanAwareRateLimiter middleware with org-scoped rate limiting`

- Create `internal/http/middleware/plan_aware_rate_limit.go` — PlanAwareRateLimiter struct with:
  - Constructor: `NewPlanAwareRateLimiter(cacheDriver, rateLimitPlanService, logger)`
  - `Middleware()` method returning `echo.MiddlewareFunc`
  - Plan resolution: extract orgID → cache lookup → DB fallback → plan config cache → apply limits
  - Unlimited plan handling: set headers, skip Redis counter
  - Rate limit enforcement: `IncrBy` on `ratelimit:plan:{orgID}` with TTL
  - Header setting: X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset, Retry-After
  - Fail-open: if Redis unavailable or cache lookup fails, allow request and log error
- Update `internal/http/server.go` — Register PlanAwareRateLimiter on the protected route group AFTER JWT and ExtractOrganizationID
- Reconfigure global rate limiter — either apply only to public routes or raise limit to 10,000/min
- Add comprehensive unit tests for PlanAwareRateLimiter (mock cache, mock service)
- Verify: `go build ./...` + unit tests pass

### Phase 5: Handler + Request/Response DTOs

**Commit**: `feat(023): add rate limit plan handler, request DTOs, and route registration`

- Create `internal/http/request/rate_limit_plan.go` — CreateRateLimitPlanRequest, UpdateRateLimitPlanRequest, ListRateLimitPlansRequest with validation
- Create `internal/http/handler/rate_limit_plan.go` — RateLimitPlanHandler with:
  - Create, GetByID, List, Update, SoftDelete (5 CRUD endpoints)
  - RequirePermission middleware on route groups (not enforcer in service)
  - Audit logging via AuditService for mutations
  - Usage endpoint (GET /api/v1/rate-limit/usage) — reads from cache, returns plan info + remaining
- Wire route registration in `internal/http/server.go` (RegisterRateLimitPlanRoutes)
- Wire DI in `cmd/api/main.go` (create repos, service, handler, register routes, start reaper if needed)
- Verify: `go build ./...` passes

### Phase 6: Integration Tests + Polish

**Commit**: `feat(023): add integration tests and polish for rate limit tiers`

- Create `tests/integration/rate_limit_plan_handler_test.go` — Integration tests for:
  - Create plan (success + validation errors + duplicate name)
  - List plans (pagination)
  - Get plan by ID
  - Update plan (success + system plan protection is NOT testable via API)
  - Soft-delete plan (success + system plan protection)
  - Rate limit enforcement (authenticated user with plan, 429 response, headers)
  - Usage endpoint (returns plan info + remaining count)
  - Unlimited plan (no rate limit, headers show "unlimited")
- Verify: `go test -v -race ./tests/unit/...` passes
- Verify: `go test -v -tags=integration ./tests/integration/... -timeout 5m` passes (requires Docker)
- Update `docs/FEATURE_STATUS.md` — Add §5.2 Rate Limiting Tiers with ✅ FULLY IMPLEMENTED status
- Update `AGENTS.md` — Add rate limit tiers to WHERE TO LOOK table and CODE MAP
- Verify: `go build ./...` + `go vet ./...` clean

---

## Quickstart

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `RATE_LIMIT_PLAN_CACHE_TTL` | 300 | Cache TTL for plan metadata and org→planID mapping (seconds) |
| `RATE_LIMIT_DEFAULT_PLAN_ID` | (seeded free plan UUID) | UUID of the default rate limit plan (for new orgs) |
| `RATE_LIMIT_GLOBAL_AUTHENTICATED_LIMIT` | 10000 | Global IP-based rate limit for authenticated routes (requests/min) |
| `RATE_LIMIT_GLOBAL_UNAUTHENTICATED_LIMIT` | 100 | Global IP-based rate limit for unauthenticated routes (requests/min) |

### Running the Feature

```bash
# 1. Run migrations
make migrate

# 2. Start the API
make serve

# 3. Create a rate limit plan (admin)
curl -X POST http://localhost:8080/api/v1/rate-limit-plans \
  -H "Authorization: Bearer <admin-token>" \
  -H "X-Organization-ID: <org-id>" \
  -H "Content-Type: application/json" \
  -d '{"name": "starter", "requests_per_window": 200, "window_seconds": 3600}'

# 4. Assign a plan to an organization (admin)
# (This is done via Organization update — RateLimitPlanID field)

# 5. Check rate limit usage
curl http://localhost:8080/api/v1/rate-limit/usage \
  -H "Authorization: Bearer <token>" \
  -H "X-Organization-ID: <org-id>"
```

### Testing

```bash
# Unit tests (no Docker)
go test -v -race -coverprofile=coverage.txt ./tests/unit/...

# Integration tests (requires Docker)
go test -v -tags=integration ./tests/integration/... -timeout 5m

# Linting
make lint
```