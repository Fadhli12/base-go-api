# Feature Specification: Circuit Breaker

**Feature Branch**: `026-circuit-breaker`
**Created**: 2026-05-25
**Status**: Draft
**Input**: User description: "Circuit Breaker — when external services (SendGrid, S3, SES) go down, circuit breaker prevents cascading failures. Opens circuit after N failures, half-opens to test recovery, closes when healthy. Redis-backed state for multi-instance coordination."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Automatic Failure Protection (Priority: P1)

As a platform operator, when an external service (SendGrid, SES, S3) becomes unavailable, I need the circuit breaker to automatically open after repeated failures so that the API stops wasting resources on doomed requests and returns fast, meaningful errors instead of hanging or timing out.

**Why this priority**: This is the core value proposition — prevent cascading failures and protect system stability. Without this, one downstream outage can take down the entire API.

**Independent Test**: Can be fully tested by configuring a circuit breaker for an email provider, simulating repeated failures, and verifying the circuit opens and returns fast errors. Delivers immediate resilience value.

**Acceptance Scenarios**:

1. **Given** a circuit breaker in Closed state, **When** the wrapped service returns errors for MaxFailures consecutive attempts, **Then** the circuit transitions to Open state and subsequent calls fail immediately without contacting the service
2. **Given** a circuit breaker in Open state, **When** the configured timeout elapses, **Then** the circuit transitions to HalfOpen state and allows a limited number of test requests through
3. **Given** a circuit breaker in HalfOpen state, **When** enough successful requests reach the SuccessThreshold, **Then** the circuit transitions back to Closed state and normal traffic resumes
4. **Given** a circuit breaker in HalfOpen state, **When** a test request fails, **Then** the circuit immediately transitions back to Open state

---

### User Story 2 - Circuit Breaker Monitoring (Priority: P2)

As a DevOps engineer, I need to view the current state of all circuit breakers (closed, open, half-open) and their metrics (failure counts, success counts, last failure time) so that I can diagnose external service issues and understand system health.

**Why this priority**: Observability is essential for operating circuit breakers in production. Without visibility, operators can't understand why requests are failing or whether to manually intervene.

**Independent Test**: Can be tested by creating circuit breakers, triggering state changes, and querying the API endpoints to verify correct state reporting and metrics.

**Acceptance Scenarios**:

1. **Given** one or more circuit breakers exist, **When** a user with `circuit_breaker:view` permission calls `GET /api/v1/circuit-breakers`, **Then** the system returns a list of all breakers with their current state, failure count, success count, and last state change time
2. **Given** a specific named circuit breaker, **When** a user calls `GET /api/v1/circuit-breakers/:name`, **Then** the system returns detailed state including metrics (total failures, total successes, consecutive failures, last failure time, current state)
3. **Given** no circuit breaker exists with the given name, **When** a user calls `GET /api/v1/circuit-breakers/:name`, **Then** the system returns 404 Not Found

---

### User Story 3 - Manual Circuit Reset (Priority: P3)

As an administrator, I need to manually reset a circuit breaker from Open/HalfOpen back to Closed so that I can restore service immediately after confirming an external service has recovered.

**Why this priority**: Manual override is a safety valve for production incidents. It's lower priority than automatic protection because the automatic state machine handles most recovery scenarios, but operators need the ability to force a reset during incident response.

**Independent Test**: Can be tested by opening a circuit, then calling the reset endpoint and verifying the circuit returns to Closed state and resumes normal operation.

**Acceptance Scenarios**:

1. **Given** a circuit breaker in Open or HalfOpen state, **When** an admin with `circuit_breaker:manage` permission calls `POST /api/v1/circuit-breakers/:name/reset`, **Then** the circuit resets to Closed state and all counters are cleared
2. **Given** a circuit breaker in Closed state, **When** an admin calls the reset endpoint, **Then** the circuit remains Closed and counters are reset
3. **Given** a reset operation occurs, **Then** an audit log entry is created recording who triggered the reset, which breaker, and the previous state

---

### User Story 4 - Integration with External HTTP Clients (Priority: P1)

As a developer, I need the circuit breaker to automatically wrap existing outbound HTTP clients (SendGrid, SES, webhook delivery, storage) so that all external service calls are protected without modifying each caller individually.

**Why this priority**: Without integration with actual HTTP clients, the circuit breaker is just infrastructure with no real effect. This must be P1 because the core value depends on actually protecting real outbound calls.

**Independent Test**: Can be tested by configuring circuit breakers for each provider, simulating provider failures, and verifying that the circuit breaker intercepts the calls and protects the system.

