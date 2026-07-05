# Feature Specification: Enhanced Health Checks

**Feature Branch**: `028-enhanced-health-checks`
**Created**: 2026-07-06
**Status**: Draft
**Input**: User description: "Enhanced Health Checks - extend existing /healthz and /readyz endpoints with component-level health checks (PostgreSQL latency, Redis latency, storage driver, email provider, worker status) and add new GET /api/v1/health/detailed admin endpoint. Existing /healthz and /readyz must remain unchanged for Kubernetes compatibility. Detailed health requires admin permission."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Detailed Component Health Visibility (Priority: P1)

A platform operator or on-call engineer wants to see the real-time health of every backend dependency (database, cache, storage, email provider, background workers) in a single response so they can quickly diagnose which component is degraded during an incident without SSH-ing into boxes or scraping logs.

**Why this priority**: This is the core deliverable. The whole feature exists to give operators component-level visibility in one call. Without it, the feature has no value.

**Independent Test**: Can be fully tested by calling the new detailed health endpoint as an admin and verifying the response contains a status entry for every registered component, and delivers a single-shot diagnostic view.

**Acceptance Scenarios**:

1. **Given** the API is running and the caller is authenticated as an admin, **When** the caller requests the detailed health endpoint, **Then** the response returns an overall status plus a per-component breakdown (database, cache, storage, email, workers) with status and latency for each.
2. **Given** the database is slow but reachable (latency above the degraded threshold but below the failure timeout), **When** the caller requests detailed health, **Then** the overall status is reported as `degraded`, the database component is marked `degraded` with its measured latency, and all other healthy components remain `ok`.
3. **Given** the cache (Redis) is unreachable, **When** the caller requests detailed health, **Then** the overall status is `unhealthy`, the cache component is marked `unhealthy` with an error message, and the response HTTP status reflects the unhealthy state.
4. **Given** a non-admin authenticated user requests detailed health, **When** the request is processed, **Then** the response is a permission denied error and no component details are leaked.

---

### User Story 2 - Stable Kubernetes Probes (Priority: P2)

A Kubernetes cluster administrator needs the existing liveness and readiness probes to continue returning the same shape and status codes they always have, so that upgrading the API does not cause pod restarts or rollout failures.

**Why this priority**: Regression safety. Operators will not deploy this feature if it breaks existing probes. Must be preserved, but is a constraint rather than new value.

**Independent Test**: Can be tested by hitting `/healthz` and `/readyz` and confirming the response body shape, status codes, and component checks match the pre-feature behavior byte-for-byte (excluding incidental headers like timestamp).

**Acceptance Scenarios**:

1. **Given** the API is running, **When** any client (no auth) requests `/healthz`, **Then** the response is HTTP 200 with a body of `{"status":"ok"}`, identical to the pre-feature behavior.
2. **Given** the API is running with DB and Redis connected, **When** any client (no auth) requests `/readyz`, **Then** the response is HTTP 200 with the existing `ReadyzSuccessResponse` shape and the same `database`/`redis` checks.
3. **Given** the database is down, **When** any client requests `/readyz`, **Then** the response is HTTP 503 with the existing error envelope shape, unchanged from pre-feature behavior.

---

### User Story 3 - Configurable Degradation Thresholds (Priority: P3)

An operator wants to tune what counts as "degraded" vs "unhealthy" per component via configuration, so the health check reflects their SLOs rather than hard-coded defaults (e.g., their database SLO is 500ms, not the default 200ms).

**Why this priority**: Useful but not MVP-critical. The feature ships value with sensible defaults; configurability makes it adaptable to different environments.

**Independent Test**: Can be tested by changing a config value, restarting the API, and verifying the detailed health response reflects the new threshold for the affected component.

**Acceptance Scenarios**:

1. **Given** the operator has configured a database degraded latency threshold of 500ms, **When** the database responds in 350ms, **Then** the database component is reported as `ok` in detailed health.
2. **Given** the same 500ms threshold, **When** the database responds in 600ms but is still reachable, **Then** the database component is reported as `degraded` with latency 600ms.
3. **Given** no threshold is configured for a component, **When** detailed health runs, **Then** the system uses a sensible built-in default for that component.

---

### Edge Cases

