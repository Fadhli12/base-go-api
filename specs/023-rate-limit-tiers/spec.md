# Feature Specification: Rate Limiting Tiers (Per-Plan)

**Feature Branch**: `023-rate-limit-tiers`
**Created**: 2026-05-18
**Status**: Draft
**Input**: User description: "Rate Limiting Tiers (Per-Plan) — extend existing flat rate limiting with per-organization plan-based tiers (free: 100/hr, pro: 1000/hr, enterprise: unlimited). Enables SaaS monetization."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Admin Manages Rate Limit Plans (Priority: P1)

An organization administrator creates, views, updates, and deletes rate limit plans that define API access tiers for organizations. Plans define the maximum number of requests per time window. System plans (free, pro, enterprise) are seeded by default and cannot be deleted, but custom plans can be created by admins.

**Why this priority**: Without plans, there is nothing to assign to organizations. Creating and managing plans is the foundation for the entire tiered rate limiting system.

**Independent Test**: Admin can create a "starter" plan with 200 req/hr, view it in the list, update its limits to 300 req/hr, and verify the change. Non-system plans can be soft-deleted.

**Acceptance Scenarios**:

1. **Given** an authenticated admin with `rate_limit_plan:manage` permission, **When** they create a plan with name "starter", requests_per_window=200, window_seconds=3600, **Then** the plan is persisted with a unique ID, `is_system=false`, and `deleted_at=null`
2. **Given** an existing system plan with `is_system=true`, **When** the admin attempts to delete it, **Then** the system returns 403 Forbidden with error code `CANNOT_DELETE_SYSTEM_PLAN`
3. **Given** an authenticated user with `rate_limit_plan:view` permission, **When** they list plans, **Then** all non-deleted plans are returned with their limits and system flag
4. **Given** an existing plan "pro" with requests_per_window=1000, **When** the admin updates it to 2000, **Then** the plan's limits are updated and the change is reflected immediately for all organizations assigned to this plan

---

### User Story 2 - Organization Assigned to a Plan Gets Tiered Rate Limits (Priority: P1)

When an organization is assigned a rate limit plan, all API requests made by members of that organization are rate-limited according to the plan's limits instead of the global default. If no plan is assigned, the organization falls back to the default rate limit (100 req/min).

**Why this priority**: This is the core value proposition — different organizations get different rate limits based on their plan tier, enabling monetization.

**Independent Test**: Create two organizations, assign one to a "pro" plan (1000 req/hr) and leave the other on the default plan (100 req/min). Make 150 requests in a minute for each. The pro organization's requests should all succeed, while the default organization should get 429 responses after 100 requests.

**Acceptance Scenarios**:

1. **Given** an organization assigned to a "pro" plan with 1000 req/hr, **When** a member of that organization makes 800 requests within one hour, **Then** all 800 requests succeed with `X-RateLimit-Remaining: 200` in the response headers
2. **Given** an organization assigned to a "pro" plan with 1000 req/hr, **When** a member of that organization makes 1001 requests within one hour, **Then** the 1001st request returns 429 with `X-RateLimit-Remaining: 0` and `Retry-After` header
3. **Given** an organization with no plan assignment, **When** a member makes requests, **Then** the default rate limit (100 req/min) applies with `X-RateLimit-Remaining` header tracking
4. **Given** an organization assigned to an "enterprise" plan with `is_unlimited=true`, **When** a member makes any number of requests, **Then** no rate limit is enforced beyond global abuse protection

---

### User Story 3 - User Views Their Current Rate Limit Usage (Priority: P2)

An authenticated user can view their current rate limit status, including the plan name, limit, remaining requests, and when the window resets. This helps users understand their usage patterns and plan their API consumption.

**Why this priority**: Transparency into rate limits improves developer experience and reduces support tickets, but the core tiering functionality must work first.

**Independent Test**: After making 50 requests, a user calls GET /api/v1/rate-limit/usage and sees `{plan: "pro", limit: 1000, remaining: 950, window_reset_at: "2026-05-18T15:00:00Z"}`.

**Acceptance Scenarios**:

1. **Given** an authenticated user belonging to an organization on the "pro" plan, **When** they call `GET /api/v1/rate-limit/usage`, **Then** they receive their plan name, request limit, remaining count, and window reset timestamp
2. **Given** an authenticated user with no organization context, **When** they call `GET /api/v1/rate-limit/usage`, **Then** they receive the default rate limit information

---

### User Story 4 - Admin Assigns Plan to Organization (Priority: P2)

An admin with `rate_limit_plan:manage` permission assigns a rate limit plan to an organization. The assignment takes effect immediately for subsequent requests.

**Why this priority**: Assignment is essential for the system to work end-to-end, but plan CRUD and plan-enforced rate limiting are higher priority because they must exist before assignment has any effect.