**Acceptance Scenarios**:

1. **Given** a circuit breaker named "sendgrid" in Closed state, **When** the email service sends an email via SendGrid, **Then** the request goes through the circuit breaker and succeeds normally
2. **Given** a circuit breaker named "sendgrid" in Open state, **When** the email service attempts to send an email, **Then** the circuit breaker immediately returns an error without making an HTTP request to SendGrid
3. **Given** circuit breakers for "sendgrid", "ses", "s3", and "webhook", **When** each external service is called, **Then** each call goes through its respective circuit breaker

---

### Edge Cases

- What happens when Redis is unavailable? Circuit breaker MUST fail open (allow traffic through) rather than blocking all requests.
- What happens when multiple API instances share state via Redis? State changes MUST be visible across instances within the Redis key TTL.
- What happens if a circuit breaker name doesn't exist when queried? Return 404 for specific name lookups; empty list for list all.
- What happens during half-open when the allowed test request count is exceeded? Additional requests MUST be rejected immediately until the circuit either closes (on success) or re-opens (on failure).
- What happens with concurrent Execute calls in half-open state? Only HalfOpenMax concurrent requests are allowed through; excess requests fail fast.
- What happens when a reset is performed while requests are in-flight? In-flight requests complete normally; new requests use the fresh Closed state.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The circuit breaker MUST implement three states: Closed (normal traffic), Open (all requests fail fast), and HalfOpen (limited test traffic)
- **FR-002**: The circuit breaker MUST open (Closed → Open) when consecutive failures reach a configurable MaxFailures threshold (default: 5)
- **FR-003**: The circuit breaker MUST transition to HalfOpen (Open → HalfOpen) after a configurable timeout elapses (default: 30 seconds)
- **FR-004**: The circuit breaker MUST close (HalfOpen → Closed) when consecutive successes reach a configurable SuccessThreshold (default: 3)
- **FR-005**: The circuit breaker MUST re-open (HalfOpen → Open) immediately when any request fails during half-open testing
- **FR-006**: The circuit breaker MUST limit concurrent requests in HalfOpen state to a configurable HalfOpenMax (default: 3)
- **FR-007**: The circuit breaker MUST persist state in Redis for multi-instance coordination, using the existing cache.Driver interface
- **FR-008**: The circuit breaker MUST fail open (allow traffic) when Redis is unavailable, logging a warning
- **FR-009**: The system MUST provide `GET /api/v1/circuit-breakers` endpoint to list all circuit breaker states (requires `circuit_breaker:view` permission)
- **FR-010**: The system MUST provide `GET /api/v1/circuit-breakers/:name` endpoint to get a specific circuit breaker's state and metrics (requires `circuit_breaker:view` permission)
- **FR-011**: The system MUST provide `POST /api/v1/circuit-breakers/:name/reset` endpoint to reset a circuit breaker to Closed state (requires `circuit_breaker:manage` permission)
- **FR-012**: The circuit breaker MUST integrate via a wrapped HTTP client pattern — `CircuitBreakerHTTPClient` decorates the existing SSRF-safe `http.Client` with circuit breaker logic. Services receive a pre-wrapped client per breaker name (e.g., "sendgrid", "ses", "s3", "webhook"); no call-site changes are needed in existing services beyond injecting the wrapped client
- **FR-013**: The system MUST emit an EventBus event (`circuit_breaker.state_changed`) whenever a circuit breaker transitions state, including the breaker name, previous state, and new state
- **FR-014**: The system MUST log audit events for manual circuit breaker resets, including who triggered the reset, which breaker, and the previous state
- **FR-015**: Circuit breaker names MUST be pre-registered (e.g., "sendgrid", "ses", "s3", "webhook") and not dynamically created via API
- **FR-016**: The circuit breaker MUST use the existing SSRF-safe HTTP client infrastructure for outbound calls
- **FR-017**: The circuit breaker MUST track metrics: total failures, total successes, consecutive failures, consecutive successes, last failure time, last success time, last state change time
- **FR-018**: Permission checks MUST be enforced at the handler level via middleware, NOT at the service level (no enforcer in service)
- **FR-019**: The circuit breaker MUST return a typed sentinel error (`ErrCircuitOpen`) when a request is rejected in Open state, with a `CircuitOpenError` wrapper that carries breaker name and state metadata and properly implements `Unwrap()` to return `ErrCircuitOpen`. This ensures `errors.Is(err, ErrCircuitOpen)` returns true, following the project's established error pattern (e.g., `errors.ErrNotFound`). Callers can also use `errors.As(err, &cerr)` to extract `BreakerName` and `State`.
- **FR-020**: Circuit breaker state keys in Redis MUST use a short TTL (30 seconds by default, matching `CIRCUIT_BREAKER_TIMEOUT`) refreshed on every state read/write. This ensures stale state is never served for longer than the Open→HalfOpen timeout window, enabling natural cross-instance propagation without pub/sub complexity.

