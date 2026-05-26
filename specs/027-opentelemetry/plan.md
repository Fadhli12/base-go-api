# Implementation Plan: OpenTelemetry Integration

**Feature Branch**: `027-opentelemetry`
**Status**: Planning
**Based on**: `specs/027-opentelemetry/spec.md` (with Metis+Momus review corrections)

## Architecture Overview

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

## Phase 1: Config + Dependencies

**Files to create/modify**: `internal/config/telemetry.go`, `go.mod`, `go.sum`

### 1.1 Create OTelConfig

Create `internal/config/telemetry.go` following the `circuit_breaker.go` pattern:

```go
type OTelConfig struct {
    TracesEnabled        bool          `mapstructure:"TELEMETRY_TRACES_ENABLED"`
    MetricsEnabled       bool          `mapstructure:"TELEMETRY_METRICS_ENABLED"`
    OTLPEndpoint         string        `mapstructure:"TELEMETRY_OTLP_ENDPOINT"`
    ServiceName          string        `mapstructure:"TELEMETRY_SERVICE_NAME"`
    ServiceVersion       string        `mapstructure:"TELEMETRY_SERVICE_VERSION"`
    ServiceNamespace     string        `mapstructure:"TELEMETRY_SERVICE_NAMESPACE"`
    DeploymentEnv        string        `mapstructure:"TELEMETRY_DEPLOYMENT_ENV"`
    ShutdownTimeout      time.Duration `mapstructure:"TELEMETRY_SHUTDOWN_TIMEOUT"`
    HTTPClientTimeout    time.Duration `mapstructure:"TELEMETRY_HTTP_CLIENT_TIMEOUT"`
    MetricsPath          string        `mapstructure:"TELEMETRY_METRICS_PATH"`
}
```

- `DefaultOTelConfig()` returns sensible defaults (traces disabled, metrics disabled, endpoint "localhost:4318", service name "go-api", shutdown 5s)
- `parseOTelConfig()` reads from Viper with `TELEMETRY_` prefix (NOT `OTEL_` — conflicts with SDK)
- Wire into main `Config` struct: add `OTel OTelConfig` field

### 1.2 Add Dependencies

```bash
go get go.opentelemetry.io/otel v1.43.0
go get go.opentelemetry.io/otel/sdk
go get go.opentelemetry.io/otel/sdk/metric
go get go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp
go get go.opentelemetry.io/otel/exporters/prometheus v0.65.0
go get go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho
go get go.opentelemetry.io/contrib/propagators/b3  # future use, not registered yet
```

**CRITICAL**: Use `go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho` — NOT `labstack/echo-opentelemetry` (Echo v5 only).

### 1.3 Verification

- `go build ./...` compiles without errors
- Config loads from env vars with defaults
- Existing tests pass unchanged

---

## Phase 2: Trace Provider + Middleware + Logging Integration

**Files to create/modify**: `internal/telemetry/tracer.go`, `internal/telemetry/provider.go`, `internal/http/middleware/telemetry.go`, `internal/http/middleware/structured_logging.go`, `internal/http/server.go`, `internal/logger/context.go`

### 2.1 Create Telemetry Provider

Create `internal/telemetry/provider.go`:

- `InitTracerProvider(cfg OTelConfig) (*sdktrace.TracerProvider, error)` — creates TracerProvider with:
  - `resource.New()` with `service.name`, `service.version`, `service.namespace`, `deployment.environment` attributes
  - `AlwaysSample()` sampler
  - `WithBatchProcessor()` for async export
  - OTLP HTTP exporter (graceful no-op if endpoint unavailable, log warning)
  - Register W3C propagator: `otel.SetTextMapPropagator(propagation.TraceContext{})`
- `InitMeterProvider(cfg OTelConfig) (*sdkmetric.MeterProvider, error)` — creates MeterProvider with Prometheus exporter
- `ShutdownTracerProvider(ctx context.Context, tp *sdktrace.TracerProvider)` — with independent timeout
- `ShutdownMeterProvider(ctx context.Context, mp *sdkmetric.MeterProvider)` — with independent timeout

### 2.2 Create OTel Middleware

Create `internal/http/middleware/telemetry.go`:

- `OTelTracerMiddleware(tp trace.TracerProvider) echo.MiddlewareFunc` — wraps `otelecho.Middleware` with project-specific options
- Conditional registration: only if `cfg.OTel.TracesEnabled`
- Span name: use HTTP method + route pattern (not raw path)
- Filter options: skip `/healthz`, `/readyz`, `/metrics` paths