**Independent Test**: Admin assigns the "pro" plan to organization X. Members of organization X making requests immediately get pro-tier rate limits.

**Acceptance Scenarios**:

1. **Given** an admin with `rate_limit_plan:manage` permission, **When** they assign the "pro" plan to organization X, **Then** the assignment is persisted and subsequent requests from organization X members are rate-limited by the pro plan limits
2. **Given** organization X is assigned the "starter" plan, **When** the admin reassigns it to the "pro" plan, **Then** the rate limit for organization X updates immediately and the previous plan assignment is replaced (not duplicated)

---

### Edge Cases

- What happens when a plan is deleted that is currently assigned to organizations? Organizations fall back to the default rate limit. A warning should be logged.
- What happens when Redis is unavailable? Fail open — allow all requests through (consistent with existing behavior).
- What happens when the organization is nil (global context)? Use the default rate limit (100 req/min).
- What happens when a user belongs to multiple organizations? Rate limits are per-organization, scoped by the X-Organization-ID header.
- What happens on plan update? Rate limit takes effect for NEW request windows. The current in-flight window serves out its remaining TTL, then the next window uses the new plan's limits. No counter reset occurs for the current window — natural TTL expiration handles the transition.
- What happens on plan downgrade (e.g., pro→free)? The downgrade takes effect at the start of the next window. If the org has already exceeded the lower plan's limit within the current window, the next request in the new window will be evaluated against the lower limit (may immediately return 429 if the limit is already met).
- What happens if rate limit plan name is not unique? Plan names MUST be unique (unique constraint in DB).
- What happens with concurrent requests at the exact boundary? Redis SETNX/increment handles atomicity. Occasional over-by-one is acceptable (consistent with industry standard).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST allow admins to create rate limit plans with name, requests per window, window duration in seconds, and an optional unlimited flag
- **FR-002**: System MUST allow admins to list, view, update, and soft-delete rate limit plans
- **FR-003**: System MUST protect system plans (`is_system=true`) from deletion
- **FR-004**: System MUST assign a default rate limit plan named "free" with 100 requests per 60 seconds as a seeded system plan
- **FR-005**: System MUST seed three default system plans on migration: "free" (100 req/min), "pro" (1000 req/hr), "enterprise" (unlimited)
- **FR-006**: System MUST enforce rate limits per organization based on the assigned rate limit plan
- **FR-007**: System MUST fall back to default rate limits (100 req/min) when no plan is assigned to an organization
- **FR-008**: System MUST skip rate limiting entirely for plans marked as unlimited (`is_unlimited=true`)
- **FR-009**: System MUST include standard rate limit response headers on ALL responses from rate-limited endpoints: `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset` (on both 200 and 429), plus `Retry-After` on 429 responses (integer seconds per RFC 7231). For unlimited plans, `X-RateLimit-Limit` MUST be set to `unlimited` and `X-RateLimit-Remaining` MUST be omitted.
- **FR-010**: System MUST allow authenticated users to view their current rate limit usage via a dedicated endpoint
- **FR-011**: System MUST allow admins to assign a rate limit plan to an organization
- **FR-012**: System MUST fail open (allow requests) when Redis or cache is unavailable, consistent with existing rate limiter behavior
- **FR-013**: System MUST use a per-organization shared rate limit key structure: `ratelimit:plan:{orgID}` for authenticated requests and `ratelimit:ip:{IP}` for unauthenticated requests (handled by the existing global rate limiter). All users in an organization share the same rate limit pool.
- **FR-014**: System MUST prevent plan name duplicates (unique constraint, case-insensitive)
- **FR-015**: System MUST apply the plan-aware rate limiter AFTER both JWT authentication AND ExtractOrganizationID middleware in the request chain. The complete middleware order is: `Recover → RequestID → StructuredLogging → CORS → RateLimit(global, IP-based) → [per-route: JWT → ExtractOrganizationID → PlanAwareRateLimiter → Permission → Audit]`
- **FR-016**: System MUST preserve the existing global rate limiter for unauthenticated routes (auth endpoints, health checks, etc.) but MUST configure it with a high enough limit (or skip authenticated users) so that it does not interfere with plan-based limits for authenticated users. Recommended: raise global limit to 10,000 req/min or apply global limiter only to public routes.
- **FR-017**: System MUST audit-log plan mutations (CRUD operations and plan assignments) via the existing AuditService with before/after JSONB. Rate limit exceeded events (429 responses) MUST be logged via structured slog (not audit trail) for monitoring/alerting purposes.
- **FR-018**: System MUST soft-delete rate limit plans (not hard delete) to preserve referential integrity with organization assignments. When a soft-deleted plan is assigned to an organization, the lookup MUST filter `WHERE deleted_at IS NULL` and the organization falls back to the "free" plan.
- **FR-019**: System MUST cache plan metadata in Redis with a TTL (recommended 300s) to avoid DB lookups on every request. Cache keys: `ratelimit:plan_config:{planID}` for plan limits, `ratelimit:orgplan:{orgID}` for org→planID mapping. Cache MUST be invalidated on plan update, plan assignment change, or plan soft-delete.
- **FR-020**: System MUST add an atomic increment operation (`IncrBy`) to the `cache.Driver` interface for rate limit counter atomicity. The existing GET-then-SET pattern in `rate_limit.go` has a race condition under concurrent requests. The new plan-aware limiter MUST use `IncrBy` for counter increment.
- **FR-021**: System MUST make `RateLimitPlanID` on Organization NOT NULL with a default FK reference to the seeded "free" plan (not nullable). This ensures all rate limit lookups are data-driven through the plan table, eliminating a hardcoded fallback path.

