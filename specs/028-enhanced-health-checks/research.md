# Research: Enhanced Health Checks (028)

**Date**: 2026-07-06
**Status**: Complete — all unknowns resolved

---

## R-001: Worker Liveness Signal Strategy

**Decision**: Define a `WorkerHealth` interface in `internal/service/worker_health.go`. Each existing worker implements it via `atomic.Bool` running flag + `lastProcessedAt` atomic timestamp.

**Interface**:
```go
type WorkerHealth interface {
    Name() string
    IsAlive() bool
    LastProcessedAt() time.Time
    QueueDepth() (int64, error) // optional, return ErrNotSupported if N/A
}

type WorkerStatus string
const (
    WorkerStatusOk        WorkerStatus = "ok"
    WorkerStatusDegraded  WorkerStatus = "degraded"
    WorkerStatusUnhealthy WorkerStatus = "unhealthy"
    WorkerStatusUnknown   WorkerStatus = "unknown"
)
```

**Liveness logic**:
- `IsAlive()` returns `true` if `atomic.Bool` running flag is `true`
- `degraded` if `IsAlive()` AND `time.Since(LastProcessedAt) > workerStaleThreshold` (default 60s)
- `unhealthy` if NOT `IsAlive()`
- `unknown` if worker not registered (boot time)

**Queue depth**:
- `WebhookWorker` → use existing `Metrics()["queue_depth"]` (already exposed)
- `EmailWorker` → use existing `GetMetrics()["queue_depth"]`
- `ExportWorker`/`ImportWorker` → use existing `Metrics()["queue_depth"]`
- `AggregationWorker` → `ErrNotSupported` (no queue, runs on ticker)
- `JobWorker` → query `JobRepository.CountPending(ctx)` (already exists)

**Rationale**: Avoids race conditions (atomic ops), distinguishes "running but stuck" from "stopped", uses existing metrics methods where available. No new DB tables.

**Alternatives considered**:
1. ❌ Per-worker goroutine that pings a channel — adds goroutine overhead, complex
2. ❌ Heartbeat file/Redis key per worker — external state, more failure modes
3. ✅ Atomic bool + last-processed timestamp — simplest, race-free, matches existing patterns

---

## R-002: Concurrent Component Check Execution

**Decision**: Use `golang.org/x/sync/errgroup` with `SetLimit(len(checks))` to run all component checks concurrently. Each check gets its own `context.WithTimeout(parentCtx, componentTimeout)`. Parent context has overall timeout.

**Pattern**:
```go
func (s *DetailedHealthService) Check(ctx context.Context) (*DetailedHealthReport, error) {
    overallCtx, cancel := context.WithTimeout(ctx, s.cfg.OverallTimeout)
    defer cancel()

    g, gctx := errgroup.WithContext(overallCtx)
    g.SetLimit(len(s.checks))

    results := make(map[string]ComponentCheckResult)
    var mu sync.Mutex

    for _, check := range s.checks {
        check := check
        g.Go(func() error {
            checkCtx, cancel := context.WithTimeout(gctx, s.cfg.ComponentTimeout)
            defer cancel()
            result := s.runCheckSafe(checkCtx, check) // panic recovery inside
            mu.Lock()
            results[check.Name()] = result
            mu.Unlock()
            return nil // never return error; record in result
        })
    }
    _ = g.Wait() // errors are recorded per-check, not propagated
    return s.aggregate(results), nil
}
```

**Rationale**: `errgroup` with `SetLimit` bounds concurrency to the number of checks (no goroutine explosion). Per-check timeout prevents one slow component from blocking others. Overall timeout bounds total response. Returning `nil` from each goroutine ensures all checks complete even if one fails.

**Alternatives considered**:
1. ❌ Sequential execution — total time = sum of all check times, violates SC-001
2. ❌ Plain `sync.WaitGroup` — no context propagation, no error propagation
3. ❌ Channel-based fan-out — more code, no benefit over errgroup

---

## R-003: Error Message Sanitization

**Decision**: Implement `sanitizeErrorMessage(err error) string` that classifies errors into safe categories by inspecting error type and sanitized substring matching (no raw `err.Error()` ever returned).

**Classification logic**:
```go
func sanitizeErrorMessage(err error) string {
    if err == nil { return "" }
    msg := err.Error()
    lower := strings.ToLower(msg)

    // Strip anything that looks like a connection string or credentials
    // before classification

    switch {
    case errors.Is(err, context.DeadlineExceeded):
        return "timeout"
    case errors.Is(err, context.Canceled):
        return "cancelled"
    case strings.Contains(lower, "connection refused"):
        return "connection refused"
    case strings.Contains(lower, "no such host"):
        return "unreachable"
    case strings.Contains(lower, "i/o timeout"):
        return "timeout"
    case strings.Contains(lower, "authentication") || strings.Contains(lower, "auth"):
        return "authentication failed"
    case strings.Contains(lower, "permission denied"):
        return "permission denied"
    case strings.Contains(lower, "tls") || strings.Contains(lower, "certificate"):
        return "tls error"
    default:
        return "unreachable"
    }
}
```

