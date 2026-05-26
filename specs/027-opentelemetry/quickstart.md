# Quickstart: OpenTelemetry Integration

## Prerequisites

- Go 1.25+
- Running OTLP collector (e.g., Jaeger, Grafana Tempo, or Honeycomb) — optional for development
- Prometheus scraper — optional for development

## Quick Setup

### 1. Enable Tracing and Metrics

```bash
# Enable both traces and metrics
export TELEMETRY_TRACES_ENABLED=true
export TELEMETRY_METRICS_ENABLED=true
export TELEMETRY_OTLP_ENDPOINT=localhost:4318

# Or in .env
TELEMETRY_TRACES_ENABLED=true
TELEMETRY_METRICS_ENABLED=true
TELEMETRY_OTLP_ENDPOINT=localhost:4318
TELEMETRY_SERVICE_NAME=go-api
TELEMETRY_SERVICE_VERSION=1.0.0
```

### 2. Run the API

```bash
make serve
```

### 3. Verify Tracing

```bash
# Send a request
curl -v http://localhost:8080/api/v1/healthz

# Check for traceparent response header
# < traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01

# Verify trace_id in logs (W3C format: 32-char hex)
grep trace_id logs/api.log | head -1
# Expected: "trace_id":"4bf92f3577b34da6a3ce929d0e0e4736"

# Verify legacy_trace_id in logs (UUID format: 36-char with hyphens)
grep legacy_trace_id logs/api.log | head -1
# Expected: "legacy_trace_id":"550e8400-e29b-41d4-a716-446655440000"

# Test W3C Trace Context propagation
curl -H "traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" \
  http://localhost:8080/api/v1/healthz
# Server continues the trace from the parent span
```

### 4. Verify Metrics

```bash
# Check Prometheus endpoint
curl http://localhost:8080/metrics | head -20

# Expected output includes:
# go_info{version="go1.25.0"} 1
# http_server_request_duration_seconds_bucket{...}
# process_runtime_info{...}
```

### 5. Disable Tracing (Keep Metrics)

```bash
export TELEMETRY_TRACES_ENABLED=false
export TELEMETRY_METRICS_ENABLED=true
make serve

# Verify: no traceparent header, but /metrics still works
curl -v http://localhost:8080/api/v1/healthz 2>&1 | grep traceparent
# (no output)

curl http://localhost:8080/metrics | grep go_info
# go_info{version="go1.25.0"} 1
```

## Configuration Reference

| Variable | Default | Description |
|----------|---------|-------------|
| `TELEMETRY_TRACES_ENABLED` | `false` | Enable distributed tracing |
| `TELEMETRY_METRICS_ENABLED` | `false` | Enable Prometheus metrics |
| `TELEMETRY_OTLP_ENDPOINT` | `localhost:4318` | OTLP HTTP exporter endpoint |
| `TELEMETRY_SERVICE_NAME` | `go-api` | Service name in traces |
| `TELEMETRY_SERVICE_VERSION` | `(build info)` | Service version in traces |
| `TELEMETRY_SERVICE_NAMESPACE` | `""` | Service namespace |
| `TELEMETRY_DEPLOYMENT_ENV` | `""` | Deployment environment |
| `TELEMETRY_SHUTDOWN_TIMEOUT` | `5s` | Provider shutdown timeout |
| `TELEMETRY_HTTP_CLIENT_TIMEOUT` | `10s` | OTLP HTTP client timeout |
| `TELEMETRY_METRICS_PATH` | `/metrics` | Prometheus metrics path |

## Architecture

### Middleware Order

```
Request → Recover → OTel → RequestID → StructuredLogging → CORS → RateLimit → JWT → Handler
```

OTel wraps the maximum number of downstream middleware to capture the full request lifecycle.

### Trace ID Format (Dual Transition)

When **OTel tracing enabled**:
- `trace_id` = W3C format (32-char lowercase hex, no hyphens)
- `span_id` = 16-char lowercase hex
- `legacy_trace_id` = UUID format (36-char with hyphens)

When **OTel tracing disabled**:
- `trace_id` = UUID format (36-char with hyphens, current behavior)
- `legacy_trace_id` = same as `trace_id`
- `span_id` = empty

### Shutdown Sequence

```
HTTP server → EventBus → Reapers → Workers → TracerProvider(5s) → MeterProvider(5s) → Enforcer → DB → Redis
```

OTel shutdown uses an independent 5-second timeout, not sharing the application's 30-second graceful shutdown context.

## Common Issues

### "No spans appearing in collector"
- Verify `TELEMETRY_TRACES_ENABLED=true`
- Verify `TELEMETRY_OTLP_ENDPOINT` points to a running collector
- Check logs for "failed to initialize trace provider" warnings

### "trace_id still in UUID format"
- Verify `TELEMETRY_TRACES_ENABLED=true` is set
- Verify OTel middleware is registered (check startup logs)
- Verify `otel.SetTextMapPropagator()` was called

### "/metrics returns 404"
- Verify `TELEMETRY_METRICS_ENABLED=true`
- Prometheus `/metrics` is at root level, NOT `/api/v1/metrics`

### "Dual trace_id in logs"
- This should NOT happen. Verify otelslog bridge is NOT imported.
- The `extractTraceID()` function manually extracts from span context only.
- If dual trace_id appears, check that no other package is injecting trace fields.

## Future Enhancements (Out of Scope)

- Manual child spans in service/repository layers
- Circuit breaker metrics integration
- Cache hit/miss metrics
- DB connection pool metrics
- Separate internal port for /metrics (production hardening)
- Removal of `legacy_trace_id` field (after downstream consumers migrate)
- B3 trace propagation format