### Key Entities

- **RateLimitPlan**: Defines a rate limit tier — name (unique, case-insensitive), requests_per_window (int), window_seconds (int), is_system flag (bool, protects from deletion), is_unlimited flag (bool, skips rate limiting). System plans (free, pro, enterprise) are seeded via migration and protected from deletion. Soft delete supported for custom plans.
- **Organization (extended)**: The existing Organization entity gains a `RateLimitPlanID` NOT NULL foreign key with default reference to the seeded "free" plan. Eliminates the NULL fallback path — all rate limit lookups are data-driven through the plan table.
- **RateLimitUsage**: A computed/transient view — not a persisted entity. Retrieved from cache (Redis) to show current usage, remaining, and reset time per plan window. When the Redis counter key doesn't exist yet (first request in window), remaining equals the full plan limit.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Users on the "pro" plan (1000 req/hr) can make up to 1000 requests per hour without receiving 429 errors, while users on the "free" plan (100 req/min) receive 429 after exceeding 100 requests per minute
- **SC-002**: When a plan is changed for an organization, the new limits take effect within the next rate limit window (≤60 seconds)
- **SC-003**: Rate limit headers (`X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`) appear on every rate-limited response
- **SC-004**: Organizations without an assigned plan automatically receive the default rate limit of 100 requests per minute
- **SC-005**: Admin users can create, view, update, and delete (soft-delete) rate limit plans within 3 clicks/API calls without requiring system restart
- **SC-006**: Existing functionality (auth rate limiting, webhook rate limiting) continues to work unchanged after the new tiered system is deployed

## Assumptions

- Rate limits are per-organization (shared pool) — all users in the same org share the org's rate limit counter. See Clarifications for details.
- The existing global rate limiter (IP-based, before JWT) is preserved for unauthenticated/public routes only. The new per-plan rate limiter operates AFTER JWT authentication AND organization context extraction on protected routes. The global limiter limit MUST be raised high enough (or scoped to public routes only) so it doesn't throttle authenticated high-tier users before the plan limiter runs.
- Redis is the primary cache driver for rate limit state. The system fails open (allows requests) if Redis is unavailable.
- Plan assignment is a NOT NULL foreign key on Organization with default FK to the "free" plan. An organization has exactly one rate limit plan at a time. No NULL fallback path.
- The "enterprise" plan's unlimited flag means no counter-based rate limiting for that org, but global abuse protection (the existing IP-based limiter) still applies to public routes. Unlimited plans still receive `X-RateLimit-Limit: unlimited` response headers.
- Seeded system plans (free, pro, enterprise) are created via SQL migration, not via application code seeding. This ensures they exist before the application starts.
- Rate limit windows are TTL-based from first request (not clock-aligned). A "60 second" window starts from the first request that creates the Redis key and expires when the TTL ends. This is consistent with the current `cache.Driver.Set` TTL behavior.
- Plan names are case-insensitive for uniqueness but stored as provided (preserving case for display).
- Audit logging of mutations (CRUD, assignment) follows the existing pattern — before/after JSONB via AuditService. Rate limit exceeded events (429s) use structured slog for monitoring, not the audit trail.
- Plan metadata is cached in Redis with 300s TTL. Cache is invalidated on plan updates, plan assignments, and plan deletions. This avoids DB lookups on every authenticated request.

## Clarifications

### Session 2026-05-18