**Test**: Unit test with input `"dial tcp: connection refused postgres://admin:hunter2@10.0.0.1:5432/db"` → output must be `"connection refused"`. Assert output does NOT contain `admin`, `hunter2`, `10.0.0.1`, `5432`, or `postgres://`.

**Rationale**: Never trust raw error messages from external systems. Classification gives operators enough info to diagnose without exposing secrets.

**Alternatives considered**:
1. ❌ Regex-stripping passwords from `err.Error()` — fragile, misses edge cases
2. ❌ Returning `err.Error()` with a warning — violates FR-011, leaks secrets

---

## R-004: EmailProvider HealthCheck Interface Extension

**Decision**: Add `HealthCheck(ctx context.Context) error` to the `EmailProvider` interface. Each implementation provides a lightweight, non-sending check.

**Per-provider implementation**:
| Provider | HealthCheck Implementation | Cost |
|----------|---------------------------|------|
| SMTP | Open TCP connection, read 220 greeting, send QUIT | ~100ms |
| SendGrid | GET `https://api.sendgrid.com/v3/user/account` with Bearer API key | ~200ms |
| SES | Call `GetSendQuota` API via AWS SDK | ~200ms |
| Mock/none | Return `ErrNotConfigured` sentinel | 0ms |

**Justification for interface modification**: Health checks are a legitimate interface concern for any external service provider. This is not scope creep — it's completing the provider contract. The 4 implementations (smtp, sendgrid, ses, mock) each get a small, well-defined method.

**Alternatives considered**:
1. ❌ Send a test email to a sink address — wastes quota, pollutes logs, costs money
2. ❌ Hardcode provider name checks in the health service — violates open/closed
3. ❌ Skip email health check entirely — violates FR-003 and FR-008

---

## R-005: Storage Driver Soft Check

**Decision**: Use `storage.Exists(ctx, ".health-check-probe")` as a soft connectivity check. Do NOT modify the `storage.Driver` interface.

**Behavior**:
- S3/MinIO: `HeadObject` call validates credentials + bucket reachability
- Local: `os.Stat(basePath)` validates disk accessibility
- Returns `false, nil` (ok, not exists) → component `ok`
- Returns `false, err` → component `unhealthy` with sanitized error
- Returns `true, nil` (file happens to exist) → component `ok`

**Rationale**: `Exists()` is already on the interface. It validates connectivity and auth without writing anything. Adding a `Ping()` method would require modifying 3 implementations (scope creep per Metis HIGH-06).

**Alternatives considered**:
1. ❌ Add `Ping()` to `storage.Driver` — scope creep, modifies 3 files
2. ❌ Call `Store()` with a probe file — creates garbage, write-amplification
3. ❌ Skip storage check — violates FR-003

---

## R-006: Redis Check via Direct *redis.Client Injection

**Decision**: Inject `*redis.Client` directly into `DetailedHealthService`, same as existing `HealthHandler`. Do NOT add `Ping()` to `cache.Driver` interface.

**Rationale**: Matches the existing pattern in `internal/http/handler/health.go:30`. Latency measurement requires raw client access. The cache.Driver abstraction is for Get/Set operations, not infrastructure health. Adding Ping() would touch 4 files (cache.go, redis.go, memory.go, noop.go) for no architectural benefit.

**Alternatives considered**:
1. ❌ Add `Ping()` to `cache.Driver` — touches 4 files, no benefit over direct injection
2. ❌ Cast `cache.Driver` to `*redis.Client` — breaks abstraction, fails for memory/noop

---

## R-007: Permission Model

**Decision**: Single permission `health:view` (resource: `health`, action: `view`). Enforced via `middleware.RequirePermission(enforcer, "health", "view")` on the route group. No `health:manage` — this is a read-only endpoint.

**Permission manifest entry** in `config/permissions.yaml`:
```yaml
- resource: health
  action: view
  description: View detailed component health status
```

**Role assignment**: Assign `health:view` to `admin` and `super_admin` roles in the seed script.

**Rationale**: "Admin-only" (FR-005) is achieved operationally by assigning the permission only to admin roles. The Casbin model is permission-based, not role-based — adding a "is_admin" check would violate the project's RBAC principles.

**Alternatives considered**:
1. ❌ Hardcoded admin role check in handler — violates RBAC principles
2. ❌ Separate `health:manage` permission — feature is read-only, no management

