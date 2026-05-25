# Data Model: Circuit Breaker

**Feature**: 026-circuit-breaker | **Date**: 2026-05-25

## Entity Diagram

```
┌─────────────────────────┐
│   CircuitBreakerConfig  │
│  (config, env vars)     │
├─────────────────────────┤
│ MaxFailures: 5          │
│ Timeout: 30s            │
│ HalfOpenMax: 3          │
│ SuccessThreshold: 3    │
│ Names: [sendgrid,ses,   │
│   s3,webhook]           │
│ StateTTLSec: 30        │
└───────────┬─────────────┘
            │ creates
            ▼
┌─────────────────────────┐
│    CircuitBreaker       │       │   CircuitBreakerMetrics   │
│  (in-memory + Redis)    │──has──│   (embedded struct)       │
├─────────────────────────┤       ├──────────────────────────┤
│ name: string            │       │ TotalFailures: int64      │
│ state: State            │       │ TotalSuccesses: int64     │
│ config: Config          │       │ ConsecutiveFailures: int32│
│ metrics: Metrics        │       │ ConsecutiveSuccesses: int32│
│ mu: sync.Mutex          │       │ LastFailureAt: *time.Time │
│ cache: cache.Driver     │       │ LastSuccessAt: *time.Time │
│ eventBus: *EventBus     │       │ LastStateChangeAt: *time.Time│
│ logger: logger.Logger   │       │ HalfOpenRequests: int32   │
└─────────────────────────┘       └──────────────────────────┘
            │
            │ wraps via
            ▼
┌─────────────────────────────┐
│ CircuitBreakerHTTPClient    │
│  (decorates *http.Client)  │
├─────────────────────────────┤
│ inner: *http.Client         │
│ breaker: *CircuitBreaker    │
│ logger: logger.Logger       │
├─────────────────────────────┤
│ Do(req) → breaker.Execute()│
└─────────────────────────────┘

┌─────────────────────────┐
│ CircuitBreakerService   │
│  (service layer)        │
├─────────────────────────┤
│ breakers: map[string]*CB│
│ cache: cache.Driver      │
│ enforcer: *Enforcer     │
│ auditService: AuditSvc  │
│ eventBus: *EventBus     │
│ cfg: Config              │
│ logger: logger.Logger    │
├─────────────────────────┤
│ GetBreaker(name)         │
│ ListBreakers()           │
│ ResetBreaker(name)       │
│ Execute(name, fn)        │
│ NewHTTPClient(name, cfg) │
│ SetEventBus(eb)          │
└─────────────────────────┘

Redis Keys (no DB table):
┌─────────────────────────┐   ┌─────────────────────────┐
│ cb:{name}:state         │   │ cb:{name}:half_open      │
│  TTL: 30s (refreshed)   │   │  TTL: 30s (refreshed)    │
│  Value: JSON (state +   │   │  Value: integer counter  │
│   metrics)              │   │  (IncrBy atomic ops)     │
└─────────────────────────┘   └─────────────────────────┘
```

## Entities

### CircuitBreakerConfig

**File**: `internal/config/circuit_breaker.go`
**Storage**: Environment variables (no DB table)

| Field | Type | Default | Env Var | Description |
|-------|------|---------|---------|-------------|
| MaxFailures | int | 5 | `CIRCUIT_BREAKER_MAX_FAILURES` | Consecutive failures to open circuit |
| Timeout | time.Duration | 30s | `CIRCUIT_BREAKER_TIMEOUT` | Duration before Open→HalfOpen |
| HalfOpenMax | int | 3 | `CIRCUIT_BREAKER_HALF_OPEN_MAX` | Max concurrent requests in HalfOpen |
| SuccessThreshold | int | 3 | `CIRCUIT_BREAKER_SUCCESS_THRESHOLD` | Successes needed to close circuit |
| StateTTLSec | int | 30 | `CIRCUIT_BREAKER_STATE_TTL_SEC` | Redis key TTL in seconds |
| Names | []string | ["sendgrid","ses","s3","webhook"] | `CIRCUIT_BREAKER_NAMES` | Pre-registered breaker names |

