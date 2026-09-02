# Go API Base - Agent Instructions

**Generated:** 2026-05-26 | **Commit:** HEAD | **Branch:** 027-opentelemetry

---

<!-- SPECKIT START -->
For additional context about technologies to be used, project structure,
shell commands, and other important information, read the current plan
at specs/029-inbound-webhooks/plan.md
<!-- SPECKIT END -->

---

## OVERVIEW

Production-ready Go REST API with RBAC (Casbin), JWT, and permission management. Echo v4 + GORM. Uses SQL migrations (NOT AutoMigrate), soft deletes, and testcontainers for integration tests.

## WHERE TO LOOK

| Task | Location | Notes |
|------|----------|-------|
| Entry points | `cmd/api/main.go` | Cobra CLI: serve, migrate, seed, permission:sync |
| HTTP handlers | `internal/http/handler/` | Echo handlers, request validation |
| Business logic | `internal/service/` | Domain services, permission checks |
| Data layer | `internal/repository/` | GORM repositories, soft delete scopes |
| Permission system | `internal/permission/` | Casbin enforcer, Redis cache, pub/sub |
| Domain entities | `internal/domain/` | GORM models with UUID, soft delete |
| Example feature | `internal/module/invoice/` | Domain module pattern, scope checks |
| Migrations | `migrations/*.sql` | golang-migrate UP/DOWN files |
| Integration tests | `tests/integration/` | testcontainers-go suite |
| **Logging system** | **`internal/logger/`** | **Structured logging with slog, context propagation, multiple writers** |
| **Logging middleware** | **`internal/http/middleware/structured_logging.go`** | **Request/response logging, automatic context extraction** |
| **Webhook system** | **`internal/service/webhook*.go`** | **CRUD, worker, queue, rate limiter, signing, event dispatch** |
| **Webhook handler** | **`internal/http/handler/webhook.go`** | **8 endpoints: CRUD + delivery tracking + replay** |
| **Webhook domain** | **`internal/domain/webhook.go`, `webhook_events.go`** | **Entities, DTOs, EventBus with Go channels** |
| **Webhook migrations** | **`migrations/000010_webhooks*.sql`** | **Webhooks and webhook_deliveries tables** |
| **SendGrid provider** | **`internal/service/email_sendgrid_provider.go`** | **SendGrid email integration** |
| **SES provider** | **`internal/service/email_ses_provider.go`** | **AWS SES email integration** |
| **Activity feed system** | **`internal/service/activity*.go`** | **CRUD, read tracking, follow, reaper, event dispatch** |
| **Activity handler** | **`internal/http/handler/activity.go`** | **8 endpoints: list, count-unread, mark-all-read, mark-read, follow, unfollow, list-follows, delete** |
| **Activity domain** | **`internal/domain/activity.go`, `activity_events.go`** | **Entities, DTOs, ActionType mapping from EventBus events** |
| **Activity migrations** | **`migrations/000023_create_activities*.sql`** | **Activities, activity_reads, activity_follows tables** |
| **Analytics dashboard** | **`internal/service/analytics.go`, `aggregation_worker.go`, `analytics_reaper.go`** | **Dashboard, metrics, preferences, event ingestion, aggregation** |
| **Analytics handler** | **`internal/http/handler/analytics.go`** | **5 endpoints: dashboard, metrics, get-prefs, update-prefs, trigger-aggregate** |
| **Analytics domain** | **`internal/domain/metric_event.go`, `dashboard_metric.go`, `dashboard_preference.go`, `analytics_events.go`** | **Entities, DTOs, AnalyticsMapping registry** |
| **Analytics config** | **`internal/config/analytics.go`** | **AnalyticsConfig: retention, aggregation interval, reaper interval** |
| **Analytics migrations** | **`migrations/000025_create_analytics*.sql`** | **metric_events, dashboard_metrics, dashboard_preferences tables** |
| **SSRF protection** | **`internal/ssrf/`** | **Validator, Transport, Config — two-layer SSRF defense** |
| **SSRF config** | **`internal/config/ssrf.go`** | **SSRFConfig env var mapping with defaults** |
| **SSRF integration** | **`internal/service/webhook_worker.go`, `webhook.go`, `email_sendgrid_provider.go`** | **SSRF-safe HTTP clients for outbound requests** |
| **SSRF tests** | **`internal/ssrf/validator_test.go`, `transport_test.go`, `config_test.go`** | **1262 lines of tests (531 + 422 + 309)** |
| **Idempotency keys** | **`internal/service/idempotency.go`** | **IdempotencyService: CRUD + embedded reaper** |
| **Idempotency middleware** | **`internal/http/middleware/idempotency.go`** | **Request/response capture, Redis-first guard, header replay** |
| **Idempotency handler** | **`internal/http/handler/idempotency.go`** | **5 endpoints: list, get, delete, cleanup + audit logging** |
| **Idempotency domain** | **`internal/domain/idempotency.go`** | **IdempotencyKey entity, DTOs, status constants** |
| **Idempotency config** | **`internal/config/idempotency.go`** | **IdempotencyConfig: TTL, reaper, key validation** |
| **Idempotency migrations** | **`migrations/000027_create_idempotency_keys*.sql`** | **idempotency_keys table** |
| **API versioning config** | **`internal/config/versioning.go`** | **VersioningConfig: IsDeprecated(), GetDeprecatedAt() helpers** |
| **API versioning middleware** | **`internal/http/middleware/api_version.go`** | **APIVersion middleware + GetAPIVersion() helper** |
| **Deprecation headers** | **`internal/http/middleware/api_version_deprecation.go`** | **RFC 8594 Deprecation, Sunset, Link headers** |
| **Sunset enforcement** | **`internal/http/middleware/api_version_sunset.go`** | **410 Gone after sunset date** |
| **Versioning envelope** | **`internal/http/response/envelope.go`** | **Meta.APIVersion field + GetAPIVersionFromContext()** |
| **Rate limit plan domain** | **`internal/domain/rate_limit_plan.go`** | **Entity, DTOs, IsUnlimited, event constants** |
| **Rate limit plan service** | **`internal/service/rate_limit_plan.go`** | **CRUD + cache-backed GetPlanByID/GetPlanByOrgID + GetUsageByOrgID + EventBus + audit** |
| **Rate limit plan handler** | **`internal/http/handler/rate_limit_plan.go`** | **6 endpoints: CRUD + usage** |
| **Rate limit plan middleware** | **`internal/http/middleware/plan_aware_rate_limit.go`** | **Per-org plan-based rate limiting** |
| **Rate limit global update** | **`internal/http/middleware/rate_limit.go`** | **AuthenticatedSkipper: skip rate limit for authed routes** |
| **Rate limit plan config** | **`internal/config/rate_limit_plan.go`** | **RateLimitPlanConfig with defaults** |
| **Rate limit plan migrations** | **`migrations/000029_create_rate_limit_plans*.sql`, `migrations/000030_add_rate_limit_plan_to_organizations*.sql`** | **Plans table + seeded plans + org FK** |
| **GDPR data export domain** | **`internal/domain/data_export_request.go`, `export_job.go`** | **DTOs, event constants, ExportCancelled status, DataExportEvent.ToWebhookEvent()** |
| **GDPR data export service** | **`internal/service/gdpr_data_export.go`** | **RequestExport, GetExport, ListExports, DownloadExport, CancelExport, ListAllExports, TriggerCleanup, StartReaper** |
| **GDPR data export handler** | **`internal/http/handler/gdpr_data_export.go`** | **7 endpoints: request, list, get, download, cancel, admin-list, admin-cleanup** |
| **GDPR data export request** | **`internal/http/request/gdpr_data_export.go`** | **DataExportRequestDTO, ListDataExportsQuery with validation** |
| **GDPR data export config** | **`internal/config/gdpr_data_export.go`** | **GDPRDataExportConfig with env var defaults** |
| **GDPR data export repo** | **`internal/repository/data_export_request.go`** | **GDPRDataExportRepository interface + GORM impl** |
| **GDPR JSON encoder** | **`internal/service/format_gdpr_json.go`** | **GDPRJSONEncoder, LimitWriter (100MB)** |
| **GDPR data export migrations** | **`migrations/000031_gdpr_data_export*.sql`** | **processing_started_at column + 4 indexes (partial unique, processing, expired, created_by_status)** |
| **Cache IncrBy extension** | **`internal/cache/cache.go`, `redis.go`, `memory.go`, `noop.go`** | **IncrBy method on Driver interface** |
| **Cache Touch extension** | **`internal/cache/cache.go`, `redis.go`, `memory.go`, `noop.go`** | **Touch method on Driver interface (TTL refresh)** |
| **Circuit breaker config** | **`internal/config/circuit_breaker.go`** | **CircuitBreakerConfig: MaxFailures, Timeout, HalfOpenMax, StateTTLSec, Names** |
| **Circuit breaker domain** | **`internal/domain/circuit_breaker.go`** | **State type, CircuitBreakerMetrics, CircuitBreakerStateChangedPayload, response DTOs** |
| **Circuit breaker service** | **`internal/service/circuit_breaker.go`** | **State machine (Closed/Open/HalfOpen), Execute(), GetBreaker, ListBreakers, ResetBreaker, Redis persistence** |
| **Circuit breaker HTTP client** | **`internal/service/circuit_breaker_http_client.go`** | **circuitBreakerRoundTripper: wraps SSRF-safe *http.Client with circuit breaker logic** |
| **Circuit breaker handler** | **`internal/http/handler/circuit_breaker.go`** | **3 endpoints: List, GetByID, Reset + RequirePermission middleware** |
| **Circuit breaker request** | **`internal/http/request/circuit_breaker.go`** | **CircuitBreakerNameParams path param validation** |
| **ErrCircuitOpen** | **`pkg/errors/errors.go`** | **Sentinel error (CIRCUIT_OPEN, 503) + CircuitOpenError wrapper with Unwrap()** |
| **Circuit breaker permissions** | **`config/permissions.yaml`** | **circuit_breaker:view, circuit_breaker:manage** |
| **OTel config** | **`internal/config/telemetry.go`** | **OTelConfig: TracesEnabled, MetricsEnabled, OTLPEndpoint, ServiceName, ShutdownTimeout** |
| **OTel provider** | **`internal/telemetry/provider.go`** | **InitTracerProvider, InitMeterProvider, ShutdownTracerProvider, ShutdownMeterProvider** |
| **OTel middleware** | **`internal/http/middleware/telemetry.go`** | **OTelTracerMiddleware (otelecho v4), IsOTelTracingEnabled** |
| **OTel metrics** | **`internal/telemetry/metrics.go`** | **RegisterHTTPMetrics, Prometheus exporter setup** |
| **OTel structured logging integration** | **`internal/http/middleware/structured_logging.go`** | **extractTraceID() modified: W3C trace_id + span_id + legacy_trace_id** |
| **OTel context helpers** | **`internal/logger/context.go`** | **WithSpanID, GetSpanID, WithLegacyTraceID, GetLegacyTraceID** |
| **OTel route registration** | **`internal/http/server.go`** | **Root /metrics endpoint (NOT /api/v1/metrics), OTel middleware insertion** |
| **OTel shutdown wiring** | **`cmd/api/main.go`** | **Independent 5s timeout for TracerProvider/MeterProvider, after workers, before enforcer** |
| **Enhanced health config** | **`internal/config/health.go`** | **DetailedHealthConfig: 8 fields, defaults, DETAILED_HEALTH_ env vars** |
| **WorkerHealth interface** | **`internal/service/worker_health.go`** | **Name, IsAlive, LastProcessedAt, QueueDepth + ErrNotSupported** |
| **Detailed health service** | **`internal/service/detailed_health.go`** | **5 concurrent component checks via errgroup, sanitize, panic recovery** |
| **Detailed health handler** | **`internal/http/handler/detailed_health.go`** | **GET /api/v1/health/detailed, JWT + RequirePermission, audit log** |
| **EmailProvider HealthCheck** | **`internal/service/email_provider.go`** | **HealthCheck(ctx) + ErrNotConfigured; SMTP/SendGrid/SES implementations** |
| **Worker liveness probes** | **`internal/service/*_worker.go`** | **atomic.Bool running + lastProcessedAt on all 6 workers** |
| **Mandatory skills** | **AGENTS.md § MANDATORY SKILLS** | **graphify, code-review-graph, mempalace — session startup required** |

