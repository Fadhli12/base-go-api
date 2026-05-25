# Research: Circuit Breaker

**Feature**: 026-circuit-breaker | **Date**: 2026-05-25

## Research Findings

### R1: cache.Driver Interface — TTL Refresh Extension Needed

**Decision**: Add `Touch(ctx, key, ttlSeconds) error` method to `cache.Driver`

**Rationale**: Circuit breaker state keys need TTL refresh on every read/write without mutating the stored value. Existing `IncrBy` only sets TTL when creating a new key (not on subsequent access). A `Touch` method provides atomic TTL refresh, essential for:
- Refreshing state TTL on every state check (Closed circuit stays fresh)
- Resetting TTL on write operations (state transitions)
- Natural cross-instance propagation via TTL expiry

**Alternatives Considered**:
- `Set(ctx, key, existingValue, ttl)` — Requires reading value first, race condition risk
- `IncrBy(ctx, key, 0, ttl)` — Doesn't refresh TTL on existing keys in Redis Lua script (conditional EXPIRE only on new keys)
- Plain re-`Set` on every access — Works but requires Get+Set roundtrip, not atomic

**Implementation**: Add `Touch` to `cache.go` interface, implement in `redis.go` (PEXPIRE), `memory.go` (update expiresAt), `noop.go` (return nil).

### R2: SSRF-Safe HTTP Client Decoration Pattern

**Decision**: `CircuitBreakerHTTPClient` wraps `*http.Client` returned by `ssrf.NewClient()`

**Rationale**: All HTTP-based outbound services (SendGrid, webhook worker) follow the same pattern:
1. Constructor receives `*ssrf.SSRFConfig`
2. Calls `ssrf.NewClient(ssrfCfg, logger)` to get `*http.Client`
3. Stores as `httpClient` field
4. Has `SetHTTPClient(*http.Client)` setter for testing

The `CircuitBreakerHTTPClient` struct embeds `*http.Client` and overrides `Do()` to add circuit breaker logic before delegating to the inner client. Services receive the wrapped client via `SetHTTPClient()` — no constructor changes needed.

**Important Discovery**: SES provider uses AWS SDK v2 directly (`ses.NewFromConfig()`), NOT `*http.Client`. For SES, the circuit breaker wraps at the provider interface level, not HTTP transport level. Similarly, S3/MinIO storage likely uses its own SDK.

**Resolution**: The 4 breaker names map to:
- `sendgrid`: Wraps `*http.Client` (HTTP transport level)
- `ses`: Wraps at `EmailProvider.Send()` call level (provider interface level)
- `s3`: Wraps at storage driver call level (provider interface level)
- `webhook`: Wraps `*http.Client` (HTTP transport level)

Two breaker implementations:
1. `CircuitBreakerHTTPClient` — for HTTP-based providers (SendGrid, webhook)
2. `CircuitBreakerService.Execute()` — for SDK-based providers (SES, S3) that wrap at the call level

**Alternatives Considered**:
- Force all providers through HTTP client — Rejected: AWS SDK doesn't expose http.Client easily, and has its own retry logic
- Don't circuit-break SES/S3 — Rejected: Spec explicitly lists 4 breakers including ses and s3

### R3: EventBus Integration Pattern

**Decision**: Follow the established `SetEventBus()` + `SubscribeToEventBus()` pattern

**Rationale**: All services that emit events use:
1. `eventBus *domain.EventBus` field
2. `SetEventBus(eventBus)` setter for DI
3. `SubscribeToEventBus(eventBus)` with 256-buffer channel bridge
4. Background goroutine calling `handleEvent()`

