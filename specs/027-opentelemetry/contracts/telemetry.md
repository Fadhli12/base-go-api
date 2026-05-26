# Contracts: OpenTelemetry Integration

## internal/telemetry/provider.go

### InitTracerProvider

```go
// InitTracerProvider creates and configures an OpenTelemetry TracerProvider.
// Returns the provider for lifecycle management (shutdown).
// When OTLPEndpoint is unreachable, logs a warning and returns a no-op provider.
// Registers W3C TraceContext propagator globally.
func InitTracerProvider(cfg config.OTelConfig) (*sdktrace.TracerProvider, error)
```

**Behavior**:
- Creates OTLP HTTP exporter pointing to `cfg.OTLPEndpoint`
- Creates Resource with `service.name`, `service.version`, `service.namespace`, `deployment.environment`
- Creates TracerProvider with `AlwaysSample()` sampler and `WithBatcher()` processor
- Registers `propagation.TraceContext{}` globally via `otel.SetTextMapPropagator()`
- Sets global TracerProvider via `otel.SetTracerProvider()`
- On exporter creation failure: logs warning, returns no-op provider (fail-open)

### InitMeterProvider

```go
// InitMeterProvider creates and configures an OpenTelemetry MeterProvider with Prometheus exporter.
// Returns the provider and exporter for lifecycle management and endpoint registration.
func InitMeterProvider(cfg config.OTelConfig) (*sdkmetric.MeterProvider, *prometheus.Exporter, error)
```

**Behavior**:
- Creates Prometheus exporter
- Creates Resource (same as TracerProvider for consistency)
- Creates MeterProvider with Prometheus reader
- Sets global MeterProvider via `otel.SetMeterProvider()`
- On failure: logs warning, returns nil (fail-open, metrics disabled)

### ShutdownTracerProvider

```go
// ShutdownTracerProvider gracefully shuts down the TracerProvider with independent timeout.
// Uses context.Background() with configured ShutdownTimeout (default 5s).
// Must be called AFTER workers stop (they may still emit spans) but BEFORE DB/Redis close.
func ShutdownTracerProvider(tp *sdktrace.TracerProvider, timeout time.Duration)
```

### ShutdownMeterProvider

```go
// ShutdownMeterProvider gracefully shuts down the MeterProvider with independent timeout.
func ShutdownMeterProvider(mp *sdkmetric.MeterProvider, timeout time.Duration)
```

## internal/telemetry/metrics.go

### RegisterHTTPMetrics

```go
// RegisterHTTPMetrics registers standard HTTP server metrics on the MeterProvider.
// Creates:
// - http.server.request_duration (histogram: method, route, status_code)
// - http.server.active_requests (updown gauge: method, route)
// - http.server.request_count (counter: method, route, status_code)
func RegisterHTTPMetrics(mp metric.MeterProvider) error
```

**Note**: The `otelecho` middleware automatically creates HTTP metrics. This function may not be needed if `otelecho` handles all metrics collection. Verify during implementation.

## internal/http/middleware/telemetry.go

### OTelTracerMiddleware

```go
// OTelTracerMiddleware creates an Echo middleware that creates a root span for each request.
// Uses otelecho.Middleware with project-specific configuration.
// Skips /healthz, /readyz, /metrics paths to avoid noise in traces.
func OTelTracerMiddleware(tp trace.TracerProvider) echo.MiddlewareFunc
```

**Behavior**:
- Wraps `otelecho.Middleware("go-api", otelecho.WithTracerProvider(tp))`
- Adds filter to skip `/healthz`, `/readyz`, `/metrics` paths
- Records span attributes: method, path, route, status_code, user_agent
- Records span errors for 5xx responses
- Propagates `traceparent` header from incoming requests (via registered propagator)

### IsOTelTracingEnabled

```go
// IsOTelTracingEnabled returns whether OpenTelemetry tracing is active.
// Used by structured_logging.go to decide trace_id extraction strategy.
func IsOTelTracingEnabled() bool
```

**Note**: This should check if a TracerProvider is set (not just config). Consider storing the enabled state in a package-level variable set during initialization rather than using `otel.GetTracerProvider()` which returns a non-nil no-op provider.

## internal/http/middleware/structured_logging.go

### extractTraceID (MODIFIED)