## CODE MAP

| Symbol | Type | Location | Role |
|--------|------|----------|------|
| `runServer` | func | `cmd/api/main.go:116` | Server init, graceful shutdown |
| `runSeed` | func | `cmd/api/main.go:428` | Seed roles/permissions |
| `NewTestSuite` | func | `tests/integration/testsuite.go:43` | Ephemeral Postgres+Redis |
| `Enforcer` | struct | `internal/permission/enforcer.go` | Casbin RBAC |
| `Server` | struct | `internal/http/server.go:28` | Echo + middleware chain |
| `WebhookService` | struct | `internal/service/webhook.go` | Webhook CRUD + dispatch + delivery |
| `WebhookWorker` | struct | `internal/service/webhook_worker.go` | Background delivery processor |
| `EventBus` | struct | `internal/domain/webhook_events.go` | In-process event publisher/subscriber |
| `ActivityService` | struct | `internal/service/activity.go:19` | Activity feed CRUD + event dispatch + read tracking |
| `ActivityFollowService` | struct | `internal/service/activity_follow.go:16` | Follow/unfollow resources |
| `ActivityReaper` | struct | `internal/service/activity_reaper.go:14` | Background archival goroutine |
| `ActivityHandler` | struct | `internal/http/handler/activity.go:24` | 8 HTTP endpoints |
| `AnalyticsService` | struct | `internal/service/analytics.go:75` | Dashboard + metrics + preferences + event ingestion |
| `AggregationWorker` | struct | `internal/service/aggregation_worker.go:17` | Pre-computes dashboard metrics on interval |
| `AnalyticsReaper` | struct | `internal/service/analytics_reaper.go:15` | Background archival goroutine for metric events |
| `AnalyticsHandler` | struct | `internal/http/handler/analytics.go:19` | 5 HTTP endpoints |
| `IdempotencyService` | struct | `internal/service/idempotency.go` | Idempotency CRUD + embedded reaper |
| `IdempotencyHandler` | struct | `internal/http/handler/idempotency.go` | 5 HTTP endpoints + audit logging |
| `VersioningConfig` | struct | `internal/config/versioning.go` | API versioning config: deprecated versions, sunset, migration URL |
| `APIVersionConfig` | struct | `internal/http/middleware/api_version.go` | APIVersion middleware config + GetAPIVersion() helper |
| `DeprecationConfig` | struct | `internal/http/middleware/api_version_deprecation.go` | RFC 8594 Deprecation/Sunset/Link headers config |
| `SunsetConfig` | struct | `internal/http/middleware/api_version_sunset.go` | 410 Gone enforcement config after sunset date |
| `RateLimitPlanService` | struct | `internal/service/rate_limit_plan.go` | CRUD + cache-backed lookups + usage + cache invalidation + EventBus |
| `RateLimitPlanHandler` | struct | `internal/http/handler/rate_limit_plan.go` | 6 HTTP endpoints + audit logging |
| `GDPRDataExportService` | struct | `internal/service/gdpr_data_export.go` | RequestExport, GetExport, ListExports, DownloadExport, CancelExport, ListAllExports, TriggerCleanup, StartReaper |
| `GDPRDataExportHandler` | struct | `internal/http/handler/gdpr_data_export.go` | 7 HTTP endpoints + permission-based route groups |
| `CircuitBreakerService` | struct | `internal/service/circuit_breaker.go` | State machine (Closed/Open/HalfOpen), Execute(), NewHTTPClient(), GetBreaker, ListBreakers, ResetBreaker, Redis persistence + EventBus |
| `circuitBreakerRoundTripper` | struct | `internal/service/circuit_breaker_http_client.go` | HTTP RoundTripper wrapping SSRF-safe client with circuit breaker logic |
| `CircuitBreakerHandler` | struct | `internal/http/handler/circuit_breaker.go` | 3 HTTP endpoints: List, GetByID, Reset |
| `CircuitBreakerConfig` | struct | `internal/config/circuit_breaker.go` | CircuitBreakerConfig with env var defaults |
| `PlanAwareRateLimiter` | struct | `internal/http/middleware/plan_aware_rate_limit.go` | Per-org rate limiting middleware |
| `DetailedHealthService` | struct | `internal/service/detailed_health.go` | 5 concurrent component checks via errgroup, sanitizeErrorMessage, runCheckSafe panic recovery, aggregate |
| `DetailedHealthHandler` | struct | `internal/http/handler/detailed_health.go` | GET /api/v1/health/detailed, JWT + RequirePermission, direct auditService.LogAction |
| `DetailedHealthConfig` | struct | `internal/config/health.go` | 8 fields: Enabled, OverallTimeout, ComponentTimeout, 5 per-component degraded thresholds |

## COMMANDS

```bash
make serve             # Start API
make migrate           # Run migrations UP
make seed              # Seed roles/permissions
make test              # Unit tests
make test-integration  # Integration tests (Docker required)
make lint              # golangci-lint (5m, gosec)
make docker-run        # Start Postgres + Redis + API
make clean             # Stop containers, remove volumes
```

## CONVENTIONS

### Testing

```bash
# Unit (no Docker)
go test -v -race -coverprofile=coverage.txt ./tests/unit/...

# Integration (needs Docker)
go test -v -tags=integration ./tests/integration/... -timeout 5m
```

- **Unit tests**: No build tag, use `testify/mock`
- **Integration**: `//go:build integration`, use `testcontainers-go`
- **TestSuite**: `NewTestSuite(t)` → containers → `RunMigrations(t)` → `SetupTest(t)` per test

### Error Handling

```go
// pkg/errors/errors.go
var ErrNotFound = NewAppError("NOT_FOUND", "resource not found", 404)

// Handler
if errors.Is(err, errors.ErrNotFound) {
    return echo.NewHTTPError(http.StatusNotFound, "Not found")
}
```

### Response Envelope

```go
type Envelope struct {
    Data  interface{}  `json:"data,omitempty"`
    Error *ErrorDetail `json:"error,omitempty"`
    Meta  *Meta        `json:"meta,omitempty"` // request_id, timestamp
}
```

### Repository Pattern

```go
type UserRepository interface {
    Create(ctx context.Context, user *User) error
    FindByID(ctx context.Context, id uuid.UUID) (*User, error)
    SoftDelete(ctx context.Context, id uuid.UUID) error
}
// All methods: context.Context first param
// Use r.db.WithContext(ctx) for all GORM operations
```

### Domain Entities

```go
type User struct {
    ID        uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
    CreatedAt time.Time      
    UpdatedAt time.Time      
    DeletedAt gorm.DeletedAt `gorm:"index" json:"-"` // Soft delete
}
func (User) TableName() string { return "users" }
func (u *User) ToResponse() UserResponse { ... } // Strip PasswordHash
```

## ANTI-PATTERNS (THIS PROJECT)

### FORBIDDEN

| Pattern | Reason | Enforcement |
|---------|--------|-------------|
| GORM AutoMigrate | Silent drift | SQL migrations only |
| Hard deletes | Audit loss | `DeletedAt` on all |
| Permission enums | Deploy needed | DB + `permission:sync` |
| Long JWT | Security | Access: 15m, Refresh: 30d |
| DELETE system roles | Integrity | `is_system=true` protected |
| UPDATE/DELETE audit_logs | Compliance | DB trigger raises error |
| printf logging | Unstructured | `slog` key-value |
| Eventual perm consistency | Security | Sync invalidation |

### MANDATORY

- Soft deletes (`deleted_at`) on all entities
- Context propagation in all repo/service methods
- UUID primary keys
- Permission checks via `enforcer.Enforce(userID, domain, resource, action)`

## NOTES

### Gotchas

1. **Migrations NOT automatic** - Run `make migrate` after `docker-compose up`
2. **Seed ≠ Sync** - `make seed` creates roles; `permission:sync` reloads Casbin
3. **Integration tests need Docker** - testcontainers ephemeral containers
4. **Graceful shutdown: 30s** - Order: server → eventBus → workers → enforcer → db → redis

### Init Order

```
Config → DB → Redis → Casbin → Cache → Invalidator → 
Server → Health → Signal → Shutdown
```

### Config Priority

1. `DATABASE_URL` / `REDIS_URL` (production)
2. Individual env vars (development)
3. `.env` file (local)
4. Viper defaults

## CRITICAL CONSTRAINTS

From `.specify/memory/constitution.md`:

1. **RBAC runtime-configurable** - No enums. DB records + `permission:sync`
2. **Soft deletes** - All tables have `deleted_at`
3. **SQL migrations** - Never GORM AutoMigrate
4. **JWT fixed expiry** - Access: 15m, Refresh: 30d
5. **Permission cache** - Redis (5m TTL) + pub/sub invalidation
6. **Audit logging** - Before/after JSONB, immutable
7. **Test coverage** - 80% unit + integration

## TROUBLESHOOTING

| Issue | Solution |
|-------|----------|
| "rootless Docker not supported" | Start Docker Desktop |
| Permission checks failing | `go run ./cmd/api permission:sync` |
| Integration tests timeout | `-timeout 10m` |
| Missing JWT_SECRET | Set in `.env` (32+ chars) |

## ORGANIZATION FEATURE

### Multi-tenant RBAC with Organization Scoping

The organization feature adds team/organization support with Casbin domain-based permissions.

**Key Components:**
- **Domain Entities**: `internal/domain/organization.go`, `internal/domain/organization_member.go`
- **Repository**: `internal/repository/organization.go` - CRUD operations with soft delete
- **Service**: `internal/service/organization.go` - Business logic, permission checks, audit logging
- **Handler**: `internal/http/handler/organization.go` - HTTP endpoints with validation
- **Middleware**: `internal/http/middleware/organization.go` - X-Organization-ID context extraction
- **Migrations**: `migrations/000006_organizations.up.sql` - Organizations and members tables

**Casbin Domain Model:**
```go
// Organization ID as domain parameter
enforcer.Enforce(userID, orgID, "organization", "view")

// Role assignments by domain
g = _, _, _  // role with domain
r = sub, dom, obj, act  // request with domain
p = sub, dom, obj, act  // policy with domain
```