Circuit breaker will:
- Store `eventBus *domain.EventBus`
- Call `eventBus.Publish(domain.WebhookEvent{Type: "circuit_breaker.state_changed", Payload: ...})` on state transitions
- NOT subscribe to other events (circuit breaker only emits, doesn't consume)

**Note**: Despite the `WebhookEvent` naming, this struct is the generic event container for all EventBus events. The `Type` field distinguishes event types.

**Alternatives Considered**:
- Create a separate `CircuitBreakerEvent` struct — Rejected: Goes against established pattern; would require EventBus changes
- Don't use EventBus — Rejected: Violates constitution Principle IX

### R4: Error Pattern — ErrCircuitOpen Sentinel

**Decision**: Add `ErrCircuitOpen` as a sentinel error in `pkg/errors/errors.go`

**Rationale**: Follows established `NewAppError` pattern:
```go
var ErrCircuitOpen = NewAppError("CIRCUIT_OPEN", "Circuit breaker is open", 503)
```

This enables callers to check `errors.Is(err, errors.ErrCircuitOpen)` for specific handling. HTTP 503 Service Unavailable maps correctly to "service temporarily unavailable due to circuit breaker."

The error also carries metadata (breaker name, state) via a wrapper type:
```go
type CircuitOpenError struct {
    *AppError
    BreakerName string
    State       State
}
```

**Alternatives Considered**:
- Generic `errors.New("circuit open")` — Rejected: No type safety, can't distinguish from other errors
- `echo.NewHTTPError(503, ...)` — Rejected: Leaky abstraction, couples domain to HTTP layer
- Just `AppError` without metadata — Rejected: Callers need breaker name for logging/handling

### R5: Permission and Route Registration Pattern

**Decision**: Add 2 permissions to `config/permissions.yaml`, follow idempotency_handler route pattern

**Permissions**:
```yaml
- name: "circuit_breaker:view"
  description: "View circuit breaker status and metrics"
  resource: "circuit_breaker"
  action: "view"
- name: "circuit_breaker:manage"
  description: "Manage circuit breakers (reset)"
  resource: "circuit_breaker"
  action: "manage"
```

**Route Registration**: Follow RateLimitPlanHandler pattern:
- View group: `JWT` + `RequirePermission(enforcer, "circuit_breaker", "view")` for GET endpoints
- Manage group: `JWT` + `RequirePermission(enforcer, "circuit_breaker", "manage")` for POST /reset endpoint

**Alternatives Considered**:
- Single permission — Rejected: Violates principle of least privilege (viewers shouldn't be able to reset)
- Service-level permission checks — Rejected: Constitution Principle II says permissions at handler level

### R6: Redis Key Structure for Circuit Breaker State

**Decision**: Use structured JSON values with 30-second TTL, refreshed on every access

**Redis Key Pattern**: `cb:{name}:state` — e.g., `cb:sendgrid:state`, `cb:webhook:state`

**Value Format** (JSON):
```json
{
  "state": "closed",
  "consecutive_failures": 0,
  "consecutive_successes": 0,
  "total_failures": 42,
  "total_successes": 100,
  "last_failure_at": null,
  "last_success_at": "2026-05-25T10:30:00Z",
  "last_state_change_at": "2026-05-25T10:25:00Z",
  "half_open_requests": 0
}
```

**TTL Strategy**: 30 seconds (matches `CIRCUIT_BREAKER_TIMEOUT` default), refreshed via `Touch()` on every Get and Set operation. This means:
- Active breakers stay fresh in Redis (every request touches the key)
- Stale state expires naturally within 30 seconds
- Cross-instance propagation happens within the TTL window
- On restart, breakers default to Closed (no state in Redis = fresh start)

**Alternatives Considered**:
- Separate keys per metric (e.g., `cb:sendgrid:failures`, `cb:sendgrid:state`) — Rejected: Multi-key operations need transactions, added complexity
- Hash (HSET) — Rejected: cache.Driver doesn't support hash operations
- Long TTL + pub/sub invalidation — Rejected: Spec clarification Q3 chose short TTL with active refresh

### R7: State Machine Implementation

**Decision**: In-memory state with Redis persistence, goroutine-safe via sync.Mutex

**Rationale**: Following the spec (ephemeral, Redis-backed), the circuit breaker maintains in-memory state for fast reads and writes state to Redis for multi-instance coordination. Each state transition:
1. Updates in-memory state (protected by mutex)
2. Persists to Redis with 30s TTL
3. Emits EventBus event if state actually changed
4. Refreshes Redis TTL via `Touch()`

On startup, breakers start in Closed state. If Redis has existing state, it's loaded. If state has expired (>30s stale), start fresh in Closed.

**State Transitions**:
```
Closed  → [failures >= MaxFailures]        → Open
Open    → [timeout elapsed]                → HalfOpen
HalfOpen → [successes >= SuccessThreshold]  → Closed
HalfOpen → [any failure]                   → Open
HalfOpen → [half_open_requests >= HalfOpenMax] → reject (not state change)
```

**Concurrency**: `sync.Mutex` protects in-memory state. Redis state is atomic via GET+SET operations (single-key, no transactions needed).