- What happens when a component check itself panics or hangs? The check must be bounded by a per-component timeout and a recover wrapper so one bad check cannot bring down the whole detailed health response.
- What happens when the detailed health endpoint is requested while the API is starting up (before workers are registered)? Worker status should report `unknown` rather than `unhealthy`, since absence during boot is not a failure.
- What happens when a component is not configured (e.g., email provider is `none`/disabled)? It should be reported as `not_configured` with status `ok` (a non-configured optional component is not a failure), distinct from `unhealthy`.
- What happens when the storage driver is configured but the backing bucket/disk is unreachable? The component should be `unhealthy` with the underlying error surfaced (sanitized of secrets).
- What happens when an unauthenticated request hits the detailed endpoint? Standard 401 response, no component data exposed.
- What happens when a component check exceeds the per-component timeout? The component is marked `degraded` (slow) if it eventually returns, or `unhealthy` if it times out completely.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST provide a new authenticated endpoint that returns the health status of every registered backend component in a single response.
- **FR-002**: System MUST report an overall status of `ok`, `degraded`, or `unhealthy` based on the aggregate of component statuses, where `degraded` means at least one component is slow but reachable and `unhealthy` means at least one component is unreachable.
- **FR-003**: System MUST include the following component checks in the detailed response: database reachability + latency, cache (Redis) reachability + latency, storage driver reachability, email provider reachability (when configured), and background worker liveness.
- **FR-004**: System MUST preserve the existing `/healthz` and `/readyz` endpoints exactly — same path, same auth (none), same response body shape, same status codes, same component checks for `/readyz`.
- **FR-005**: System MUST enforce admin-only access on the detailed health endpoint; non-admin authenticated users and unauthenticated requests MUST be rejected.
- **FR-006**: System MUST bound each component check with an independent timeout so a single slow component cannot block the overall response beyond a reasonable total budget.
- **FR-007**: System MUST report per-component latency in milliseconds alongside status.
- **FR-008**: System MUST distinguish between `not_configured` (optional component disabled by config) and `unhealthy` (configured but unreachable) for components like the email provider.
- **FR-009**: System MUST allow operators to configure per-component latency thresholds that determine the boundary between `ok` and `degraded` states, with sensible defaults when not set.
- **FR-010**: System MUST recover from panics inside any individual component check so that one failing check cannot crash the handler or omit the rest of the response.
- **FR-011**: System MUST sanitize error messages returned by component checks to ensure no secrets, connection strings, or credentials are leaked in the response.
- **FR-012**: System MUST log each detailed health invocation for audit purposes (actor, outcome, overall status).
- **FR-013**: System MUST report worker liveness as `ok` when the worker's main loop is running, `degraded` when it is running but behind on its queue, and `unhealthy` when the worker has stopped or cannot be reached.
- **FR-014**: System MUST return appropriate HTTP status codes for the detailed endpoint: 200 for `ok` or `degraded`, 503 for `unhealthy`.

### Key Entities *(include if feature involves data)*

- **ComponentCheckResult**: The result of probing a single backend component. Attributes: component name, status (`ok`/`degraded`/`unhealthy`/`not_configured`/`unknown`), latency in milliseconds, optional error message (sanitized), optional extra metadata (e.g., queue depth for workers).
- **DetailedHealthReport**: The aggregate report returned by the detailed endpoint. Attributes: overall status, timestamp, map of component name → `ComponentCheckResult`, optional version/build info for context.
- **HealthConfig**: Operator-tunable configuration. Attributes: per-component degraded latency thresholds, per-component check timeouts, overall response timeout, list of enabled component checks.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Operators can retrieve the complete health picture of every backend dependency in a single authenticated request under 2 seconds under normal conditions.
- **SC-002**: Operators can identify which specific component is degraded or unhealthy within 5 seconds of an incident, without needing to SSH into servers or tail logs.
- **SC-003**: Existing Kubernetes rollouts continue to succeed without any pod restart caused by probe shape changes — zero regression on `/healthz` and `/readyz` behavior.
- **SC-004**: 100% of panics inside any single component check are contained and the detailed health response still returns a complete report for all other components.
- **SC-005**: No secrets, connection strings, or credentials appear in any health response body across all component states (ok, degraded, unhealthy, not_configured).
- **SC-006**: Operators can adjust the degraded/unhealthy latency threshold for any component via configuration and have the new threshold take effect on the next request without code changes.

## Assumptions

- Operators have a stable network path from their workstation to the API's admin endpoint.
- The existing `/healthz` and `/readyz` endpoints are currently consumed by Kubernetes and must not change their contract — this is a hard constraint, not a default.
- The existing authenticated route group and permission system (Casbin RBAC) will be reused for protecting the detailed endpoint; no new auth mechanism is being introduced.
- Background workers expose (or can cheaply expose) a liveness signal — for workers that do not, the check reports `unknown` rather than failing the whole report.
- The email provider is an optional component; when `EMAIL_PROVIDER=none` (or unset and no default), the check reports `not_configured` and does not affect overall status.
- Storage driver exposes a simple ping/stat operation that can be used for the reachability check.
- Per-component check timeouts default to 2 seconds each, with an overall response budget of 5 seconds; these are overridable via configuration.
- Sensible default degraded thresholds: database 200ms, cache 100ms, storage 500ms, email provider 1000ms, worker queue lag 60s — operators can override all of these.
- The audit log entry for detailed health invocations follows the existing AuditService pattern and does not require a new audit event type.