**Usage Pattern:**
```go
// Extract org context from header
orgID, ok := middleware.GetOrganizationID(c)
if !ok {
    // No org context - treat as global (backward compatible)
    orgID = uuid.Nil
}

// Permission check with domain
allowed, err := enforcer.Enforce(userID.String(), orgID.String(), "organization", "manage")

// Repository scoping (future)
query := r.db.WithContext(ctx)
if orgID != uuid.Nil {
    query = query.Where("organization_id = ?", orgID)
}
```

**Organization Roles:**
- `owner` - Full organization access (manage, invite, remove)
- `admin` - Management access (manage, invite)
- `member` - View access only

**Endpoints:**
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/organizations` | Create organization |
| GET | `/api/v1/organizations` | List organizations |
| GET | `/api/v1/organizations/:id` | Get organization by ID |
| PUT | `/api/v1/organizations/:id` | Update organization |
| DELETE | `/api/v1/organizations/:id` | Delete organization |
| POST | `/api/v1/organizations/:id/members` | Add member |
| GET | `/api/v1/organizations/:id/members` | List members |
| DELETE | `/api/v1/organizations/:id/members/:user_id` | Remove member |

**Middleware Chain:**
1. JWT authentication (required for all org endpoints)
2. X-Organization-ID extraction (optional, for resource scoping)
3. Permission check (in service layer)

**Backward Compatibility:**
- Organization context is optional (NULL = global resources)
- X-Organization-ID header is not required for global context
- Existing resources remain accessible without organization scoping

---

## STRUCTURED LOGGING FEATURE

### 005-log-writer: Structured Logging System

The structured logging system provides a clean abstraction layer over Go's `log/slog` with context propagation, multiple output writers, and automatic field extraction.

**Key Components:**
- **Interface**: `internal/logger/logger.go` - Logger interface definition
- **Implementation**: `internal/logger/slog_logger.go` - slog-based implementation
- **Context**: `internal/logger/context.go` - Context keys and operations
- **Configuration**: `internal/logger/config.go` - Logger configuration
- **Writers**: `internal/logger/writer*.go` - Stdout, file, syslog writers
- **Middleware**: `internal/http/middleware/structured_logging.go` - Request/response logging

**Architecture:**
```go
// Logger interface (abstraction layer)
type Logger interface {
    Debug(ctx context.Context, msg string, fields ...Field)
    Info(ctx context.Context, msg string, fields ...Field)
    Warn(ctx context.Context, msg string, fields ...Field)
    Error(ctx context.Context, msg string, fields ...Field)
    WithFields(fields ...Field) Logger
    WithError(err error) Logger
}

// Usage in handlers
func (h *Handler) GetUser(c echo.Context) error {
    log := middleware.GetLogger(c)
    ctx := c.Request().Context()
    
    log.Info(ctx, "fetching user",
        log.String("user_id", userID),
    )
    
    user, err := h.service.GetUser(ctx, userID)
    if err != nil {
        log.Error(ctx, "failed to fetch user",
            log.String("user_id", userID),
            log.Err(err),
        )
        return echo.NewHTTPError(http.StatusNotFound, "User not found")
    }
    
    return c.JSON(http.StatusOK, user)
}
```

**Automatic Context Fields:**
- `request_id` - From X-Request-ID header or generated UUID
- `user_id` - From JWT claims
- `org_id` - From X-Organization-ID header
- `trace_id` - From X-Trace-ID header or generated

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `LOG_LEVEL` | info | debug, info, warn, error |
| `LOG_FORMAT` | json | json, text |
| `LOG_OUTPUTS` | stdout | Comma-separated: stdout, file, syslog |
| `LOG_FILE_PATH` | /var/log/api.log | Log file path |
| `LOG_FILE_MAX_SIZE` | 100 | MB before rotation |
| `LOG_FILE_MAX_BACKUPS` | 10 | Backup file count |
| `LOG_FILE_MAX_AGE` | 30 | Days to keep backups |
| `LOG_FILE_COMPRESS` | true | Compress rotated files |
| `LOG_SYSLOG_NETWORK` | "" | tcp, udp, or empty for local |
| `LOG_SYSLOG_ADDRESS` | "" | Syslog server address |
| `LOG_SYSLOG_TAG` | go-api | Syslog tag |
| `LOG_ADD_SOURCE` | false | Include file:line in logs |

**Middleware Chain Integration:**
```
Request → Recover → RequestID → CORS → RateLimit → JWT → StructuredLogging → Handler
                                                      │
                                                      ▼
                                            Extracts: request_id
                                            Extracts: user_id (from JWT)
                                            Extracts: org_id (from header)
                                            Logs: request start/end
                                            Logs: duration, status
```

**Field Types:**
```go
log.String("key", "value")
log.Int("count", 42)
log.Int64("timestamp", time.Now().Unix())
log.Float64("percentage", 99.9)
log.Bool("active", true)
log.Duration("elapsed", time.Second)
log.Time("created_at", time.Now())
log.Any("metadata", map[string]interface{}{...})
log.Err(err)
```

**Field Chaining:**
```go
// Create scoped logger with common fields
orderLog := log.WithFields(
    log.String("order_id", orderID),
    log.String("customer_id", customerID),
)

// All logs include order_id and customer_id
orderLog.Info(ctx, "validating order")
orderLog.Info(ctx, "processing payment")
orderLog.Error(ctx, "payment failed", log.Err(err))
```

**Context Propagation:**
```go
// In middleware - inject into context
c.Set("logger", logger)
ctx := logger.WithRequestID(c.Request().Context(), requestID)
ctx = logger.WithUserID(ctx, userID)
c.SetRequest(c.Request().WithContext(ctx))

// In handler - extract from context
log := middleware.GetLogger(c)
// OR
log := logger.FromContext(c.Request().Context())
```

**Writers:**
- `StdoutWriter` - Console output with JSON/text format
- `FileWriter` - File output with rotation via lumberjack
- `SyslogWriter` - Syslog output with severity mapping
- `MultiWriter` - Chains multiple writers

**Testing:**
```go
// Mock logger for unit tests
mockLog := logger.NewMockLogger()
handler := NewHandler(mockLog, ...)

// Assert logged messages
assert.True(t, mockLog.AssertLogged(logger.LevelInfo, "user created"))
assert.True(t, mockLog.AssertField("user_id", userID))
```

**Performance:**
- Log call overhead: < 1ms
- Middleware overhead: < 2ms per request
- Zero-allocation for constant keys
- Goroutine-safe implementations

**Migration from slog:**
```go
// Before
slog.Info("user created", slog.String("id", userID))

// After (backward compatible - both work)
log := middleware.GetLogger(c)
log.Info(ctx, "user created", log.String("id", userID))
```

**Compliance:**
- ✅ Zero breaking changes - existing slog calls work
- ✅ Complements audit logging - doesn't replace it
- ✅ No PII by default - request/response body logging disabled
- ✅ Context propagation - enables request tracing
- ✅ 80%+ test coverage requirement

**Documentation:**
- [Plan](specs/005-log-writer/plan.md) - Implementation plan
- [Spec](specs/005-log-writer/spec.md) - Feature specification
- [Quickstart](specs/005-log-writer/quickstart.md) - Usage guide
- [Contract](specs/005-log-writer/contracts/logger.md) - Interface contracts

---

## WEBHOOK SYSTEM FEATURE

### 006-webhook-system: Webhook Delivery System

The webhook system enables users to register HTTP endpoints that receive event notifications when specific actions occur in the API.

**Architecture:**
```
Domain Service → EventBus.Publish(event) → WebhookService.SubscribeToEventBus()
                                                   → DispatchEvent()
                                                      → FindForEventDispatch(orgID) [global + org-scoped]
                                                      → RateLimiter.Allow()
                                                      → Queue.Enqueue(delivery)
                                                                              → Worker.Process()
                                                                                → HTTP POST (signed)
                                                                                → Repo.UpdateStatus()
```

**Key Components:**
- **Domain**: `internal/domain/webhook.go` - Webhook + WebhookDelivery entities, DTOs, business methods
- **EventBus**: `internal/domain/webhook_events.go` - In-process Go channel pub/sub (Subscribe, Publish, Start, Stop). Events carry optional `OrgID` for org-scoped dispatch.
- **Repository**: `internal/repository/webhook.go` - WebhookRepository + WebhookDeliveryRepository interfaces + GORM impl. `FindForEventDispatch(orgID)` returns global + org-scoped webhooks.
- **Service**: `internal/service/webhook.go` - WebhookService CRUD + DispatchEvent + SubscribeToEventBus + delivery methods. `DispatchEvent` uses `FindForEventDispatch` to match both global and org-scoped webhooks.
- **Worker**: `internal/service/webhook_worker.go` - Background delivery processor (goroutine pool, Start/Stop)
- **Queue**: `internal/service/webhook_queue.go` + `webhook_queue_redis.go` - WebhookQueue interface + Redis sorted set impl
- **Rate Limiter**: `internal/service/webhook_rate_limiter.go` + `webhook_rate_limiter_iface.go` - Sliding window, fails open
- **Signing**: `internal/service/webhook_sign.go` - HMAC-SHA256 signature generation (avoids circular import)
- **Handler**: `internal/http/handler/webhook.go` - 8 HTTP endpoints
- **Migrations**: `migrations/000010_webhooks.up.sql` + `000010_webhooks.down.sql`

**Event Emission (T028):**
Services emit events by calling `EventBus.Publish()` after successful operations:
- `UserService.Create()` → `user.created` (payload: `UserResponse`)
- `UserService.SoftDelete()` → `user.deleted` (payload: `{id}`)
- `invoice.Service.Create()` → `invoice.created` (payload: `InvoiceResponse`)
- `invoice.Service.UpdateStatus(paid)` → `invoice.paid` (payload: `InvoiceResponse`)
- `NewsService.UpdateStatus(published)` → `news.published` (payload: `NewsResponse`)
- `NewsService.Delete()` → `news.deleted` (payload: `{id}`)

EventBus is injected via `SetEventBus()` setter on each service (avoids constructor changes).

**Startup Wiring (cmd/api/main.go):**
```go
eventBus := domain.NewEventBus(256)
server.SetEventBus(eventBus)
webhookService.SubscribeToEventBus(eventBus)
userService.SetEventBus(eventBus)
invoiceService.SetEventBus(eventBus)
newsService.SetEventBus(eventBus)
// Start event bus in background
eventBus.Start(ctx)
// ... graceful shutdown: eventBus.Stop()
```

**Webhook Signature (HMAC-SHA256):**
```
X-Webhook-Signature: sha256=<hex-hmac>
X-Webhook-Timestamp: <unix-seconds>
X-Webhook-Event: <event-type>
X-Webhook-Delivery-ID: <uuid>
```
Secret prefix `whsec_` is stripped before HMAC computation.

**Endpoints:**
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/webhooks` | Create webhook |
| GET | `/api/v1/webhooks` | List webhooks |
| GET | `/api/v1/webhooks/:id` | Get webhook |
| PUT | `/api/v1/webhooks/:id` | Update webhook |
| DELETE | `/api/v1/webhooks/:id` | Delete webhook |
| GET | `/api/v1/webhooks/:id/deliveries` | List deliveries |
| GET | `/api/v1/webhooks/deliveries/:id` | Get delivery |
| POST | `/api/v1/webhooks/deliveries/:id/replay` | Replay delivery |

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `WEBHOOK_WORKER_CONCURRENCY` | 5 | Number of concurrent delivery workers |
| `WEBHOOK_RETRY_MAX` | 3 | Maximum delivery retry attempts |
| `WEBHOOK_RATE_LIMIT` | 100 | Max deliveries per webhook per minute |
| `WEBHOOK_ALLOW_HTTP` | false | Allow HTTP URLs (default: HTTPS only) |
| `WEBHOOK_DELIVERY_TIMEOUT` | 10s | HTTP request timeout per delivery |
| `WEBHOOK_DELIVERY_RETENTION_DAYS` | 90 | Days to retain delivery records |
| `WEBHOOK_MAX_PAYLOAD_SIZE` | 1048576 | Maximum payload size in bytes (1MB) |

