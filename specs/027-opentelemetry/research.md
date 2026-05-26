# Research: OpenTelemetry Go Integration

## Core Libraries

### OpenTelemetry SDK
- `go.opentelemetry.io/otel v1.43.0` — Core API and SDK
- `go.opentelemetry.io/otel/sdk` — TracerProvider, AlwaysSample, BatchSpanProcessor
- `go.opentelemetry.io/otel/sdk/metric` — MeterProvider
- `go.opentelemetry.io/otel/trace` — Trace context, SpanFromContext, SpanContext
- `go.opentelemetry.io/otel/propagation` — W3C TraceContext propagator
- `go.opentelemetry.io/otel/attribute` — Key-value attributes for spans/resources
- `go.opentelemetry.io/otel/codes` — Span status codes (Error, Ok, Unset)

### Exporters
- `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp` — OTLP HTTP trace exporter
- `go.opentelemetry.io/otel/exporters/prometheus v0.65.0` — Prometheus metrics exporter

### Echo v4 Integration
- `go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho` — Echo v4 middleware
- **NOT** `labstack/echo-opentelemetry` (Echo v5 only, incompatible)

### Propagation
- `go.opentelemetry.io/otel/propagation` — `propagation.TraceContext{}` for W3C format

## Key Patterns

### TracerProvider Initialization

```go
import (
    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/sdk/resource"
    sdktrace "go.opentelemetry.io/otel/sdk/trace"
    semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
    "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
    "go.opentelemetry.io/otel/propagation"
)

func InitTracerProvider(cfg config.OTelConfig) (*sdktrace.TracerProvider, error) {
    exporter, err := otlptracehttp.New(context.Background(),
        otlptracehttp.WithEndpoint(cfg.OTLPEndpoint),
        otlptracehttp.WithInsecure(), // for development
    )
    if err != nil {
        return nil, fmt.Errorf("creating OTLP trace exporter: %w", err)
    }

    res, err := resource.New(context.Background(),
        resource.WithAttributes(
            semconv.ServiceNameKey.String(cfg.ServiceName),
            semconv.ServiceVersionKey.String(cfg.ServiceVersion),
        ),
    )
    if err != nil {
        return nil, fmt.Errorf("creating OTel resource: %w", err)
    }

    tp := sdktrace.NewTracerProvider(
        sdktrace.WithSampler(sdktrace.AlwaysSample()),
        sdktrace.WithBatcher(exporter),
        sdktrace.WithResource(res),
    )

    otel.SetTextMapPropagator(propagation.TraceContext{})
    otel.SetTracerProvider(tp)

    return tp, nil
}
```

### Echo Middleware (v4)

```go
import (
    "github.com/labstack/echo/v4"
    "go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho"
)

func OTelTracerMiddleware(tp trace.TracerProvider) echo.MiddlewareFunc {
    return otelecho.Middleware("go-api", otelecho.WithTracerProvider(tp))
}
```

### Span Context Extraction for Logging

```go
import (
    "go.opentelemetry.io/otel/trace"
)

func extractTraceIDs(ctx context.Context) (traceID, spanID, legacyTraceID string) {
    span := trace.SpanFromContext(ctx)
    if span.SpanContext().IsValid() {
        sc := span.SpanContext()
        return sc.TraceID().String(), sc.SpanID().String(), uuid.New().String()
    }
    id := uuid.New().String()
    return id, "", id
}
```

### Prometheus Metrics Endpoint

```go
import (
    "go.opentelemetry.io/otel/exporters/prometheus"
    sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

func InitMeterProvider(cfg config.OTelConfig) (*sdkmetric.MeterProvider, *prometheus.Exporter, error) {
    exporter, err := prometheus.New()
    if err != nil {
        return nil, nil, fmt.Errorf("creating Prometheus exporter: %w", err)
    }

    mp := sdkmetric.NewMeterProvider(
        sdkmetric.WithReader(exporter),
        sdkmetric.WithResource(res), // same resource as tracer
    )

    return mp, exporter, nil
}
```

### Graceful Shutdown

```go
// Independent timeout — NOT shared with app's 30s context
func ShutdownTracerProvider(tp *sdktrace.TracerProvider) {
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    if err := tp.Shutdown(ctx); err != nil {
        slog.Error("failed to shutdown trace provider", "error", err)
    }
}
```

## Project-Specific Patterns

### Config Pattern (follows circuit_breaker.go)

```go
// internal/config/telemetry.go
func DefaultOTelConfig() OTelConfig { ... }
func parseOTelConfig(v *viper.Viper) OTelConfig { ... }
```

### Middleware Registration Pattern (follows existing server.go)

```go
// Conditional registration in server.go
if tracerProvider != nil {
    s.echo.Use(telemetry.OTelTracerMiddleware(tracerProvider))
}
```

### Shutdown Sequence Pattern (follows existing main.go)

```go
// Inserted between workers and enforcer
// Workers → TracerProvider.Shutdown(ctx, 5s) → MeterProvider.Shutdown(ctx, 5s) → Enforcer → DB → Redis
```

## Known Gotchas

1. **otelecho filters** — The `otelecho.Middleware` has a `WithFilter` option but it uses `*http.Request`, not Echo context. For path-based skipping (/healthz, /metrics), use a custom filter function.
2. **BatchProcessor goroutine** — `sdktrace.WithBatcher()` starts a background goroutine. Must call `tp.Shutdown()` to flush pending spans.
3. **Prometheus exporter blocking** — The Prometheus exporter's `Collect()` method is called on scrape. Do NOT call `mp.Shutdown()` before the last `/metrics` scrape.
4. **W3C TraceContext vs B3** — Only register `propagation.TraceContext{}`. Do NOT register B3 unless explicitly needed (causes header conflicts).
5. **OTLP HTTP vs gRPC** — Start with HTTP (`otlptracehttp`) for simplicity. gRPC requires additional dependency and TLS setup.
6. **Resource attributes** — `resource.New()` merges with `OTEL_RESOURCE_ATTRIBUTES` env var automatically. Use project-specific `TELEMETRY_` vars for explicit config, but don't override `OTEL_RESOURCE_ATTRIBUTES`.
7. **AlwaysSample vs ParentBased** — `AlwaysSample()` captures 100% of traces. Use `ParentBased(AlwaysSample())` if you want to respect upstream sampling decisions. This plan uses `AlwaysSample()` per clarification.