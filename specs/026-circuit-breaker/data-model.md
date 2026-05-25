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
┌─────────────────────────┐       ┌──────────────────────────┐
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
│ SetEventBus(eb)          │
└─────────────────────────┘

Redis Keys (no DB table):
┌─────────────────────────┐
│ cb:{name}:state         │
│  TTL: 30s (refreshed)   │
│  Value: JSON (state +   │
│   metrics)              │
└─────────────────────────┘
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
| HalfOpenRequests | int32 | Active half-open test requests |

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
var ErrCircuitOpen = NewAppError("CIRCUIT_OPEN", "Circuit breaker is open", 503)

type CircuitOpenError struct {
    *AppError
    BreakerName string
    State       State
}
```

### CircuitBreakerHTTPClient (decorator)

**File**: `internal/service/circuit_breaker_http_client.go`

```go
type CircuitBreakerHTTPClient struct {
    inner   *http.Client
    breaker *CircuitBreaker
    logger  logger.Logger
}

func (c *CircuitBreakerHTTPClient) Do(req *http.Request) (*http.Response, error)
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

**Key**: `cb:{name}:state` (e.g., `cb:sendgrid:state`)
**TTL**: 30 seconds (refreshed on every read/write via `Touch()`)
**Value**: JSON-encoded state + metrics

```json
{
  "state": "closed",
  "consecutive_failures": 0,
  "consecutive_successes": 0,
  "total_failures": 0,
  "total_successes": 0,
  "last_failure_at": null,
  "last_success_at": null,
  "last_state_change_at": "2026-05-25T10:00:00Z",
  "half_open_requests": 0
}
```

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