**Backoff Strategy:**
- Attempt 1 → +1min (next_retry_at)
- Attempt 2 → +5min
- Attempt 3+ → +30min

**Stuck Delivery Recovery:**
- Worker reaper runs every 60s
- Finds deliveries stuck in `processing` status for >5min
- Resets to `queued` with incremented attempt_number

**Design Decisions:**
- `signWebhookPayload` is duplicated in `service/webhook_sign.go` to avoid circular import (service → http/middleware → service)
- `WebhookQueue` and `WebhookRateLimiterInterface` interfaces enable testability without Redis
- `SetQueue()`/`SetRateLimiter()` setters on WebhookService for post-construction Redis wiring
- Handler-level ownership check (NOT service-level Enforce)
- `CanReplay()` = status NOT IN (queued, processing); distinct from `CanRetry()` (worker automatic retry)
- `processing_started_at` field for stuck-delivery recovery
- `WebhookEvent.OrgID` propagates org context through EventBus; `DispatchEvent` uses `FindForEventDispatch` to match global + org-scoped webhooks
- Global webhooks always receive all events (even org-scoped ones); org-scoped webhooks only receive events for their org
- Shutdown order: server → eventBus → workers → enforcer → db → redis

---

## FILE VERSIONING FEATURE

### 010-file-versioning: File Versioning System

The file versioning system enables versioned uploads of media files, allowing users to upload new versions, view version history, download specific versions, restore previous versions, and delete individual versions.

**Architecture:**
```
Upload → MediaVersion → VersionService → Storage Driver → Audit Log
                 │
                 ▼
    Retroactive v1 creation on first upload (if none exists)
    SHA-256 checksum deduplication (409 on identical content)
    Optimistic locking via current_version field
```

**Key Components:**
| Component | File | Purpose | Dependencies |
|-----------|------|---------|--------------|
| Domain | `internal/domain/media_version.go` | MediaVersion entity, response DTOs, business methods | Media, User |
| Domain (extended) | `internal/domain/media.go` | Extended Media with CurrentVersion, Versions relation | MediaVersion |
| Repository | `internal/repository/media_version.go` | 9-method repository (Create, FindByMediaID, FindByID, FindByMediaAndVersion, UpdateCurrentVersion, SoftDelete, FindLatestVersion, GetVersionCount, FindVersionByChecksum) | GORM, MediaVersion |
| Service | `internal/service/media_version.go` | VersionService: UploadVersion, ListVersions, GetVersion, DownloadVersion, GetVersionSignedURL, RestoreVersion, DeleteVersion | MediaVersionRepo, MediaRepo, StorageDriver, AuditService, Enforcer |
| Checksum utility | `internal/service/media_version.go:ComputeSHA256Checksum` | SHA-256 hash computation for deduplication | crypto/sha256 |
| Handler | `internal/http/handler/media_version.go` | 7 HTTP endpoints with handler-level permission checks | VersionService, MediaService, AuditService, Enforcer |
| Migration | `migrations/000019_create_media_versions.up.sql` | media_versions table + current_version column on media | PostgreSQL |

**Permissions (DB + permission:sync):**
| Permission | Resource | Action | Description |
|-----------|----------|--------|-------------|
| `media_version:upload` | media_version | upload | Upload new versions |
| `media_version:view` | media_version | view | View version history and metadata |
| `media_version:download` | media_version | download | Download specific versions |
| `media_version:restore` | media_version | restore | Restore previous versions |
| `media_version:delete` | media_version | delete | Delete specific versions (admin only) |

**Startup Wiring (cmd/api/main.go):**
```go
// No EventBus integration — versioning is synchronous
mediaVersionRepo := repository.NewMediaVersionRepository(db)
versionService := service.NewVersionService(
    mediaRepo, mediaVersionRepo, storageDriver, signingKey, auditService, enforcer,
)
versionHandler := handler.NewMediaVersionHandler(versionService, mediaService, auditService, enforcer)
versionHandler.RegisterRoutes(v1, jwtSecret)
```

**Versioned Storage Path:**
```
{base_path}/{media_id}/v{version}/{uuid_filename}.{ext}
```
Files are stored in version-specific directories under the media root. Each version gets a UUID-based filename to avoid collisions. The original filename is preserved in the database record.

**Endpoints:**
| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/media/:media_id/versions` | Upload a new version (multipart form, field: "file") |
| GET | `/api/v1/media/:media_id/versions` | List all versions for a media file |
| GET | `/api/v1/media/:media_id/versions/:version` | Get version metadata by version number |
| GET | `/api/v1/media/:media_id/versions/:version/download` | Download a specific version's file |
| GET | `/api/v1/media/:media_id/versions/:version/url` | Get a signed URL for a specific version |
| POST | `/api/v1/media/:media_id/versions/:version/restore` | Restore a previous version as current |
| DELETE | `/api/v1/media/:media_id/versions/:version` | Soft-delete a specific version |

**Configuration:**
Versioning reuses the existing media storage configuration. No versioning-specific environment variables.
| Variable | Default | Description |
|----------|---------|-------------|
| `STORAGE_DRIVER` | local | Storage backend: local, s3, or minio |
| `STORAGE_LOCAL_PATH` | ./storage/uploads | Local storage base path |
| `STORAGE_BASE_URL` | http://localhost:8080/storage | Public URL for storage |
| `STORAGE_S3_BUCKET` | "" | S3/MinIO bucket name |
| `STORAGE_SIGNING_KEY` | (JWT secret fallback) | Key for generating signed URLs |

**Optimistic Locking:**
```go
// VersionService checks media.CurrentVersion before writing
// If CurrentVersion changed between read and write, 409 Conflict
if media.CurrentVersion != expectedVersion {
    return nil, ErrOptimisticLockFailed
}
```

**Key Design Decisions:**
- Retroactive v1 creation: If a media file has no versions yet, the first upload creates v1 automatically (no separate "create" endpoint).
- SHA-256 checksum deduplication: Before writing a new version, the service checks if the uploaded file's checksum matches any existing version of the same media. If so, returns 409 Conflict (no duplicate content storage).
- Optimistic locking: The `current_version` field on media prevents race conditions between concurrent uploads and restores.
- Restore = pointer update: Restoring a version only updates `media.current_version` to the restored version number. No new version record or file is created.
- Delete = soft-delete + physical removal: Deleting a version soft-deletes the database record and removes the physical file from storage. Version numbers are never reused.
- Current version cannot be deleted: The version matching `media.current_version` is protected from deletion.
- Handler-level permission checks: Permissions are enforced via middleware groups in the handler (not service-level Enforce calls). Each endpoint group has its own permission requirement (view, upload, download, restore, delete).

**Checksum Deduplication Pattern:**
```go
// Service: Check before upload
existingVersion, _ := s.versionRepo.FindVersionByChecksum(ctx, mediaID, checksum)
if existingVersion != nil {
    return nil, errors.NewAppError("CONFLICT", "Version with identical content already exists", 409)
}
```

---

## ACTIVITY FEED FEATURE

### 023-activity-feed: Activity Feed System

The activity feed system tracks user actions across the platform, providing a chronological timeline of events with per-user read tracking, resource following, and automatic archival via a background reaper.

**Architecture:**
```
Domain Services → EventBus.Publish(event) → ActivityService.SubscribeToEventBus()
                                                  → handleEvent()
                                                      → Map event to ActionType
                                                      → Extract actorID, resourceID, orgID
                                                      → Build metadata
                                                      → activityRepo.Create()
ActivityReaper.Start() → ticker → repo.ArchiveOlderThan(retentionDays)
```

**Key Components:**
- **Domain**: `internal/domain/activity.go` - Activity, ActivityRead, ActivityFollow entities + DTOs
- **Event Mapping**: `internal/domain/activity_events.go` - ActivityMapping registry mapping EventBus types to ActionType/ResourceType
- **Repository**: `internal/repository/activity.go` - 3 interfaces (ActivityRepository, ActivityReadRepository, ActivityFollowRepository) + GORM implementations
- **Service**: `internal/service/activity.go` - ActivityService: ListByOrganization, FindByID, CountUnread, MarkAllRead, MarkAsRead, SoftDelete, SubscribeToEventBus
- **Follow Service**: `internal/service/activity_follow.go` - Follow, Unfollow, ListFollows, IsFollowing
- **Reaper**: `internal/service/activity_reaper.go` - Background goroutine with configurable interval (default 60s), archives activities older than RetentionDays
- **Handler**: `internal/http/handler/activity.go` - 8 HTTP endpoints
- **Migration**: `migrations/000023_create_activities.up.sql` + `.down.sql`

**Event Mapping (EventBus → Activity):**
- `user.created` → ActionType: `created`, ResourceType: `user`
- `user.deleted` → ActionType: `deleted`, ResourceType: `user`
- `invoice.created` → ActionType: `created`, ResourceType: `invoice`
- `invoice.paid` → ActionType: `paid`, ResourceType: `invoice`
- `news.published` → ActionType: `published`, ResourceType: `news`
- `news.deleted` → ActionType: `deleted`, ResourceType: `news`

**Endpoints:**
| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/activities` | List activities (paginated, filtered) |
| GET | `/api/v1/activities/count-unread` | Count unread activities |
| PUT | `/api/v1/activities/read-all` | Mark all activities as read |
| PUT | `/api/v1/activities/:id/read` | Mark single activity as read |
| POST | `/api/v1/activities/follow` | Follow a resource |
| DELETE | `/api/v1/activities/follow/:id` | Unfollow a resource |
| GET | `/api/v1/activities/follows` | List followed resources |
| DELETE | `/api/v1/activities/:id` | Soft-delete activity (admin) |

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `ACTIVITY_RETENTION_DAYS` | 90 | Days to retain activities before archival |
| `ACTIVITY_DEFAULT_PAGE_SIZE` | 20 | Default pagination page size |
| `ACTIVITY_MAX_PAGE_SIZE` | 100 | Maximum pagination page size |
| `ACTIVITY_REAPER_INTERVAL` | 60s | Interval for archival reaper goroutine |

**Permissions:**
| Permission | Resource | Action | Description |
|-----------|----------|--------|-------------|
| `activity:view` | activity | view | View activity feed and history |
| `activity:manage` | activity | manage | Delete activities (admin) |