### 2.3 Modify Middleware Order in server.go

Current order (from `server.go:108-130`):
```
Recover → RequestID → StructuredLogging → CORS → RateLimit
```

New order:
```
Recover → OTel → RequestID → StructuredLogging → CORS → RateLimit
```

**Why**: OTel must wrap ALL downstream middleware to capture the full request lifecycle. Placing it before RequestID ensures the span includes request ID generation time.

### 2.4 Modify extractTraceID in structured_logging.go

Current implementation (line 275-281):
```go
traceID = uuid.New().String()  // UUID format: "550e8400-e29b-41d4-a716-446655440000"
```

New implementation:
```go
func extractTraceID(ctx context.Context) (traceID, spanID, legacyTraceID string) {
    if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
        sc := span.SpanContext()
        traceID = sc.TraceID().String()       // W3C: 32-char lowercase hex
        spanID = sc.SpanID().String()          // W3C: 16-char lowercase hex
        legacyTraceID = uuid.New().String()    // UUID: 36-char with hyphens
        return
    }
    // Fallback: OTel disabled, use current UUID behavior
    id := uuid.New().String()
    traceID = id
    legacyTraceID = id
    return
}
```

**Key decisions**:
- `legacy_trace_id` is ALWAYS emitted (both when OTel enabled and disabled) during transition period
- When OTel enabled: `trace_id` = W3C 32-char hex, `span_id` = 16-char hex, `legacy_trace_id` = UUID
- When OTel disabled: `trace_id` = UUID (32-char hex with hyphens removed? No — keep UUID format for backward compat), `legacy_trace_id` = same UUID, `span_id` = empty
- MUST NOT use otelslog bridge — manual extraction only
- Update `ExtractContextFields()` in `internal/logger/context.go` to include `span_id` and `legacy_trace_id`

### 2.5 Modify logger/context.go

- Add `SpanIDHeader = "X-Span-ID"` constant
- Add `LegacyTraceIDHeader = "X-Legacy-Trace-ID"` constant  
- Update `ExtractContextFields()` to extract and include `span_id` and `legacy_trace_id` from context
- Update `WithSpanID()` and `WithLegacyTraceID()` context helpers

### 2.6 Verification

- Unit test: `extractTraceID` returns W3C format when OTel span is valid, UUID format when disabled
- Unit test: `OTelTracerMiddleware` creates spans with correct attributes
- Integration test: request with `traceparent` header continues trace context
- Build passes, existing tests pass

---

## Phase 3: Metrics Provider + Prometheus Endpoint

**Files to create/modify**: `internal/telemetry/metrics.go`, `internal/http/server.go`

### 3.1 Create Metrics Provider

Create `internal/telemetry/metrics.go`:

- `InitMeterProvider(cfg OTelConfig) (*sdkmetric.MeterProvider, *prometheus.Exporter, error)` — creates MeterProvider with Prometheus exporter
- `RegisterHTTPMetrics(mp *sdkmetric.MeterProvider)` — registers standard HTTP server metrics:
  - `http.server.request_duration` (histogram by method, route, status_code)
  - `http.server.active_requests` (gauge)
  - `http.server.request_count` (counter by method, route, status_code)

### 3.2 Register /metrics Endpoint

In `server.go`:

```go
// Register Prometheus metrics endpoint at ROOT level (not under /api/v1/)
if cfg.OTel.MetricsEnabled {
    s.echo.GET(cfg.OTel.MetricsPath, echo.WrapHandler(promHandler))
}
```

- Path: `/metrics` at root level (NOT `/api/v1/metrics`)
- No authentication (like `/healthz`, `/readyz`)
- Only registered when `TELEMETRY_METRICS_ENABLED=true`

### 3.3 Update Logging Skipper

The existing `DefaultLoggingSkipper` in `structured_logging.go:39` already includes `/metrics` in its skip paths. Verify it covers ROOT `/metrics` (not just `/api/v1/metrics`). Update comment to clarify it covers BOTH endpoints.

### 3.4 Verification

- Integration test: `curl http://localhost:8080/metrics` returns Prometheus text format with `go_info` metric
- Integration test: `/metrics` requests do NOT appear in structured request logs
- Integration test: `/api/v1/analytics/metrics` still works independently (no route collision)
- Unit test: MeterProvider initializes Prometheus exporter correctly

