# Data Model: OpenTelemetry Integration

## Configuration Entity

### OTelConfig

No database entity — purely configuration-driven. Follows `internal/config/circuit_breaker.go` pattern.

```go
type OTelConfig struct {
    // Feature toggles
    TracesEnabled    bool          `mapstructure:"TELEMETRY_TRACES_ENABLED"`
    MetricsEnabled   bool          `mapstructure:"TELEMETRY_METRICS_ENABLED"`

    // Exporter configuration
    OTLPEndpoint     string        `mapstructure:"TELEMETRY_OTLP_ENDPOINT"`
    HTTPClientTimeout time.Duration `mapstructure:"TELEMETRY_HTTP_CLIENT_TIMEOUT"`

    // Resource attributes
    ServiceName      string        `mapstructure:"TELEMETRY_SERVICE_NAME"`
    ServiceVersion   string        `mapstructure:"TELEMETRY_SERVICE_VERSION"`
    ServiceNamespace string        `mapstructure:"TELEMETRY_SERVICE_NAMESPACE"`
    DeploymentEnv    string        `mapstructure:"TELEMETRY_DEPLOYMENT_ENV"`

    // Operational
    ShutdownTimeout  time.Duration `mapstructure:"TELEMETRY_SHUTDOWN_TIMEOUT"`
    MetricsPath      string        `mapstructure:"TELEMETRY_METRICS_PATH"`
}
```

### Default Values

| Field | Default | Notes |
|-------|---------|-------|
| `TracesEnabled` | `false` | Opt-in; must be explicitly enabled |
| `MetricsEnabled` | `false` | Opt-in; must be explicitly enabled |
| `OTLPEndpoint` | `"localhost:4318"` | Standard OTLP HTTP port |
| `HTTPClientTimeout` | `10s` | Timeout for OTLP HTTP client |
| `ServiceName` | `"go-api"` | Identifies this service in traces |
| `ServiceVersion` | `(from build info)` | Populated from `runtime/debug.ReadBuildInfo()` if available |
| `ServiceNamespace` | `""` | Optional namespace grouping |
| `DeploymentEnv` | `""` | e.g., "production", "staging" |
| `ShutdownTimeout` | `5s` | Independent timeout, NOT shared with app's 30s |
| `MetricsPath` | `"/metrics"` | Root-level path, separate from analytics |

### Environment Variable Mapping

Uses `TELEMETRY_` prefix to avoid conflicts with OpenTelemetry SDK reserved `OTEL_` environment variables.

| Environment Variable | Config Field | Type |
|---------------------|-------------|------|
| `TELEMETRY_TRACES_ENABLED` | `TracesEnabled` | bool |
| `TELEMETRY_METRICS_ENABLED` | `MetricsEnabled` | bool |
| `TELEMETRY_OTLP_ENDPOINT` | `OTLPEndpoint` | string |
| `TELEMETRY_HTTP_CLIENT_TIMEOUT` | `HTTPClientTimeout` | duration |
| `TELEMETRY_SERVICE_NAME` | `ServiceName` | string |
| `TELEMETRY_SERVICE_VERSION` | `ServiceVersion` | string |
| `TELEMETRY_SERVICE_NAMESPACE` | `ServiceNamespace` | string |
| `TELEMETRY_DEPLOYMENT_ENV` | `DeploymentEnv` | string |
| `TELEMETRY_SHUTDOWN_TIMEOUT` | `ShutdownTimeout` | duration |
| `TELEMETRY_METRICS_PATH` | `MetricsPath` | string |

## Trace Context Fields

### Structured Logging Fields

When OTel tracing is **enabled**:

| Field | Format | Source | Example |
|-------|--------|--------|---------|
| `trace_id` | 32-char lowercase hex | `span.SpanContext().TraceID().String()` | `"4bf92f3577b34da6a3ce929d0e0e4736"` |
| `span_id` | 16-char lowercase hex | `span.SpanContext().SpanID().String()` | `"00f067aa0ba902b7"` |
| `legacy_trace_id` | 36-char UUID with hyphens | `uuid.New().String()` | `"550e8400-e29b-41d4-a716-446655440000"` |

When OTel tracing is **disabled**:

| Field | Format | Source | Example |
|-------|--------|--------|---------|
| `trace_id` | 36-char UUID with hyphens | `uuid.New().String()` | `"550e8400-e29b-41d4-a716-446655440000"` |
| `legacy_trace_id` | 36-char UUID with hyphens | Same as `trace_id` | `"550e8400-e29b-41d4-a716-446655440000"` |
| `span_id` | (omitted) | N/A | — |

### HTTP Headers

| Header | Direction | Format | Notes |
|--------|-----------|--------|-------|
| `traceparent` | In/Out | W3C format: `00-{trace-id}-{parent-id}-{flags}` | Set by OTel propagator |
| `X-Request-ID` | In/Out | UUID format | Existing middleware, unchanged |
| `X-Trace-ID` | Out | **DEPRECATED in transition** | Still emitted for backward compatibility during dual-format period |

## Resource Attributes

OTel Resource attached to all traces and metrics:

```go
res, _ := resource.New(ctx,
    resource.WithAttributes(
        semconv.ServiceNameKey.String("go-api"),
        semconv.ServiceVersionKey.String(version),
        semconv.ServiceNamespaceKey.String(cfg.ServiceNamespace),
        semconv.DeploymentEnvironmentKey.String(cfg.DeploymentEnv),
    ),
)
```

| Attribute | Key | Source | Required |
|-----------|-----|--------|----------|
| Service Name | `service.name` | `TELEMETRY_SERVICE_NAME` | Yes (default: "go-api") |
| Service Version | `service.version` | `TELEMETRY_SERVICE_VERSION` or build info | Yes |
| Service Namespace | `service.namespace` | `TELEMETRY_SERVICE_NAMESPACE` | No |
| Deployment Environment | `deployment.environment` | `TELEMETRY_DEPLOYMENT_ENV` | No |

## Span Attributes

Root HTTP span attributes set by `otelecho` middleware:

| Attribute | Key | Source |
|-----------|-----|--------|
| HTTP Method | `http.method` | Request.Method |
| HTTP URL | `http.url` | Request.URL.String() |
| HTTP Route | `http.route` | Echo path pattern |
| HTTP Status Code | `http.status_code` | Response status |
| HTTP User Agent | `http.user_agent` | Request.UserAgent() |
| Request ID | `request_id` | From X-Request-ID middleware |
| User ID | `user_id` | From JWT claims (if authenticated) |
| Organization ID | `org_id` | From X-Organization-ID header |

## Metrics

### HTTP Server Metrics (auto-collected by OTel SDK)

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `http.server.request_duration` | Histogram | method, route, status_code | Request duration distribution |
| `http.server.active_requests` | Gauge | method, route | Currently processing requests |
| `http.server.request_count` | Counter | method, route, status_code | Total request count |

### Go Runtime Metrics (auto-collected by Prometheus exporter)

| Metric | Type | Description |
|--------|------|-------------|
| `go_info` | Gauge | Go version info |
| `go_goroutines` | Gauge | Number of goroutines |
| `go_memstats_*` | Gauge | Memory statistics |
| `process_*` | Gauge | Process metrics |

## No Database Changes

This feature is purely infrastructure middleware. No database migrations are needed.

## Redis Keys

No new Redis keys. OTel state is ephemeral and stored in-process (TracerProvider/MeterProvider).

## Route Changes

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| GET | `/metrics` | None | Prometheus metrics endpoint (root level, NOT /api/v1/) |

Note: `/api/v1/analytics/metrics` (existing) remains unchanged. The new `/metrics` at root is separate.