**Startup Wiring:**
```go
// EventBus subscription (cmd/api/main.go)
activityService.SubscribeToEventBus(eventBus)

// Activity reaper (cmd/api/main.go)
activityReaper := service.NewActivityReaper(activityRepo, cfg.Activity, slog.Default())
activityReaper.Start(ctx)

// Graceful shutdown order:
// server → eventBus → activityReaper → workers → enforcer → db → redis
```

**Design Decisions:**
- `archived_at` for 90-day reaper archival (NOT GORM soft-delete); `deleted_at` reserved for admin DELETE
- Per-user read tracking via `activity_reads` table (NOT `read_at` on Activity)
- Per-user resource following via `activity_follows` (composite unique on user_id + resource_type + resource_id)
- Batch `is_read`/`is_following` computation — separate queries, merged in Go, no LEFT JOIN on main query
- Buffered channel (256) for EventBus subscription, matching WebhookService pattern
- `SetEventBus()` setter for post-construction injection
- Handler-level permission checks (soft delete requires `activity:manage`, all others `activity:view`)
- `resolveActivityOrgDomain(hasOrgID, orgID)` returns orgID.String() or "default"

---

## ANALYTICS DASHBOARD FEATURE

### 018-analytics-dashboard: Analytics Dashboard System

The analytics dashboard provides event ingestion, pre-computed metrics, time-series data, organization-scoped preferences, and 90-day retention archival.

**Architecture:**
```
Domain Services → EventBus.Publish(event) → AnalyticsService.SubscribeToEventBus()
                                                    → handleEvent()
                                                        → GetAnalyticsMapping(event.Type)
                                                        → Extract resourceID, actorID from payload
                                                        → metricEventRepo.Create() (ON CONFLICT DO NOTHING)
AggregationWorker.Start() → ticker → aggregatePeriod() → for each org (including NULL/global)
                                                        → FindMaxCalculatedAt (watermark resume)
                                                        → CountByTypeAndPeriod (raw events)
                                                        → dashboardRepo.Upsert (pre-computed metric)
AnalyticsReaper.Start() → ticker → repo.ArchiveOlderThan(retentionDays)
```

**Key Components:**
- **Domain**: `internal/domain/metric_event.go` - MetricEvent entity (immutable, no UpdatedAt), MetricTimeSeriesPoint, response types
- **Domain**: `internal/domain/dashboard_metric.go` - DashboardMetric entity with ToResponse()
- **Domain**: `internal/domain/dashboard_preference.go` - DashboardPreference entity, DefaultMetricCategories()
- **Domain**: `internal/domain/analytics_events.go` - AnalyticsMapping registry (11 event types → 4 metric categories), extraction functions
- **Config**: `internal/config/analytics.go` - AnalyticsConfig struct with defaults
- **Repository**: `internal/repository/metric_event.go` - Create (idempotent), CountByTypeAndPeriod, CountDistinctActorsByPeriod, FindTimeSeries, ArchiveOlderThan
- **Repository**: `internal/repository/dashboard_metric.go` - Upsert, FindMaxCalculatedAt (watermark)
- **Repository**: `internal/repository/dashboard_preference.go` - FindByOrganization (nil,nil when not found), Upsert
- **Service**: `internal/service/analytics.go` - AnalyticsService: GetDashboard, GetMetrics (zero-fill), GetPreferences, UpdatePreferences, EventBus subscription
- **Worker**: `internal/service/aggregation_worker.go` - Pre-computes dashboard metrics on interval, watermark resume, iterates per-org
- **Reaper**: `internal/service/analytics_reaper.go` - Background archival goroutine (90-day retention)
- **Handler**: `internal/http/handler/analytics.go` - 5 HTTP endpoints
- **Migration**: `migrations/000025_create_analytics.up.sql` + `.down.sql`

**Event Mapping (EventBus → MetricEvent):**
| EventBus Event | Category | Resource Type |
|----------------|----------|---------------|
| `user.created` | user_activity | user |
| `user.deleted` | user_activity | user |
| `invoice.created` | content_metrics | invoice |
| `invoice.paid` | content_metrics | invoice |
| `news.published` | content_metrics | news |
| `news.deleted` | content_metrics | news |
| `comment.created` | engagement_metrics | comment |
| `media.uploaded` | content_metrics | media |
| `media.versioned` | content_metrics | media |
| `auth.login.success` | system_metrics | auth |
| `auth.login.failed` | system_metrics | auth |

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| GET | `/api/v1/analytics/dashboard` | analytics:view | Dashboard data (4 metric categories) |
| GET | `/api/v1/analytics/metrics` | analytics:view | Time-series metrics with zero-fill |
| GET | `/api/v1/analytics/dashboard/preferences` | analytics:view | Dashboard category preferences |
| PUT | `/api/v1/analytics/dashboard/preferences` | analytics:manage | Update category visibility |
| POST | `/api/v1/analytics/aggregate` | analytics:manage | Trigger aggregation (accepted async) |

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `ANALYTICS_RETENTION_DAYS` | 90 | Days to retain metric events |
| `ANALYTICS_AGGREGATION_INTERVAL` | 60s | Interval for aggregation worker |
| `ANALYTICS_REAPER_INTERVAL` | 60s | Interval for archival reaper |
| `ANALYTICS_DEFAULT_PAGE_SIZE` | 20 | Default pagination size |
| `ANALYTICS_MAX_PAGE_SIZE` | 100 | Maximum pagination size |

**Permissions:**
| Permission | Resource | Action | Description |
|-----------|----------|--------|-------------|
| `analytics:view` | analytics | view | View dashboard, metrics, preferences |
| `analytics:manage` | analytics | manage | Update preferences, trigger aggregation |

**Startup Wiring:**
```go
// Analytics service creation + EventBus subscription (cmd/api/main.go)
metricEventRepo := repository.NewMetricEventRepository(db)
dashboardMetricRepo := repository.NewDashboardMetricRepository(db)
dashboardPrefRepo := repository.NewDashboardPreferenceRepository(db)
analyticsService := service.NewAnalyticsService(
    metricEventRepo, dashboardMetricRepo, dashboardPrefRepo,
    enforcer, auditService, slog.Default(), cfg.Analytics,
)
server.SetAnalyticsService(analyticsService)
analyticsService.SubscribeToEventBus(eventBus)

// Analytics reaper (cmd/api/main.go)
analyticsReaper := service.NewAnalyticsReaper(metricEventRepo, cfg.Analytics, slog.Default())
server.SetAnalyticsReaper(analyticsReaper)
analyticsReaper.Start(ctx)

// Aggregation worker (cmd/api/main.go)
aggregationWorker := service.NewAggregationWorker(
    metricEventRepo, dashboardMetricRepo, cfg.Analytics, slog.Default(),
)
server.SetAggregationWorker(aggregationWorker)
aggregationWorker.Start(ctx)

// Graceful shutdown order:
// server → eventBus → activityReaper → analyticsReaper → workers (including aggregationWorker) → enforcer → db → redis
```

**Design Decisions:**
- Idempotent ingestion via UNIQUE constraint `(event_type, resource_id, date, hour)` with `ON CONFLICT DO NOTHING`
- Transaction-per-period aggregation — each period committed individually, worker resumes from `calculated_at` watermark
- Manual trigger (POST /aggregate) returns 202 Accepted — actual aggregation by background worker
- Explicit AnalyticsMapping registry — maps specific EventBus events to metric categories; unmapped events silently ignored
- `archived_at` for 90-day retention reaper; `gorm.DeletedAt` for admin soft-delete (automatic GORM scope)
- MetricEvent intentionally omits `UpdatedAt` — events are never updated after creation
- Handler-level permission enforcement only — AnalyticsService does NOT call enforcer.Enforce()
- AggregationWorker iterates per-organization (including NULL/uuid.Nil for global metrics)
- EventBus uses `Subscribe(handler EventHandler)` pattern; service creates own buffered channel (256) + goroutine bridge (matches ActivityService pattern)
- `Payload` type is `any` (not `map[string]interface{}`) — needs type assertion in handleEvent
- GetDashboard returns zero-value fallback structs (not nil) when category computation fails — graceful degradation
- GetMetrics generates zero-filled intervals for requested date range — no gaps in time series
- DashboardPreference FindByOrganization returns `(nil, nil)` when no row exists — distinguishes "not found" from "error"

---

## IDEMPOTENCY KEYS FEATURE

### 019-idempotency-keys: Idempotency Key System

The idempotency key system prevents duplicate processing of API requests by caching responses in Redis and replaying them for subsequent identical requests.

**Architecture:**
```
Request with Idempotency-Key header
  → Middleware extracts key
  → Redis GET :record → cache hit? → replay cached response (status + body + headers)
  → Redis SETNX :lock → lock acquired? → process request → cache result in Redis + DB
  → Lock conflict? → 409 Conflict + Retry-After header
  → No key header? → pass through (no idempotency guarantee)

IdempotencyService.StartReaper() → ticker → repo.CleanupExpired(retentionDays)
```

**Key Components:**
- **Domain**: `internal/domain/idempotency.go` - IdempotencyKey entity, DTOs, status constants (StatusComplete, StatusProcessing, StatusExpired)
- **Cache Extension**: `internal/cache/cache.go` - `SetNX` method added to `Driver` interface; implemented in Redis, Memory, Noop backends
- **Repository**: `internal/repository/idempotency.go` - IdempotencyKeyRepository interface + GORM implementation
- **Service**: `internal/service/idempotency.go` - IdempotencyService: List, GetByID, Delete, TriggerCleanup + embedded reaper (CleanupExpired)
- **Middleware**: `internal/http/middleware/idempotency.go` - Request/response capture, Redis-first guard, header replay via allowlist
- **Handler**: `internal/http/handler/idempotency.go` - 5 HTTP endpoints (List, GetByID, Delete, TriggerCleanup) + audit logging with `RequirePermission` middleware
- **Config**: `internal/config/idempotency.go` - IdempotencyConfig struct with environment variable defaults
- **Migration**: `migrations/000027_create_idempotency_keys.up.sql` + `.down.sql`

**Middleware Flow:**
```
Request → Recover → RequestID → CORS → RateLimit → JWT → Idempotency → Handler
                                                              │
                                                              ▼
                                                    Check Idempotency-Key header
                                                    ├─ No key → pass through (no guarantee)
                                                    ├─ Redis :record hit → replay cached response
                                                    ├─ Redis :lock hit → 409 Conflict + Retry-After
                                                    └─ Redis miss → SETNX :lock → process → cache result
```

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| GET | `/api/v1/idempotency/keys` | idempotency:view | List keys (paginated) |
| GET | `/api/v1/idempotency/keys/:id` | idempotency:view | Get key by ID |
| DELETE | `/api/v1/idempotency/keys/:id` | idempotency:manage | Delete key (soft-delete) |
| POST | `/api/v1/idempotency/cleanup` | idempotency:manage | Trigger cleanup (202 Accepted) |

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `IDEMPOTENCY_ENABLED` | true | Enable/disable idempotency middleware |
| `IDEMPOTENCY_LOCK_TTL` | 300s | Lock TTL for in-flight requests |
| `IDEMPOTENCY_RECORD_TTL` | 86400s | Record TTL for cached responses |
| `IDEMPOTENCY_REAPER_INTERVAL` | 60s | Cleanup interval for expired keys |
| `IDEMPOTENCY_REAPER_RETENTION_DAYS` | 7 | Days before soft-deleting records |
| `IDEMPOTENCY_MAX_KEY_LENGTH` | 128 | Max characters for idempotency key |

