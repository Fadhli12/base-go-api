# Data Model: Enhanced Health Checks (028)

**Date**: 2026-07-06
**Status**: Complete

---

## Overview

This feature has **no database entities** — no migrations, no GORM models, no repositories. All health state is computed on-demand from live infrastructure probes. This section documents the in-memory data structures passed between service and handler layers.

---

## In-Memory Entities

### ComponentCheckResult

Result of probing a single backend component.

```go
type ComponentStatus string

const (
    StatusOk            ComponentStatus = "ok"
    StatusDegraded      ComponentStatus = "degraded"
    StatusUnhealthy     ComponentStatus = "unhealthy"
    StatusNotConfigured ComponentStatus = "not_configured"
    StatusUnknown       ComponentStatus = "unknown"
)

type ComponentCheckResult struct {
    Name      string          `json:"name"`
    Status    ComponentStatus `json:"status"`
    LatencyMs int64           `json:"latency_ms"`
    Error     string          `json:"error,omitempty"`         // sanitized
    Metadata  map[string]any  `json:"metadata,omitempty"`      // e.g., queue_depth for workers
}
```

**Validation rules**:
- `Name` must be non-empty
- `Status` must be one of the 5 defined constants
- `LatencyMs` must be ≥ 0; 0 for `not_configured` and `unknown`
- `Error` must be empty when `Status` is `ok` or `not_configured`
- `Error` must be sanitized (no connection strings, no credentials)

**State transitions**: N/A — each check is stateless and computed fresh on every request.

---

### DetailedHealthReport

Aggregate report returned by the detailed endpoint.

```go
type DetailedHealthReport struct {
    Status     ComponentStatus                `json:"status"`
    Timestamp  string                         `json:"timestamp"`       // RFC3339 UTC
    Components map[string]ComponentCheckResult `json:"components"`
    Version    string                         `json:"version,omitempty"`  // build info, optional
}
```

**Aggregation logic** (`aggregate(results)`):
1. If ANY component is `unhealthy` → overall `unhealthy`
2. Else if ANY component is `degraded` → overall `degraded`
3. Else if ALL components are `ok` or `not_configured` → overall `ok`
4. Else (some `unknown`, none unhealthy/degraded) → overall `degraded`

**Validation rules**:
- `Status` must be one of `ok`, `degraded`, `unhealthy` (never `not_configured` or `unknown` at the aggregate level)
- `Timestamp` must be RFC3339-formatted UTC
- `Components` must contain at least 5 entries: `database`, `cache`, `storage`, `email`, `workers`

---

### HealthConfig

Operator-tunable configuration (loaded from env vars via Viper).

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

**Validation rules**:
- `OverallTimeout` must be > `ComponentTimeout`
- All thresholds must be > 0
- All durations must be ≤ 30s (sanity bound)

---

## WorkerHealth Interface

Interface that each background worker implements to expose liveness.

```go
type WorkerHealth interface {
    Name() string
    IsAlive() bool
    LastProcessedAt() time.Time
    QueueDepth() (int64, error) // return ErrNotSupported if N/A
}

var ErrNotSupported = errors.New("worker does not support queue depth metrics")
```

**Implementations** (6 workers):
| Worker | File | QueueDepth Source |
|--------|------|-------------------|
| WebhookWorker | `webhook_worker.go` | `Metrics()["queue_depth"]` |
| EmailWorker | `email_worker.go` | `GetMetrics()["queue_depth"]` |
| ExportWorker | `export_worker.go` | `Metrics()["queue_depth"]` |
| ImportWorker | `import_worker.go` | `Metrics()["queue_depth"]` |
| AggregationWorker | `aggregation_worker.go` | `ErrNotSupported` |
| JobWorker | `job_worker.go` | `JobRepository.CountPending(ctx)` |

---

## EmailProvider Interface Extension

```go
type EmailProvider interface {
    Send(ctx context.Context, email *EmailMessage) (messageID string, err error)
    Name() string
    HealthCheck(ctx context.Context) error  // NEW
}

var ErrNotConfigured = errors.New("email provider not configured")
```

**Implementations**:
| Provider | HealthCheck | File |
|----------|-------------|------|
| SMTP | TCP connect + 220 greeting + QUIT | `email_smtp_provider.go` |
| SendGrid | GET `/v3/user/account` | `email_sendgrid_provider.go` |
| SES | `GetSendQuota` API call | `email_ses_provider.go` |
| Mock/none | Return `ErrNotConfigured` | inline in service |

---

## Entity Relationships

```text
DetailedHealthConfig (config)
        │
        ▼
DetailedHealthService
        │
        ├── *gorm.DB ──────────────► ComponentCheckResult{database}
        ├── *redis.Client ─────────► ComponentCheckResult{cache}
        ├── storage.Driver ────────► ComponentCheckResult{storage}
        ├── EmailProvider ─────────► ComponentCheckResult{email}
        └── []WorkerHealth ────────► ComponentCheckResult{workers}
                    │
                    ▼
            DetailedHealthReport
                    │
                    ▼
            HTTP Response (envelope)
```

---

## No Database Migrations

This feature requires **zero migrations**. All state is ephemeral, computed from live probes. No tables, no schema changes, no seed data.

The only persistent artifact is the `health:view` permission entry in `config/permissions.yaml`, which is upserted by the existing `permission:sync` CLI command.

---

## No Domain Entities in internal/domain/

This feature does not add any files to `internal/domain/`. All data structures live in `internal/service/detailed_health.go` (service layer) and are not persisted.