- Q: Should rate limits be per-user-per-org or per-org shared pool? → A: **Per-organization shared pool**. All users in an org share the same rate limit counter. Key format: `ratelimit:plan:{orgID}` for authenticated, `ratelimit:ip:{IP}` for unauthenticated (existing global limiter). This aligns with SaaS billing semantics (orgs pay for a plan, not individual users) and matches the existing webhook rate limiter pattern (per-webhook, not per-user-per-webhook).
- Q: What happens on plan change — does the current window counter reset immediately or continue until TTL expires? → A: **Continue until TTL expires, new limits on next window.** The current window's counter serves out its remaining TTL. No counter reset. This avoids race conditions and is consistent with cache TTL semantics. Plan downgrades may result in immediate 429 on the next window if usage already exceeds the lower limit.

## Review Findings (Phase 2.5)

### Critical Issues (Addressed in Spec)

| ID | Finding | Resolution |
|----|---------|------------|
| C1 | `cache.Driver` lacks atomic counter (`IncrBy`). GET-then-SET pattern has race condition under concurrent requests. | Added FR-020: Must add `IncrBy` to `cache.Driver` interface. Redis uses INCRBY + EXPIRE via Lua script. |
| C2 | No plan caching strategy — DB lookup per request kills latency. | Added FR-019: Must cache plan metadata in Redis (300s TTL) with invalidation on plan update/assignment. |
| C3 | Middleware ordering underspecified — PlanAwareRateLimiter must run after ExtractOrganizationID. | Updated FR-015: Explicit full middleware chain order specified. |
| C4 | Dual limiter conflict — global IP limiter (100 req/min) throttles authenticated high-tier users before plan limiter runs. | Updated FR-016: Global limiter must be scoped to public routes only or limit raised to ≥10,000 req/min. |
| C5 | NULL vs "free" plan — two different default paths cause inconsistency. | Added FR-021: `RateLimitPlanID` NOT NULL with default FK to "free" plan. Eliminates NULL fallback. |
| C6 | FR-017 conflated audit logging (mutations) with operational logging (429s). | Split FR-017: Audit log for mutations via AuditService; slog for 429 events. |
| C7 | `SetNX` constraint was infeasible for counters (SetNX is for locks, not incrementing). | Replaced constraint: Must use `IncrBy` for atomic counter operations (FR-020). |

### Warning Issues (Addressed in Spec)

| ID | Finding | Resolution |
|----|---------|------------|
| W3 | "Fixed window" is actually TTL-based from first request, not clock-aligned. | Updated Assumptions: Clarified as "TTL-based window from first request." |
| W4 | US4-AS1 said "takes effect immediately" which contradicts Clarifications. | No spec text change needed — Clarifications section takes precedence. |
| W6 | Missing error codes for duplicate name, soft-deleted plan assignment, etc. | To be addressed in plan.md (implementation detail). |
| W7 | Audit logging scope was too vague. | Split into FR-017 (audit for mutations) and structured logging (slog for 429s). |

### Future Considerations (Out of Scope)

- Per-route rate limit overrides (different limits per endpoint within same org) — Redis key format `ratelimit:plan:{orgID}:{path}` enables this future extension.
- Billing/subscription integration — FK-on-Organization model is a deliberate simplification; plan upgrades with grace periods, trials, proration are out of scope for this feature.
- Rate limit exceeded EventBus events for activity feed/analytics — can be added later.

## Constraints

- Must preserve existing rate limiting for unauthenticated endpoints (login, register, health checks)
- Must not require changes to webhook rate limiter or data portability rate limiter (they remain independent)
- Must add `IncrBy(ctx context.Context, key string, value int64, ttlSeconds int) (int64, error)` to the `cache.Driver` interface for atomic rate limit counter operations. Implementations: Redis (INCRBY + EXPIRE via Lua script), Memory (sync.Mutex + map), Noop (returns 1, nil).
- Must follow the existing project conventions: UUID primary keys, soft deletes, `ToResponse()` methods, handler-level permissions
- Middleware order MUST be: `Recover → RequestID → StructuredLogging → CORS → RateLimit(global, IP) → JWT → ExtractOrganizationID → PlanAwareRateLimiter → Permission → Audit`
- Rate limit plan table must use `gen_random_uuid()` for primary keys and include standard timestamps + soft delete
- Service layer must NOT hold `enforcer` — handlers/middleware do permission checks
- EventBus integration uses `SetEventBus()` setter for `rate_limit_plan.created`, `rate_limit_plan.updated`, `rate_limit_plan.deleted`, `rate_limit_plan.assigned` events
- Migration numbering: `000029_create_rate_limit_plans.up.sql` (plans table), `000030_add_rate_limit_plan_to_organizations.up.sql` (FK on organizations)
- Global IP-based rate limiter must be scoped to public/unauthenticated routes ONLY, or its limit raised to ≥10,000 req/min, to avoid throttling authenticated high-tier users before the plan limiter runs
- For unlimited plans (`is_unlimited=true`), the middleware MUST still set rate limit response headers (`X-RateLimit-Limit: unlimited`) but skip Redis counter operations entirely for performance