**Permissions:**
| Permission | Resource | Action | Description |
|-----------|----------|--------|-------------|
| `idempotency:view` | idempotency | view | List and view keys |
| `idempotency:manage` | idempotency | manage | Delete keys; trigger cleanup |

**Startup Wiring:**
```go
// Idempotency service + middleware (cmd/api/main.go)
idempotencyRepo := repository.NewIdempotencyKeyRepository(db)
idempotencyService := service.NewIdempotencyService(
    idempotencyRepo, cacheDriver, auditService, enforcer, slog.Default(), cfg.Idempotency,
)
idempotencyHandler := handler.NewIdempotencyHandler(idempotencyService, auditService, enforcer)
idempotencyHandler.RegisterRoutes(v1, jwtSecret)
idempotencyService.StartReaper(ctx)
server.SetIdempotencyService(idempotencyService)
idempotencyService.StartReaper(ctx)

// Graceful shutdown order:
// server → eventBus → activityReaper → analyticsReaper → idempotencyService → workers → enforcer → db → redis
```

**Design Decisions:**
- `cache.Driver` extended with `SetNX` method (all 3 backends: Redis, Memory, Noop)
- Middleware wraps `echo.Response` to capture status, body, and replay headers
- `replayHeaders` allowlist: Content-Type, Content-Encoding, Content-Length, Location, X-Request-Id, Retry-After
- Two Redis keys per request: `idem:{orgID}:{userID}:{method}:{path}:{key}:lock` (5min TTL) and `:record` (24h TTL)
- 4KB Redis cache threshold; larger responses store reference only (re-fetch from DB)
- Goroutine for DB write after Redis cache (fire-and-forget, fail-open); panic recovery in storeResult
- Audit logging on Delete and TriggerCleanup (handler-level)
- `CleanupExpired` uses soft-delete via `deleted_at` (not hard delete)
- `RequirePermission(enforcer, resource, action)` returns `echo.MiddlewareFunc`
- Handler-level permission enforcement only — IdempotencyService does NOT call enforcer.Enforce()
- Idempotency-Key header validation: max 128 chars, `^[a-zA-Z0-9_-]+$`
- Fail-open on Redis errors: middleware proceeds without idempotency guarantee
- 409 Conflict + Retry-After header for in-flight duplicate requests

---

## RATE LIMITING TIERS FEATURE

### 023-rate-limit-tiers: Per-Plan Rate Limiting

The rate limiting tiers system enables different API rate limits per organization plan (free, pro, enterprise), supporting SaaS monetization.

**Architecture:**
```
Request → Recover → RequestID → StructuredLogging → CORS → RateLimit(global, IP, public-only) → JWT → ExtractOrganizationID → PlanAwareRateLimiter → Permission → Audit → Handler
                                                              │                                               │
                                                              ▼                                               ▼
                                                    Global IP limiter (public routes)          Per-org plan-based limiter (authenticated routes)
                                                          - 100 req/min/IP                         - Free: 100 req/60s
                                                          - Skips authenticated routes              - Pro: 1000 req/3600s
                                                                                                     - Enterprise: unlimited
```

**Key Components:**
- **Domain**: `internal/domain/rate_limit_plan.go` - RateLimitPlan entity + DTOs + IsUnlimited helper + event constants
- **Config**: `internal/config/rate_limit_plan.go` - RateLimitPlanConfig struct with environment variable defaults
- **Cache extension**: `internal/cache/cache.go` - `IncrBy(ctx, key, value, ttlSeconds) (int64, error)` added to Driver interface
- **Cache implementations**: `redis.go` (Lua script: INCRBY + conditional EXPIRE), `memory.go` (mutex+map), `noop.go` (returns 1, fail-open)
- **Repository**: `internal/repository/rate_limit_plan.go` - 8-method interface + GORM implementation
- **Service**: `internal/service/rate_limit_plan.go` - CRUD + cache-backed GetPlanByID/GetPlanByOrgID + GetUsageByOrgID + cache invalidation + EventBus + audit logging
- **Middleware (plan-aware)**: `internal/http/middleware/plan_aware_rate_limit.go` - Per-org limiter: org lookup → IncrBy → header set → 429/allow; fail-open on all errors
- **Middleware (global update)**: `internal/http/middleware/rate_limit.go` - AuthenticatedSkipper added so global IP limiter only applies to public routes
- **Handler**: `internal/http/handler/rate_limit_plan.go` - 6 HTTP endpoints + audit logging
- **Request DTOs**: `internal/http/request/rate_limit_plan.go` - Create/Update/List with validation
- **Organization update**: `internal/service/organization.go` - RateLimitPlanID support + cache invalidation on plan change
- **Organization request**: `internal/http/request/organization.go` - RateLimitPlanID in Create/Update DTOs
- **DI wiring**: `cmd/api/main.go` (repo, service, middleware, handler); `internal/http/server.go` (route registration, dual limiter setup)
- **Permissions**: `config/permissions.yaml` - rate_limit_plan:view, rate_limit_plan:manage
- **Migrations**: `migrations/000029_create_rate_limit_plans.up.sql` (table + 3 seeded plans + trigger), `migrations/000030_add_rate_limit_plan_to_organizations.up.sql` (FK column + index)

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| POST | `/api/v1/rate-limit-plans` | rate_limit_plan:manage | Create plan |
| GET | `/api/v1/rate-limit-plans` | rate_limit_plan:view | List plans |
| GET | `/api/v1/rate-limit-plans/:id` | rate_limit_plan:view | Get plan |
| PUT | `/api/v1/rate-limit-plans/:id` | rate_limit_plan:manage | Update plan |
| DELETE | `/api/v1/rate-limit-plans/:id` | rate_limit_plan:manage | Soft-delete plan (non-system only) |
| GET | `/api/v1/rate-limit/usage` | (authenticated) | Current org's rate limit usage |

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `RATE_LIMIT_PLAN_CACHE_TTL` | 300s | Cache TTL for plan lookups |
| `RATE_LIMIT_PLAN_PAGE_SIZE` | 20 | Default pagination page size |
| `RATE_LIMIT_PLAN_MAX_PAGE_SIZE` | 100 | Maximum pagination page size |
| `RATE_LIMIT_PLAN_DEFAULT_FREE_PLAN_ID` | `a0000000-0000-0000-0000-000000000001` | UUID of the default free plan |
| `RATE_LIMIT_PLAN_DEFAULT_PRO_PLAN_ID` | `a0000000-0000-0000-0000-000000000002` | UUID of the default pro plan |
| `RATE_LIMIT_PLAN_DEFAULT_ENTERPRISE_PLAN_ID` | `a0000000-0000-0000-0000-000000000003` | UUID of the default enterprise plan |

**Permissions:**
| Permission | Resource | Action | Description |
|-----------|----------|--------|-------------|
| `rate_limit_plan:view` | rate_limit_plan | view | View rate limit plans |
| `rate_limit_plan:manage` | rate_limit_plan | manage | Create, update, delete plans |

**Startup Wiring (cmd/api/main.go):**
```go
rateLimitPlanRepo := repository.NewRateLimitPlanRepository(db)
rateLimitPlanService := service.NewRateLimitPlanService(
    rateLimitPlanRepo, orgRepo, cacheDriver, auditService, &cfg.RateLimitPlan, slog.Default(),
)
rateLimitPlanHandler := handler.NewRateLimitPlanHandler(rateLimitPlanService, auditService, enforcer)
rateLimitPlanHandler.RegisterRoutes(v1, jwtSecret)

planAwareLimiter := middleware.NewPlanAwareRateLimiter(rateLimitPlanService, cacheDriver, slog.Default())
s.SetRateLimitPlanService(rateLimitPlanService)
s.SetPlanAwareRateLimiter(planAwareLimiter)

// Dual limiter: global IP limiter (public-only) + plan-aware limiter (authenticated)
// Applied in server.go: rateLimiter with AuthenticatedSkipper + planAwareLimiter on protected group
```

**Design Decisions:**
- **Per-org shared pool** (not per-user): Rate limit key format `ratelimit:plan:{orgID}` — all users in an org share the same counter
- **Atomic counter via IncrBy**: Added to `cache.Driver`; Redis uses Lua script (INCRBY + conditional EXPIRE); Memory uses mutex+map; Noop returns 1 (fail-open)
- **NOT NULL with default FK**: `RateLimitPlanID` on Organization references "free" plan UUID `a0000000-...0001`; new orgs default to free tier
- **Dual limiter coexistence**: Global IP limiter (AuthenticatedSkipper → public routes only); PlanAwareRateLimiter (authenticated routes after JWT + org context)
- **Plan metadata caching**: Redis 300s TTL; keys `ratelimit:plan_config:{planID}` and `ratelimit:orgplan:{orgID}`; invalidation on mutation
- **Organization plan assignment**: `UpdateOrganization` accepts optional `rate_limit_plan_id`; `ratelimit:orgplan:{orgID}` cache invalidated on change
- **Fail-open on all errors**: Cache/Redis errors, plan lookup failures → request allowed
- **Audit vs operational logging**: Mutations via AuditService; 429 events via slog
- **Window semantics**: TTL-based from first request; plan changes take effect on next window
- **System plan protection**: Plans with `is_system=true` cannot be deleted

---

## GDPR DATA EXPORT FEATURE

### 025-gdpr-data-export: Right of Portability

The GDPR data export system enables users to request a full export of their personal data (Article 20 Right of Portability), with one-active-export-per-user constraint, 7-day TTL, 100MB size limit, and admin oversight.

**Architecture:**
```
User → POST /me/data-export → GDPRDataExportService.RequestExport()
                                     → Check HasActiveExport (409 if active)
                                     → Create ExportJob(format=gdpr_json, TTL=7d)
                                     → Audit + EventBus(data_export.requested)
User → GET /me/data-export/:id/download → GDPRDataExportService.DownloadExport()
                                            → Ownership check (403 if not owner)
                                            → Status check (409 if not completed)
                                            → Expiry check (410 if expired)
Admin → GET /data-export/admin/requests → GDPRDataExportService.ListAllExports()
Admin → POST /data-export/admin/cleanup → GDPRDataExportService.TriggerCleanup()
GDPRDataExportService.StartReaper() → ticker → recoverStuckExports() + cleanupExpiredExports()
```