---

## Phase 4: Lifecycle + Wiring

**Files to modify**: `cmd/api/main.go`, `internal/http/server.go`

### 4.1 Initialize Providers in main.go

Add after config parsing, before server creation:

```go
// OpenTelemetry initialization
var tracerProvider *sdktrace.TracerProvider
var meterProvider *sdkmetric.MeterProvider
var promExporter *prometheus.Exporter

if cfg.OTel.TracesEnabled {
    tracerProvider, err = telemetry.InitTracerProvider(cfg.OTel)
    if err != nil {
        slog.Warn("failed to initialize trace provider, tracing disabled", "error", err)
    }
}

if cfg.OTel.MetricsEnabled {
    meterProvider, promExporter, err = telemetry.InitMeterProvider(cfg.OTel)
    if err != nil {
        slog.Warn("failed to initialize meter provider, metrics disabled", "error", err)
    }
}
```

### 4.2 Register Middleware Chain in server.go

Insert OTel middleware into the correct position:

```go
// Middleware chain (order matters!)
s.echo.Use(middleware.Recover())
if tracerProvider != nil {
    s.echo.Use(telemetry.OTelTracerMiddleware(tracerProvider))
}
s.echo.Use(middleware.RequestID())
s.echo.Use(structuredLogging) // modified to extract OTel trace IDs
s.echo.Use(middleware.CORS())
s.echo.Use(rateLimiter)
```

### 4.3 Register /metrics Endpoint in server.go

```go
if promExporter != nil {
    s.echo.GET(cfg.OTel.MetricsPath, echo.WrapHandler(promHandler))
}
```

### 4.4 Add Graceful Shutdown Sequence

Insert between workers and enforcer in the shutdown sequence (lines 713-809):

```go
// OTel shutdown with independent timeout
if tracerProvider != nil {
    otelCtx, otelCancel := context.WithTimeout(context.Background(), cfg.OTel.ShutdownTimeout)
    defer otelCancel()
    if err := tracerProvider.Shutdown(otelCtx); err != nil {
        slog.Error("failed to shutdown trace provider", "error", err)
    }
    slog.Info("trace provider shut down")
}
if meterProvider != nil {
    otelCtx, otelCancel := context.WithTimeout(context.Background(), cfg.OTel.ShutdownTimeout)
    defer otelCancel()
    if err := meterProvider.Shutdown(otelCtx); err != nil {
        slog.Error("failed to shutdown meter provider", "error", err)
    }
    slog.Info("meter provider shut down")
}
```

**Shutdown order** (updated):
```
HTTP server → EventBus → ActivityReaper → AnalyticsReaper → IdempotencyReaper →
GDPRReaper → EmailWorker → WebhookWorker → ExportWorker → ImportWorker →
AggregationWorker → **TracerProvider.Shutdown** → **MeterProvider.Shutdown** →
Enforcer → DB → Redis
```

### 4.5 Update Health Check

Add telemetry status to `/readyz`:

```go
// In readiness check, add OTel provider status
if cfg.OTel.TracesEnabled && tracerProvider != nil {
    // TracerProvider is healthy
}
```

This is optional — not blocking. The health check should not fail if the OTLP collector is unreachable (fail-open design).

### 4.6 Verification

- Build: `go build ./...` compiles without errors
- Start server: `TELEMETRY_TRACES_ENABLED=true TELEMETRY_METRICS_ENABLED=true make serve`
- AC-001: `curl -v http://localhost:8080/api/v1/healthz 2>&1 | grep traceparent` — traceparent header present
- AC-002: Log output shows W3C trace_id (32 hex chars) when OTel enabled
- AC-003: `curl http://localhost:8080/metrics | grep go_info` — Prometheus format
- AC-004: `/metrics` request does NOT appear in structured logs
- AC-005: Send SIGTERM, verify OTel shutdown logged before DB close within 5s
- AC-006: `curl -H "traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" http://localhost:8080/api/v1/healthz` — continues trace
- AC-007: `TELEMETRY_TRACES_ENABLED=false TELEMETRY_METRICS_ENABLED=true` — no spans, metrics still work
- AC-008: Grep logs — exactly 1 `trace_id` field per line (no dual injection)
- AC-009: `curl http://localhost:8080/api/v1/analytics/metrics` — analytics endpoint unaffected

---