### State (enum type)

**File**: `internal/domain/circuit_breaker.go`

```go
type State string

const (
    StateClosed   State = "closed"
    StateOpen     State = "open"
    StateHalfOpen State = "half_open"
)
```

### CircuitBreakerMetrics (embedded struct)

**File**: `internal/domain/circuit_breaker.go`

| Field | Type | Description |
|-------|------|-------------|
| TotalFailures | int64 | Cumulative failure count |
| TotalSuccesses | int64 | Cumulative success count |
| ConsecutiveFailures | int32 | Current consecutive failure streak |
| ConsecutiveSuccesses | int32 | Current consecutive success streak (half-open) |
| LastFailureAt | *time.Time | Timestamp of last failure |
| LastSuccessAt | *time.Time | Timestamp of last success |
| LastStateChangeAt | *time.Time | Timestamp of last state transition |

Note: HalfOpenRequests is tracked in a separate Redis key `cb:{name}:half_open` using atomic `IncrBy`/`DecrBy` — not stored in this struct.

### CircuitBreakerEvent (EventBus payload)

**File**: `internal/domain/circuit_breaker.go`

```go
const (
    CircuitBreakerStateChanged = "circuit_breaker.state_changed"
)

type CircuitBreakerStateChangedPayload struct {
    Name        string `json:"name"`
    PreviousState State `json:"previous_state"`
    NewState      State `json:"new_state"`
    Timestamp    time.Time `json:"timestamp"`
}
```

### ErrCircuitOpen (sentinel error)

**File**: `pkg/errors/errors.go` (addition)

```go
// Sentinel error — enables errors.Is(err, ErrCircuitOpen) checks
var ErrCircuitOpen = NewAppError("CIRCUIT_OPEN", "Circuit breaker is open", 503)

// CircuitOpenError wraps ErrCircuitOpen and adds metadata.
// errors.Is(err, ErrCircuitOpen) returns true.
// errors.As(err, &cerr) extracts BreakerName and State.
type CircuitOpenError struct {
    Err         error  // Always set to ErrCircuitOpen — enables errors.Is()
    BreakerName string
    State       State
}

func (e *CircuitOpenError) Error() string { return e.Err.Error() }
func (e *CircuitOpenError) Unwrap() error  { return e.Err }
```

### CircuitBreakerHTTPClient (decorator)

**File**: `internal/service/circuit_breaker_http_client.go`

```go
type CircuitBreakerHTTPClient struct {
    inner   *http.Client
    breaker *CircuitBreaker
    logger  logger.Logger
}

// Do wraps http.Client.Do with circuit breaker logic.
// If circuit is Open, returns CircuitOpenError (errors.Is(err, ErrCircuitOpen) == true).
// If circuit is HalfOpen and half_open counter >= HalfOpenMax, returns CircuitOpenError.
// Otherwise delegates to inner.Do() and records success/failure.
func (c *CircuitBreakerHTTPClient) Do(req *http.Request) (*http.Response, error)
```

### CircuitBreakerService Methods (detailed signatures)

**File**: `internal/service/circuit_breaker.go`