**Key Components:**
- **Domain**: `internal/domain/data_export_request.go` - DTOs, event constants, ExportCancelled status, DataExportEvent.ToWebhookEvent()
- **Domain**: `internal/domain/export_job.go` - ProcessingStartedAt field added
- **Config**: `internal/config/gdpr_data_export.go` - GDPRDataExportConfig struct with env var defaults
- **Repository**: `internal/repository/data_export_request.go` - GDPRDataExportRepository interface + GORM impl
- **Service**: `internal/service/gdpr_data_export.go` - RequestExport, GetExport, ListExports, DownloadExport, CancelExport, ListAllExports, TriggerCleanup, StartReaper
- **Encoder**: `internal/service/format_gdpr_json.go` - GDPRJSONEncoder, LimitWriter (100MB)
- **Handler**: `internal/http/handler/gdpr_data_export.go` - 7 HTTP endpoints + permission-based route groups
- **Request DTOs**: `internal/http/request/gdpr_data_export.go` - DataExportRequestDTO, ListDataExportsQuery
- **Migration**: `migrations/000031_gdpr_data_export.up.sql` + `.down.sql`

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| POST | `/api/v1/me/data-export` | data_export:request | Request GDPR export (202 Accepted) |
| GET | `/api/v1/me/data-export` | data_export:download | List own exports |
| GET | `/api/v1/me/data-export/:id` | data_export:download | Get export status |
| GET | `/api/v1/me/data-export/:id/download` | data_export:download | Download completed export |
| DELETE | `/api/v1/me/data-export/:id` | data_export:request | Cancel queued/processing export |
| GET | `/api/v1/data-export/admin/requests` | data_export:manage | List all exports (admin) |
| POST | `/api/v1/data-export/admin/cleanup` | data_export:manage | Trigger cleanup (202 Accepted) |

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `GDPR_FILE_TTL` | 168h (7d) | Time before export files expire |
| `GDPR_MAX_FILE_SIZE` | 104857600 (100MB) | Maximum export file size in bytes |
| `GDPR_STUCK_TIMEOUT` | 5m | Time before resetting stuck processing exports |
| `GDPR_REAPER_INTERVAL` | 60s | Interval for reaper goroutine |
| `GDPR_RETENTION_DAYS` | 90 | Days before soft-deleting expired exports |
| `GDPR_DEFAULT_PAGE_SIZE` | 20 | Default pagination page size |
| `GDPR_MAX_PAGE_SIZE` | 100 | Maximum pagination page size |

**Permissions:**
| Permission | Resource | Action | Description |
|-----------|----------|--------|-------------|
| `data_export:request` | data_export | request | Request own data export |
| `data_export:download` | data_export | download | Download own data export |
| `data_export:manage` | data_export | manage | Manage all data exports (admin) |

**Startup Wiring (cmd/api/main.go):**
```go
gdprDataExportRepo := repository.NewGDPRDataExportRepository(db)
gdprExportJobRepo := repository.NewExportJobRepository(db)
gdprDataExportService := service.NewGDPRDataExportService(
    gdprExportJobRepo, gdprDataExportRepo, server.AuditService(), slog.Default(), cfg.GDPRDataExport,
)
server.SetGDPRDataExportService(gdprDataExportService)
gdprDataExportService.SetEventBus(eventBus)

// Reaper in background
gdprDataExportService.StartReaper(ctx)

// Graceful shutdown order:
// server → eventBus → activityReaper → analyticsReaper → idempotencyService → gdprDataExportService → workers → enforcer → db → redis
```

**Design Decisions:**
- **One-active-per-user**: Partial unique index `idx_export_jobs_one_active_per_user` on `(created_by) WHERE status IN ('queued', 'processing') AND deleted_at IS NULL`
- **7-day TTL**: GDPR exports expire after 7 days (vs 24h for data portability)
- **100MB size limit**: LimitWriter enforces max file size, returns ErrFileSizeExceeded
- **User-scoped**: Users can only access their own exports (ownership check in service), admins can see all
- **No admin download**: Admins cannot download user data files (GDPR privacy), only list and cleanup
- **ProcessingStartedAt**: New field on ExportJob for stuck-delivery recovery (reaper resets after StuckTimeout)
- **GDPRJSONEncoder**: Produces single structured JSON `{"export_metadata": {...}, "users": [...]}` (separate from existing NDJSON encoder)
- **Handler-level permissions**: Route groups use RequirePermission middleware; service does NOT hold enforcer
- **EventBus subscription**: Uses SetEventBus() setter pattern (same as WebhookService/ActivityService)
- **Reaper goroutine**: Runs stuck recovery + expired cleanup on separate tickers

---

## CIRCUIT BREAKER FEATURE

### 026-circuit-breaker: Circuit Breaker for Outbound HTTP Calls

The circuit breaker system protects outbound HTTP calls (SendGrid, webhooks, SES, S3) by wrapping them in a state machine that automatically opens (stops requests) when failures exceed a threshold, and transitions to half-open (limited probes) after a timeout.

**Architecture:**
```
Service calls → CircuitBreakerService.Execute(name, fn) → fn() (success/failure)
                     │                                       │
                     ├─ Closed: Allow all requests            ├─ Success: Reset consecutive failures
                     │  Track consecutive failures            │  HalfOpen → track consecutive successes
                     │  ≥ MaxFailures → Open                  │  ≥ SuccessThreshold → Closed
                     │                                       │
                     ├─ Open: Reject with CircuitOpenError    └─ Failure: Increment consecutive failures
                     │  Check timeout elapsed → HalfOpen         Closed → Open (≥ MaxFailures)
                     │                                           HalfOpen → Open (any failure)
                     │
                     └─ HalfOpen: Allow up to HalfOpenMax concurrent requests
                        Atomic counter via Redis IncrBy/DecrBy on cb:{name}:half_open

HTTP Client → CircuitBreakerService.NewHTTPClient(name, ssrfCfg) → SSRF-safe *http.Client
                     │                                       │
                     └─ circuitBreakerRoundTripper wraps inner transport
                        Do() → CircuitBreakerService.Execute(name, fn)
                        fn() = inner.RoundTrip(req)
                        5xx = failure, 4xx and below = success
```

**Key Components:**
| Component | File | Purpose |
|-----------|------|---------|
| **CircuitBreakerConfig** | `internal/config/circuit_breaker.go` | Env var config: MaxFailures=5, Timeout=30s, HalfOpenMax=3, SuccessThreshold=3, StateTTLSec=30, Names=[sendgrid,ses,s3,webhook] |
| **State + DTOs** | `internal/domain/circuit_breaker.go` | State type (closed/open/half_open), CircuitBreakerMetrics, CircuitBreakerStateChangedPayload, CircuitBreakerResponse/ListResponse/ResetResponse |
| **ErrCircuitOpen** | `pkg/errors/errors.go` | Sentinel error (CIRCUIT_OPEN, 503) + CircuitOpenError wrapper with BreakerName, State, Unwrap() |
| **CircuitBreakerService** | `internal/service/circuit_breaker.go` | State machine with Redis persistence, Execute(), GetBreaker(), ListBreakers(), ResetBreaker(), SetEventBus() |
| **circuitBreakerRoundTripper** | `internal/service/circuit_breaker_http_client.go` | http.RoundTripper wrapping SSRF-safe client with circuit breaker logic |
| **CircuitBreakerHandler** | `internal/http/handler/circuit_breaker.go` | 3 endpoints: List, GetByID, Reset + RequirePermission middleware |
| **Cache Touch()** | `internal/cache/cache.go`, `redis.go`, `memory.go`, `noop.go` | Touch() method for TTL refresh on state keys |

**Redis Key Structure:**
- `cb:{name}:state` — JSON-encoded state + metrics, TTL 30s (refreshed on every read/write via Touch())
- `cb:{name}:half_open` — Integer counter for concurrent half-open requests, TTL 30s (refreshed via IncrBy)

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| GET | `/api/v1/circuit-breakers` | circuit_breaker:view | List all circuit breakers |
| GET | `/api/v1/circuit-breakers/:name` | circuit_breaker:view | Get breaker by name |
| POST | `/api/v1/circuit-breakers/:name/reset` | circuit_breaker:manage | Reset breaker to Closed |

**State Machine Transitions:**
- **Closed → Open**: ConsecutiveFailures ≥ MaxFailures (default: 5)
- **Open → HalfOpen**: Timeout elapsed since LastStateChangeAt (default: 30s) — checked lazily on next Execute()
- **HalfOpen → Closed**: ConsecutiveSuccesses ≥ SuccessThreshold (default: 3)
- **HalfOpen → Open**: Any failure while in half-open state
- **Reset (admin)**: Force to Closed, clear all counters, emit state_changed event, audit log

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `CIRCUIT_BREAKER_ENABLED` | true | Enable/disable circuit breakers |
| `CIRCUIT_BREAKER_MAX_FAILURES` | 5 | Consecutive failures to open circuit |
| `CIRCUIT_BREAKER_TIMEOUT` | 30s | Duration before Open→HalfOpen |
| `CIRCUIT_BREAKER_HALF_OPEN_MAX` | 3 | Max concurrent requests in HalfOpen |
| `CIRCUIT_BREAKER_SUCCESS_THRESHOLD` | 3 | Successes needed to close from HalfOpen |
| `CIRCUIT_BREAKER_STATE_TTL_SEC` | 30 | Redis key TTL in seconds |
| `CIRCUIT_BREAKER_NAMES` | sendgrid,ses,s3,webhook | Pre-registered breaker names (comma-separated) |
| `CIRCUIT_BREAKER_HTTP_TIMEOUT` | 10s | Timeout for HTTP client wrapped by circuit breaker |
| `CIRCUIT_BREAKER_DEFAULT_PAGE_SIZE` | 20 | Default pagination page size |
| `CIRCUIT_BREAKER_MAX_PAGE_SIZE` | 100 | Maximum pagination page size |

**Permissions:**
| Permission | Resource | Action | Description |
|-----------|----------|--------|-------------|
| `circuit_breaker:view` | circuit_breaker | view | View circuit breaker states and metrics |
| `circuit_breaker:manage` | circuit_breaker | manage | Reset circuit breakers and manage configuration |

**Startup Wiring (cmd/api/main.go):**
```go
circuitBreakerService := service.NewCircuitBreakerService(
    cacheDriver, enforcer, server.AuditService(), cfg.CircuitBreaker, log,
)
server.SetCircuitBreakerService(circuitBreakerService)
circuitBreakerService.SetEventBus(eventBus)
```

**Design Decisions:**
- **No database table**: Circuit breaker state is Redis-backed, ephemeral — on restart, breakers default to Closed
- **Fail-open on Redis errors**: If Redis is unavailable, circuits remain in their last in-memory state; requests are allowed through
- **Lazy Open→HalfOpen transition**: Checked on next Execute() call, not via timer — no background goroutine needed
- **Atomic half-open counter**: Separate `cb:{name}:half_open` key with IncrBy/DecrBy prevents race conditions across instances
- **CircuitOpenError wraps ErrCircuitOpen**: `errors.Is(err, ErrCircuitOpen)` works because CircuitOpenError.Unwrap() returns ErrCircuitOpen
- **RoundTripper pattern**: circuitBreakerRoundTripper implements http.RoundTripper (not http.Client.Do), allowing NewHTTPClient() to return *http.Client with wrapped Transport
- **5xx = failure, 4xx = success**: Server errors (5xx) trip the circuit; client errors (4xx) do not
- **handler-level permissions**: Enforced via RequirePermission middleware in RegisterRoutes; service does NOT hold enforcer
- **EventBus subscription**: Uses SetEventBus() setter pattern (same as WebhookService/ActivityService)
- **No shutdown needed**: CircuitBreakerService has no background goroutines — state persistence is request-driven