### Key Entities

- **CircuitBreaker**: The core state machine managing closed/open/half-open transitions for a named external service. In-memory with Redis state persistence. Key attributes: name, state, failure/success counters, configuration thresholds, timestamps for state changes.
- **CircuitBreakerMetrics**: Observability data for a circuit breaker: total failures, total successes, consecutive counts, last failure/success/state-change timestamps.
- **CircuitBreakerConfig**: Configuration for circuit breaker behavior: MaxFailures, Timeout, HalfOpenMax, SuccessThreshold. Loaded from environment variables with sensible defaults.
- **ErrCircuitOpen**: A sentinel error returned when a request is rejected because the circuit is in Open state. Includes breaker name and state metadata via a `CircuitOpenError` wrapper that properly implements `Unwrap()` to return `ErrCircuitOpen`, ensuring `errors.Is(err, ErrCircuitOpen)` returns true. Callers can also use `errors.As(err, &cerr)` to extract `BreakerName` and `State`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: When an external service fails 5 consecutive times, the circuit breaker opens within 1 second, and subsequent requests fail within 1 millisecond (no outbound network call)
- **SC-002**: After the configured timeout elapses in Open state, the circuit transitions to HalfOpen and allows exactly the configured number of test requests through
- **SC-003**: Operators can view real-time circuit breaker state and metrics via API endpoints, with response times under 100 milliseconds
- **SC-004**: Manual circuit reset completes within 1 second and triggers an audit log entry
- **SC-005**: Circuit breakers across multiple API instances share state via Redis, so a circuit opened on instance A is visible on instance B within the Redis key TTL
- **SC-006**: When Redis is unavailable, circuit breakers fail open and allow traffic through, logging a warning message

## Clarifications

### Session 2026-05-25

- Q: How should the CircuitBreakerService integrate with existing outbound HTTP calls? → A: **Wrapped HTTP client** — Create a `CircuitBreakerHTTPClient` that decorates the existing SSRF-safe `http.Client` with circuit breaker logic. Services receive a pre-wrapped client; no call-site changes needed. Consistent with how the SSRF package wraps HTTP clients via custom Transport.
- Q: What should happen when a request hits an Open circuit breaker? → A: **Typed error** — Define `ErrCircuitOpen` as a sentinel error with breaker name and state metadata. Callers can check `errors.Is(err, ErrCircuitOpen)` for specific handling. Consistent with project's `errors.ErrNotFound` pattern.
- Q: What Redis key TTL strategy should circuit breaker state use? → A: **Short TTL with active refresh** — Redis keys have a 30-second TTL, refreshed on every state read/write. State changes propagate across instances within 30 seconds max. Matches the default Open→HalfOpen timeout.

## Assumptions

- Circuit breaker names are pre-registered at startup (not dynamically created via API). The initial set of breakers wraps SendGrid, SES, S3/MinIO, and webhook delivery.
- Redis is used for state coordination across instances, using the existing `cache.Driver` interface. In-memory fallback for single-instance or when Redis is unavailable.
- No database table is needed — circuit breaker state is ephemeral and Redis-backed. Breakers reset to Closed on application restart.
- The existing `cache.Driver` interface provides sufficient Redis operations (Get, Set, Delete) for state persistence. If additional Redis operations are needed (e.g., TTL management), they will be added to the interface.
- Circuit breaker operates at the HTTP client level via a `CircuitBreakerHTTPClient` decorator that wraps the existing SSRF-safe `http.Client`. Each named breaker (sendgrid, ses, s3, webhook) provides its own wrapped client. Services receive the pre-wrapped client at construction — no call-site changes beyond dependency injection.
- Permission enforcement follows the established pattern: handler-level `RequirePermission` middleware, service does NOT hold an enforcer reference.
- The existing SSRF-safe HTTP client infrastructure is used for all outbound calls. The `CircuitBreakerHTTPClient` decorates the SSRF-safe client, adding circuit breaker logic before the Transport layer. Each service (SendGrid, SES, S3, webhook worker) receives its own named wrapped client.
- EventBus event `circuit_breaker.state_changed` follows the existing EventBus pattern (Go channels, `SetEventBus()` setter injection).