```go
// Execute wraps an arbitrary function call with circuit breaker logic.
// Used for SDK-based providers (SES, S3) that don't use *http.Client.
// Returns CircuitOpenError if circuit is Open or HalfOpen limit exceeded.
// Returns the fn()'s error if circuit is Closed/HalfOpen and fn fails.
func (s *CircuitBreakerService) Execute(ctx context.Context, name string, fn func() error) error

// NewHTTPClient creates an *http.Client that wraps the SSRF-safe client with circuit breaker logic.
// The returned client's Do() method checks circuit state before delegating to the inner client.
// Used for HTTP-based providers (SendGrid, webhook) that use *http.Client directly.
func (s *CircuitBreakerService) NewHTTPClient(name string, ssrfCfg *ssrf.SSRFConfig) *http.Client

// GetBreaker returns the circuit breaker state and metrics by name.
// Returns ErrNotFound if the breaker name is not pre-registered.
func (s *CircuitBreakerService) GetBreaker(ctx context.Context, name string) (*CircuitBreaker, error)

// ListBreakers returns all pre-registered circuit breakers with current state.
func (s *CircuitBreakerService) ListBreakers(ctx context.Context) ([]*CircuitBreaker, error)

// ResetBreaker resets a circuit breaker to Closed state, clearing all counters.
// Creates an audit log entry and emits a state_changed event.
// actorID is the authenticated user who triggered the reset.
func (s *CircuitBreakerService) ResetBreaker(ctx context.Context, name string, actorID string) (*CircuitBreakerResetResponse, error)

// SetEventBus injects the EventBus for state change notifications.
// Follows the established setter injection pattern.
func (s *CircuitBreakerService) SetEventBus(eb *domain.EventBus)
```

### Response DTOs

**File**: `internal/domain/circuit_breaker.go`

```go
type CircuitBreakerResponse struct {
    Name                  string     `json:"name"`
    State                 string     `json:"state"`
    ConsecutiveFailures   int32      `json:"consecutive_failures"`
    ConsecutiveSuccesses  int32      `json:"consecutive_successes"`
    TotalFailures         int64      `json:"total_failures"`
    TotalSuccesses        int64      `json:"total_successes"`
    LastFailureAt         *time.Time `json:"last_failure_at,omitempty"`
    LastSuccessAt         *time.Time `json:"last_success_at,omitempty"`
    LastStateChangeAt     *time.Time `json:"last_state_change_at,omitempty"`
}

type CircuitBreakerListResponse struct {
    Breakers []CircuitBreakerResponse `json:"breakers"`
}

type CircuitBreakerResetResponse struct {
    Name          string `json:"name"`
    PreviousState string `json:"previous_state"`
    NewState      string `json:"new_state"`
    Message       string `json:"message"`
}
```

## Redis State Structure

**Key 1**: `cb:{name}:state` (e.g., `cb:sendgrid:state`)
**TTL**: 30 seconds (refreshed on every read/write via `Touch()`)
**Value**: JSON-encoded state + metrics (no half_open_requests — that's a separate counter)

```json
{
  "state": "closed",
  "consecutive_failures": 0,
  "consecutive_successes": 0,
  "total_failures": 0,
  "total_successes": 0,
  "last_failure_at": null,
  "last_success_at": null,
  "last_state_change_at": "2026-05-25T10:00:00Z"
}
```

**Key 2**: `cb:{name}:half_open` (e.g., `cb:sendgrid:half_open`)
**TTL**: 30 seconds (refreshed on every increment/decrement via `IncrBy`)
**Value**: Integer counter for current half-open request count
**Operations**:
- Increment: `IncrBy(ctx, "cb:{name}:half_open", 1, ttlSeconds)` when admitting a half-open request
- Decrement: `IncrBy(ctx, "cb:{name}:half_open", -1, ttlSeconds)` when a half-open request completes
- Reset: `Set(ctx, "cb:{name}:half_open", []byte("0"), ttlSeconds)` on state transitions to Open or Closed

**Why separate key?** The half-open counter requires atomic read-modify-write across instances. Storing it in the JSON value would create a race condition where two instances simultaneously read `half_open_requests=2`, both increment, and admit 4 requests exceeding HalfOpenMax=3. The separate key with `IncrBy` (which uses a Lua script for atomicity) prevents this.

## No Database Table

Circuit breaker state is ephemeral and Redis-backed — no SQL migration needed. On application restart, breakers default to Closed state.

## Permissions

Added to `config/permissions.yaml`:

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

Synced via `go run ./cmd/api permission:sync`.