---

## OPENTELEMETRY FEATURE

### 027-opentelemetry: OpenTelemetry Integration

Production-ready distributed tracing and Prometheus metrics via OpenTelemetry. W3C Trace Context propagation, middleware-only spans, dual-format trace ID transition, and unauthenticated /metrics endpoint.

**Architecture:**
```
Request → Recover → OTel(echo) → RequestID → StructuredLogging → CORS → RateLimit → JWT → Handler
                │                      │
                ▼                      ▼
         TracerProvider          extractTraceID():
         (AlwaysSample)           if OTel enabled:
         (OTLP HTTP)                → trace.SpanFromContext(ctx).SpanContext()
                                    → W3C trace_id (32 hex) + span_id (16 hex)
                                else:
                                    → uuid.New().String()
                                    → UUID format (36 chars)
                                both cases:
                                    → also emit legacy_trace_id for transition

Prometheus /metrics (root level) ← MeterProvider (Prometheus exporter)
  separate from /api/v1/analytics/metrics (analytics)
```

**Key Components:**

| Component | File | Purpose |
|-----------|------|---------|
| `OTelConfig` | `internal/config/telemetry.go` | Viper config struct with `TELEMETRY_` prefix env vars |
| `InitTracerProvider` | `internal/telemetry/provider.go` | TracerProvider with AlwaysSample, BatchProcessor, OTLP HTTP, Resource attributes |
| `InitMeterProvider` | `internal/telemetry/provider.go` | MeterProvider with Prometheus exporter, Resource attributes |
| `OTelTracerMiddleware` | `internal/http/middleware/telemetry.go` | otelecho v4 middleware, skip /healthz /readyz /metrics |
| `RegisterHTTPMetrics` | `internal/telemetry/metrics.go` | HTTP server metrics via MeterProvider |
| `extractTraceID` | `internal/http/middleware/structured_logging.go` | W3C trace_id + span_id + legacy_trace_id when OTel enabled; UUID when disabled |
| Context helpers | `internal/logger/context.go` | WithSpanID, GetSpanID, WithLegacyTraceID, GetLegacyTraceID |
| Shutdown | `cmd/api/main.go` | Independent 5s timeout for TracerProvider/MeterProvider |

**Middleware Order (CRITICAL):**
```
Recover → OTel → RequestID → StructuredLogging → CORS → RateLimit
```
OTel must be BEFORE RequestID to capture the full request lifecycle in the span.

**Dual-Format Trace ID Transition:**
- When OTel enabled: `trace_id` = W3C 32-char hex, `span_id` = 16-char hex, `legacy_trace_id` = UUID 36-char
- When OTel disabled: `trace_id` = UUID 36-char, `legacy_trace_id` = same UUID, `span_id` = empty
- `legacy_trace_id` will be removed in a future release after downstream consumers migrate

**Configuration (Environment Variables):**
| Variable | Default | Description |
|----------|---------|-------------|
| `TELEMETRY_TRACES_ENABLED` | false | Enable/disable distributed tracing |
| `TELEMETRY_METRICS_ENABLED` | false | Enable/disable Prometheus metrics |
| `TELEMETRY_OTLP_ENDPOINT` | localhost:4318 | OTLP HTTP exporter endpoint |
| `TELEMETRY_SERVICE_NAME` | go-api | Resource attribute: service.name |
| `TELEMETRY_SERVICE_VERSION` | (build info) | Resource attribute: service.version |
| `TELEMETRY_SERVICE_NAMESPACE` | (empty) | Resource attribute: service.namespace |
| `TELEMETRY_DEPLOYMENT_ENV` | (empty) | Resource attribute: deployment.environment |
| `TELEMETRY_SHUTDOWN_TIMEOUT` | 5s | Independent timeout for provider shutdown |
| `TELEMETRY_HTTP_CLIENT_TIMEOUT` | 10s | OTLP HTTP client timeout |
| `TELEMETRY_METRICS_PATH` | /metrics | Prometheus metrics endpoint path |

**Endpoints:**
| Method | Path | Auth | Description |
|--------|------|------|-------------|
| GET | `/metrics` | None | Prometheus metrics (root level, NOT /api/v1/) |

**Shutdown Sequence (updated):**
```
server → eventBus → activityReaper → analyticsReaper → idempotencyService → gdprService →
emailWorker → webhookWorker → exportWorker → importWorker → aggregationWorker →
TracerProvider.Shutdown(5s) → MeterProvider.Shutdown(5s) → enforcer → db → redis
```

**Key Design Decisions:**
- Use `go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho` (v4) — NOT `labstack/echo-opentelemetry` (v5 only)
- Manual span context extraction for logging — NOT otelslog bridge (avoids dual trace_id field injection)
- Dual-format transition: emit both W3C trace_id and legacy_trace_id; remove legacy_trace_id in future release
- Root-level `/metrics` for Prometheus (separate from `/api/v1/analytics/metrics` for analytics)
- Independent 5s shutdown timeout, NOT sharing app's 30s graceful shutdown context
- W3C propagator registered: `otel.SetTextMapPropagator(propagation.TraceContext{})`
- Resource attributes include `service.name` and `service.version` at minimum
- `TELEMETRY_` prefix for env vars (avoids conflict with OTel SDK `OTEL_` reserved vars)
- OTLP exporter does NOT use SSRF-safe transport (goes to trusted collector)

---

## SCHEDULED TASKS FEATURE

### 030-scheduled-tasks: Scheduled Tasks & Recurring Jobs

Cron-based background task execution system that evaluates task schedules, dispatches due tasks to the EventBus/job runner, and tracks task execution history.

**Architecture:**
```
SchedulerEngine.Start() → ticker (1m) → FindDueTasks(now)
                                             → EventBus.Publish(scheduler.task.executed)
                                             → calculate NextRunAt (robfig/cron/v3)
                                             → repo.Update(task)
```

**Key Components:**
- **Domain**: `internal/domain/scheduled_task.go`, `internal/domain/scheduler_events.go`
- **Repository**: `internal/repository/scheduled_task.go` — CRUD + `FindDueTasks`
- **Service**: `internal/service/scheduler.go` — `ScheduledTaskService` with cron evaluation and audit logging
- **Engine**: `internal/service/scheduler_engine.go` — Background loop finding due tasks and advancing next_run_at
- **Handler**: `internal/http/handler/scheduler.go` — 6 endpoints (Create, List, Get, Update, SoftDelete, Trigger)
- **Config**: `internal/config/scheduler.go` — `SchedulerConfig` (EngineInterval, DefaultPageSize, MaxPageSize)
- **Migration**: `migrations/000036_scheduled_tasks.up.sql` + `.down.sql`

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| POST | `/api/v1/scheduled-tasks` | `scheduler:manage` | Create scheduled task |
| GET | `/api/v1/scheduled-tasks` | `scheduler:view` | List scheduled tasks (paginated) |
| GET | `/api/v1/scheduled-tasks/:id` | `scheduler:view` | Get scheduled task by ID |
| PUT | `/api/v1/scheduled-tasks/:id` | `scheduler:manage` | Update scheduled task |
| DELETE | `/api/v1/scheduled-tasks/:id` | `scheduler:manage` | Soft-delete scheduled task |
| POST | `/api/v1/scheduled-tasks/:id/trigger` | `scheduler:trigger` | Manually trigger task (202 Accepted) |

---

## SOFT DELETE RECOVERY FEATURE

### 031-soft-delete-recovery: Centralized Admin Undo

Centralized administrative recovery system for listing and restoring soft-deleted entities across all domains.

**Key Components:**
- **Registry**: `internal/repository/recovery_registry.go` — `RecoverableRepository` interface + `RecoveryRegistry`
- **Domain Adapters**: `UserRepository`, `OrganizationRepository`, `ScheduledTaskRepository` implement `RecoverableRepository` with `db.Unscoped()`
- **Service**: `internal/service/recovery.go` — `RecoveryService`: `ListDeleted`, `RestoreDeleted` + audit logging
- **Handler**: `internal/http/handler/recovery.go` — 2 endpoints
- **Permissions**: `recovery:view`, `recovery:manage`

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| GET | `/api/v1/recovery/:resource_type` | `recovery:view` | List soft-deleted resources |
| POST | `/api/v1/recovery/:resource_type/:id/restore` | `recovery:manage` | Restore soft-deleted resource |

---

## BULK OPERATIONS API FEATURE

### 032-bulk-operations: Asynchronous Bulk Operations API

High-efficiency asynchronous batch create/update/delete system supporting partial success semantics, tracking, and cancellation.

**Key Components:**
- **Domain**: `internal/domain/bulk_operation.go` — `BulkOperation` entity, status constants, `BulkItemResult`
- **Registry**: `internal/service/bulk_registry.go` — `BulkRegistry` mapping resource types to `BulkHandler`
- **Worker**: `internal/service/bulk_worker.go` — `BulkJobHandler` processing `"bulk_processing"` jobs
- **Repository**: `internal/repository/bulk_operation.go` — CRUD + progress tracking
- **Service**: `internal/service/bulk_operation.go` — `BulkOperationService`: `Submit`, `List`, `Get`, `Cancel` + EventBus
- **Handler**: `internal/http/handler/bulk_operation.go` — 4 endpoints
- **Config**: `internal/config/bulk.go` — `BulkConfig` (MaxBatchSize)
- **Migration**: `migrations/000037_bulk_operations.up.sql` + `.down.sql`

**Endpoints:**
| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| POST | `/api/v1/bulk/:resource_type` | `bulk:create` | Submit bulk operation (202 Accepted) |
| GET | `/api/v1/bulk` | `bulk:view` | List user's bulk operations |
| GET | `/api/v1/bulk/:id` | `bulk:view` | Get bulk operation status |
| POST | `/api/v1/bulk/:id/cancel` | `bulk:cancel` | Cancel in-progress bulk operation |

---

## MANDATORY SKILLS

> ⚠️ **🔴 MANDATORY - EVERY SESSION MUST LOAD THESE SKILLS AT STARTUP. NO EXCEPTIONS.**
>
> The authoritative workflow lives in the **global AGENTS.md** (`~/.config/opencode/AGENTS.md`).
> See [Token-Efficient Workflow](#token-efficient-workflow--mandatory-for-all-projects) for the complete decision tree, anti-patterns, and CLI reference.

**Session startup (no exceptions):**
```bash
skill(name="mempalace") + skill(name="code-review-graph") + skill(name="graphify")
mempalace_mempalace_status()                    # Load context
code-review-graph_list_graph_stats_tool()        # Check graph health
task(load_skills=["mempalace","code-review-graph","graphify"], ...)  # ALWAYS
```

**Project-specific notes:**
- graphify graph: `graphify-out/graph.json` (13909 nodes, 22892 edges, 994 communities)
- graphify semantic re-extraction: `OLLAMA_API_KEY=local graphify extract . --backend ollama --model minimax-m2.7:cloud --max-concurrency 3`
- code-review-graph: 6455 nodes, 94019 edges, 23 communities, 213 flows (0 embeddings)
- mempalace wing: `go_api` (8046 drawers)