---

## R-008: Audit Logging for GET Endpoint

**Decision**: Call `auditService.LogAction()` directly in the handler, not via `Audit` middleware. The `Audit` middleware's `DefaultAuditSkipper()` skips GET requests, so applying it would be a no-op.

**Handler pattern** (follows `internal/http/handler/circuit_breaker.go` Reset method):
```go
func (h *DetailedHealthHandler) Detailed(c echo.Context) error {
    // ... run checks ...
    report := ... // DetailedHealthReport

    // Audit log (async, non-blocking)
    userID, _ := middleware.GetUserID(c)
    _ = h.auditService.LogAction(c.Request().Context(), &domain.AuditLog{
        ActorID:     userID,
        Action:      "view",
        ResourceType: "health",
        ResourceID:  "system",
        After:       map[string]interface{}{"status": report.Status},
        IPAddress:   c.RealIP(),
        UserAgent:   c.Request().UserAgent(),
    })

    // Response
    if report.Status == StatusUnhealthy {
        return c.JSON(http.StatusServiceUnavailable,
            response.ErrorWithContext(c, "UNHEALTHY", "One or more components are unhealthy"))
    }
    return c.JSON(http.StatusOK, response.SuccessWithContext(c, report))
}
```

**Rationale**: Direct call is the established pattern for GET endpoints that need audit (e.g., `CircuitBreakerHandler.Reset`). Keeps audit payload small (overall status string only, not full component map).

**Alternatives considered**:
1. ❌ Apply `Audit` middleware to route — skipped by DefaultAuditSkipper for GET
2. ❌ Skip audit entirely — violates FR-012

---

## R-009: Configuration Structure

**Decision**: `DetailedHealthConfig` in `internal/config/health.go` following the `circuit_breaker.go` pattern. Env var prefix `DETAILED_HEALTH_`.

**Structure**:
```go
type DetailedHealthConfig struct {
    Enabled                  bool          `mapstructure:"enabled"`
    OverallTimeout           time.Duration `mapstructure:"overall_timeout"`
    ComponentTimeout         time.Duration `mapstructure:"component_timeout"`
    DBDegradedThreshold      time.Duration `mapstructure:"db_degraded_threshold"`
    CacheDegradedThreshold   time.Duration `mapstructure:"cache_degraded_threshold"`
    StorageDegradedThreshold time.Duration `mapstructure:"storage_degraded_threshold"`
    EmailDegradedThreshold   time.Duration `mapstructure:"email_degraded_threshold"`
    WorkerStaleThreshold     time.Duration `mapstructure:"worker_stale_threshold"`
}
```

**Defaults**:
| Field | Default | Env Var |
|-------|---------|---------|
| Enabled | true | `DETAILED_HEALTH_ENABLED` |
| OverallTimeout | 5s | `DETAILED_HEALTH_OVERALL_TIMEOUT` |
| ComponentTimeout | 2s | `DETAILED_HEALTH_COMPONENT_TIMEOUT` |
| DBDegradedThreshold | 200ms | `DETAILED_HEALTH_DB_DEGRADED_THRESHOLD` |
| CacheDegradedThreshold | 100ms | `DETAILED_HEALTH_CACHE_DEGRADED_THRESHOLD` |
| StorageDegradedThreshold | 500ms | `DETAILED_HEALTH_STORAGE_DEGRADED_THRESHOLD` |
| EmailDegradedThreshold | 1s | `DETAILED_HEALTH_EMAIL_DEGRADED_THRESHOLD` |
| WorkerStaleThreshold | 60s | `DETAILED_HEALTH_WORKER_STALE_THRESHOLD` |

**Alternatives considered**:
1. ❌ Per-check timeout in a map — over-engineered for 5 components
2. ❌ No config, all hardcoded — violates FR-009 and SC-006

---

## R-010: HTTP Status Code Mapping

**Decision**:
- Overall `ok` → HTTP 200
- Overall `degraded` → HTTP 200 (degraded is still functional)
- Overall `unhealthy` → HTTP 503

**Rationale**: Monitoring tools (Prometheus, Datadog) treat non-200 as failure. `degraded` is not a failure — it's a warning. Returning 200 for degraded lets alerting distinguish "system is up but slow" from "system is down". The response body's `status` field carries the granular state.

**Alternatives considered**:
1. ❌ 200 for ok, 429 for degraded, 503 for unhealthy — 429 is for rate limiting, not health
2. ❌ 200 for ok, 503 for both degraded and unhealthy — loses the "up but degraded" signal

---

## Summary

All 10 research items resolved. No NEEDS CLARIFICATION markers remain. Plan can proceed to Phase 1 design.