```go
// extractTraceID extracts trace identifiers from the context.
// When OTel tracing is enabled:
//   - trace_id: W3C format (32-char lowercase hex) from span context
//   - span_id: hex format (16-char) from span context
//   - legacy_trace_id: UUID format (36-char with hyphens) for backward compatibility
// When OTel tracing is disabled:
//   - trace_id: UUID format (36-char with hyphens) - current behavior
//   - span_id: empty string
//   - legacy_trace_id: same as trace_id (UUID)
func extractTraceID(ctx context.Context) (traceID, spanID, legacyTraceID string)
```

**Contract**:
- Always returns 3 values
- When OTel enabled and valid span exists: W3C trace_id, hex span_id, UUID legacy_trace_id
- When OTel disabled or no valid span: UUID trace_id, empty span_id, UUID legacy_trace_id (same as trace_id)
- Must NOT use otelslog bridge
- Must call `trace.SpanFromContext(ctx)` and check `span.SpanContext().IsValid()`

### DefaultLoggingSkipper (VERIFIED)

```go
// DefaultLoggingSkipper skips logging for health/metrics paths.
// Already includes /healthz, /readyz, /metrics.
// After OTel: also skips root-level /metrics (Prometheus endpoint).
// The existing skipper pattern matches paths starting with these prefixes,
// so both /metrics and /api/v1/analytics/metrics are skipped.
func DefaultLoggingSkipper(c echo.Context) bool
```

## internal/logger/context.go

### ExtractContextFields (MODIFIED)

```go
// ExtractContextFields extracts request-scoped fields from context for structured logging.
// Returns Field slice including: request_id, trace_id, span_id, legacy_trace_id, user_id, org_id.
// When OTel is enabled: trace_id is W3C format, span_id is present.
// When OTel is disabled: trace_id and legacy_trace_id are UUID format, span_id is empty.
func ExtractContextFields(ctx context.Context) []logger.Field
```

**New constants**:
```go
const (
    TraceIDHeader      = "X-Trace-ID"       // existing
    SpanIDHeader       = "X-Span-ID"         // NEW
    LegacyTraceIDHeader = "X-Legacy-Trace-ID" // NEW
)
```

**New context helpers**:
```go
func WithSpanID(ctx context.Context, spanID string) context.Context
func GetSpanID(ctx context.Context) string
func WithLegacyTraceID(ctx context.Context, legacyTraceID string) context.Context
func GetLegacyTraceID(ctx context.Context) string
```

## internal/http/server.go

### NewServer (MODIFIED)

New parameters or fields:
- `TracerProvider *sdktrace.TracerProvider` (nil when tracing disabled)
- `PromExporter *prometheus.Exporter` (nil when metrics disabled)
- `OTelCfg config.OTelConfig`

Middleware chain insertion:
```go
// After Recover, before RequestID
if tracerProvider != nil {
    s.echo.Use(telemetry.OTelTracerMiddleware(tracerProvider))
}
```

Route registration:
```go
// Root-level Prometheus metrics (separate from /api/v1/analytics/metrics)
if promExporter != nil {
    s.echo.GET(cfg.OTel.MetricsPath, echo.WrapHandler(promHandler))
}
```

## cmd/api/main.go

### runServer (MODIFIED)

Insert between config parsing and server creation:
```go
// OpenTelemetry initialization
var tracerProvider *sdktrace.TracerProvider
var meterProvider *sdkmetric.MeterProvider
var promExporter *prometheus.Exporter

if cfg.OTel.TracesEnabled {
    tp, err := telemetry.InitTracerProvider(cfg.OTel)
    if err != nil {
        slog.Warn("failed to initialize trace provider, tracing disabled", "error", err)
    } else {
        tracerProvider = tp
    }
}

if cfg.OTel.MetricsEnabled {
    mp, pe, err := telemetry.InitMeterProvider(cfg.OTel)
    if err != nil {
        slog.Warn("failed to initialize meter provider, metrics disabled", "error", err)
    } else {
        meterProvider = mp
        promExporter = pe
    }
}
```

### gracefulShutdown (MODIFIED)

Insert between workers and enforcer:
```go
// OTel shutdown with independent timeout
if tracerProvider != nil {
    telemetry.ShutdownTracerProvider(tracerProvider, cfg.OTel.ShutdownTimeout)
}
if meterProvider != nil {
    telemetry.ShutdownMeterProvider(meterProvider, cfg.OTel.ShutdownTimeout)
}
```