## Test Plan

### Unit Tests (per phase)

**Phase 2 Tests** (`internal/telemetry/provider_test.go`, `internal/http/middleware/telemetry_test.go`):

1. `TestExtractTraceID_OtelEnabled` — verify W3C format (32-char hex), span_id present, legacy_trace_id present
2. `TestExtractTraceID_OtelDisabled` — verify UUID format (36-char), span_id empty, legacy_trace_id = trace_id
3. `TestOTelTracerMiddleware_CreatesSpan` — verify span creation with correct attributes
4. `TestOTelTracerMiddleware_SkipsHealthz` — verify /healthz, /readyz, /metrics paths are not traced
5. `TestOTelTracerMiddleware_PropagatesTraceContext` — verify traceparent header continuation

**Phase 3 Tests** (`internal/telemetry/metrics_test.go`):

6. `TestMeterProvider_PrometheusExporter` — verify Prometheus format output
7. `TestMetricsEndpoint_NoAuth` — verify /metrics accessible without JWT
8. `TestMetricsEndpoint_SkippedInLogs` — verify /metrics requests not logged

**Phase 4 Tests** (`cmd/api/main_test.go` or integration):

9. `TestGracefulShutdown_OTelShutdownOrder` — verify OTel shutdown before DB, after workers
10. `TestOTelDisabled_NearZeroOverhead` — verify no spans/metrics when disabled

### Integration Tests

- Add `//go:build integration` tests in `tests/integration/` for full server lifecycle verification
- Test OTel provider initialization and shutdown with testcontainers

---

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `TELEMETRY_TRACES_ENABLED` | false | Enable/disable distributed tracing |
| `TELEMETRY_METRICS_ENABLED` | false | Enable/disable Prometheus metrics |
| `TELEMETRY_OTLP_ENDPOINT` | localhost:4318 | OTLP HTTP exporter endpoint |
| `TELEMETRY_SERVICE_NAME` | go-api | Resource attribute: service.name |
| `TELEMETRY_SERVICE_VERSION` | (from build info) | Resource attribute: service.version |
| `TELEMETRY_SERVICE_NAMESPACE` | (empty) | Resource attribute: service.namespace |
| `TELEMETRY_DEPLOYMENT_ENV` | (empty) | Resource attribute: deployment.environment |
| `TELEMETRY_SHUTDOWN_TIMEOUT` | 5s | Independent timeout for OTel provider shutdown |
| `TELEMETRY_HTTP_CLIENT_TIMEOUT` | 10s | OTLP HTTP client timeout |
| `TELEMETRY_METRICS_PATH` | /metrics | Path for Prometheus metrics endpoint |

---

## Key Design Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Echo OTel package | `otelecho` (contrib) | `labstack/echo-opentelemetry` is Echo v5 only; project uses v4 |
| Trace ID injection | Manual extraction from span context | otelslog bridge creates separate OTel log records; manual extraction avoids dual `trace_id` field |
| Trace ID format | Dual-format transition (W3C + legacy UUID) | Breaks no downstream consumers; `legacy_trace_id` field to be removed in future release |
| Middleware order | `Recover → OTel → RequestID → StructuredLogging` | OTel must wrap maximum middleware to capture full lifecycle |
| /metrics path | Root `/metrics` (not `/api/v1/metrics`) | Avoids collision with analytics endpoint; follows Prometheus convention |
| /metrics auth | Unauthenticated (public) | Follows standard Prometheus scraping pattern; matches /healthz, /readyz |
| Shutdown timeout | Independent 5s context | Prevents OTel from starving other cleanup in 30s graceful shutdown |
| OTLP endpoint | `localhost:4318` default | Standard OTLP HTTP port; configurable for production |
| Env var prefix | `TELEMETRY_` (not `OTEL_`) | Avoids conflicts with OpenTelemetry SDK reserved environment variables |
| SSRF wrapping | Not applied to OTLP exporter | Collector is trusted internal service; not user-facing |

---

## Out of Scope

- Manual child spans in service/repository layers
- otelslog bridge integration
- Circuit breaker metrics, cache metrics, DB pool metrics
- SSRF-safe transport for OTLP exporter
- Separate port for /metrics (production hardening, not blocking)
- Config hot-reload (requires restart)
- Database migrations (purely middleware/config/routing infrastructure)
- B3 trace propagation format
- `legacy_trace_id` removal (future release after consumer migration)