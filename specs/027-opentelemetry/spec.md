# Feature Specification: OpenTelemetry Integration

**Feature Branch**: `027-opentelemetry`  
**Created**: 2026-05-26  
**Status**: Draft  
**Input**: User description: "OpenTelemetry Integration — production debugging requires distributed tracing. Already have structured logging + request IDs. OpenTelemetry extends this to traces + metrics across services. No database migration needed — purely middleware/config/routing infrastructure."

## Clarifications

### Session 2026-05-26

- Q: What sampling strategy should the trace provider use? → A: Always-on — capture 100% of traces. Volume management is handled at the exporter/collector level, not within the API.
- Q: What is the span instrumentation scope — which layers get traced? → A: Middleware-only automatic spans — one root span per HTTP request via Echo middleware. No manual child spans in service/repository layers. Service-level spans can be added incrementally later but are out of scope for this feature.
- Q: Should the /metrics endpoint require authentication? → A: No authentication on /metrics — public endpoint following standard Prometheus scraping convention, matching existing /healthz and /readyz pattern.
- Q: Trace ID format migration strategy? → A: Dual-format transition — emit both `trace_id` (W3C 32-char hex) and `legacy_trace_id` (UUID 36-char) during transition. Remove `legacy_trace_id` in a future release after downstream consumers have migrated.

## Review History

### Metis Pre-Planning Review (2026-05-26)

7 findings identified:
- 🔴 R1: `labstack/echo-opentelemetry` is for Echo v5 — must use `go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho` for Echo v4
- 🔴 R2: otelslog bridge creates separate OTel log records, NOT inject into slog output — must use manual extraction from `trace.SpanFromContext()` instead
- 🔴 R3: W3C trace IDs (32 hex chars) differ from current UUID format (36 chars with hyphens) — dual-format transition required
- 🟡 R4: otelslog bridge description was misleading — reworded to "manual span context extraction"
- 🟡 R5: Middleware order must be: Recover → OTel → RequestID → StructuredLogging
- 🟡 R6: OTel shutdown must use independent 5s timeout, not share app's 30s context
- 🟡 R7: Go 1.25.0 already in go.mod — dismissed (no compatibility issue)

### Momus Plan Critique (2026-05-26)

9 additional findings identified:
- 🔴 NEW-R1: Existing `/api/v1/metrics` route (analytics) collides with Prometheus `/metrics` — Prometheus must be at root level
- 🔴 NEW-R2: Missing OTel Resource attributes (`service.name`, `service.version`) — traces are unidentifiable without them
- 🔴 NEW-R3: Missing W3C propagator registration (`otel.SetTextMapPropagator`) — cross-service tracing impossible without it
- 🟡 NEW-R4: OTLP endpoint configuration must be explicit — graceful no-op when unset
- 🟡 NEW-R5: `/metrics` security exposure — document tradeoff; same-port is fine for dev, recommend separate port for production
- 🟡 NEW-R6: No test strategy — add test plan per phase
- 🟡 NEW-R7: Precise shutdown ordering — TracerProvider.Shutdown() after workers, before enforcer, with independent 5s timeout
- 🟡 NEW-R8: Circuit breaker metrics should be documented as future enhancement, not this feature's scope
- 🟡 NEW-R9: OTLP exporter should NOT use SSRF-safe transport (goes to trusted collector) — document as explicit exclusion

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Distributed Request Tracing (Priority: P1)

As a backend engineer debugging a production issue, I need to trace a request across multiple service boundaries so that I can identify exactly where latency is introduced or where errors originate. When a user reports a slow API response, I can search by request ID in my observability backend and see the full trace — from HTTP handler through service calls to database queries — with timing at each step.

**Why this priority**: Without distributed tracing, debugging multi-service issues requires manually correlating logs across services by timestamp and request ID. This is the core value proposition and the foundation for all other telemetry.

**Independent Test**: Can be fully tested by sending a request through the API with tracing enabled, then querying the OTLP backend for the trace by request ID and verifying the root span appears with correct attributes.

**Acceptance Scenarios**:

1. **Given** OpenTelemetry is enabled, **When** a request arrives at the API, **Then** a root span is created for the HTTP request with method, path, and status code attributes; this is the only automatic span (middleware-only, no service-layer child spans within this feature's scope)
2. **Given** OpenTelemetry is enabled, **When** a request fails with a 5xx error, **Then** the span records the error type, message, and the span status is set to ERROR
3. **Given** OpenTelemetry is disabled via configuration, **When** a request arrives, **Then** no spans are created and no telemetry data is exported (near-zero overhead)
4. **Given** OpenTelemetry is enabled, **When** a request arrives with a `traceparent` header from an upstream service, **Then** the API extracts the parent trace context and creates a child span within the existing trace

---

### User Story 2 - Service Metrics Collection (Priority: P2)

As a platform engineer, I need to collect standard HTTP server metrics (request count, latency histograms, error rates) so that I can set up dashboards and alerts for service health. When I query the metrics endpoint, I see request duration histograms broken down by method, path, and status code, plus active request gauges.

**Why this priority**: Metrics are the primary tool for real-time system health monitoring. Traces help with individual request debugging; metrics provide the aggregate view needed for SLO tracking and alerting.

**Independent Test**: Can be tested by sending multiple requests with different methods and status codes, then querying the Prometheus metrics endpoint and verifying counters and histograms reflect expected values by label dimensions.

**Acceptance Scenarios**:

1. **Given** OpenTelemetry is enabled with metrics, **When** 100 requests are served (with mixed 200/400/500 status codes), **Then** the `http.server.request_duration` histogram shows correct counts broken down by `http.method`, `http.status_code`, and `http.route`
2. **Given** OpenTelemetry is enabled with metrics, **When** the /metrics endpoint is scraped, **Then** Prometheus-formatted metrics are returned with all standard labels
3. **Given** metrics are disabled via configuration, **When** requests are served, **Then** no metrics are collected and no /metrics endpoint is exposed

---

### User Story 3 - Observability Context Integration (Priority: P3)

As a developer supporting the platform, I need trace IDs and span IDs automatically injected into structured log entries so that I can correlate log lines with traces in my observability backend. When I look at a log line, I see `trace_id`, `span_id`, and `legacy_trace_id` fields that link directly to the corresponding trace view.

**Why this priority**: This bridges the existing structured logging investment with new tracing capability, making both more valuable together than either alone.

**Independent Test**: Can be tested by making a request and checking that both the trace backend and log output contain matching trace/span IDs for the same request.

**Acceptance Scenarios**:

1. **Given** OpenTelemetry tracing and structured logging are both active, **When** a request is processed, **Then** all log entries emitted during that request contain `trace_id` (W3C 32-char hex), `span_id` (16-char hex), and `legacy_trace_id` (UUID 36-char with hyphens) fields that match the active OpenTelemetry span
2. **Given** OpenTelemetry is disabled, **When** a request is processed, **Then** log entries contain `trace_id` and `legacy_trace_id` fields both set to UUID format (matching current behavior), and `span_id` omitted, with no errors

---

### Edge Cases

- What happens when the OTLP exporter cannot reach the backend (network failure)? → Spans should be dropped gracefully with a warning log; the API must not block or return errors
- What happens when OpenTelemetry is enabled mid-request (config hot-reload)? → Not in scope; changes require restart
- What happens when the context has an incoming `traceparent` header from an upstream service? → Extract the parent trace context and create child spans (W3C Trace Context propagation via registered propagator)
- What happens when a request times out while a span is active? → The span should record the timeout error and be ended in a deferred function
- What happens with very high throughput — does telemetry add unacceptable latency? → Overhead must remain under 5% p99 latency increase when enabled
- What happens when both tracing and metrics are disabled? → Near-zero overhead: no providers initialized, no middleware registered, no endpoints exposed
- What happens when /metrics is accessed but metrics are disabled? → Returns 404 (endpoint not registered)
- What happens when Go runtime metrics are exposed on /metrics? → Standard Go runtime metrics (goroutines, GC, memory) are included by default via the Prometheus exporter

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST create an OpenTelemetry trace provider with OTLP HTTP exporter and always-on sampling, configurable via environment variables. Resource attributes MUST include `service.name` and `service.version` at minimum.
- **FR-002**: System MUST create a root span for every incoming HTTP request with attributes for method, path, route, status code, and user agent
- **FR-003**: System MUST register a W3C Trace Context propagator (`otel.SetTextMapPropagator(propagation.TraceContext{})`) to propagate `traceparent` and `tracestate` headers on incoming requests, enabling distributed traces across services
- **FR-004**: System MUST inject OpenTelemetry middleware into the Echo middleware chain at position: `Recover → OTel → RequestID → StructuredLogging → CORS → RateLimit`, ensuring the OTel span wraps all downstream middleware and handlers
- **FR-005**: System MUST record span errors for HTTP responses with status code >= 500, including error type and message
- **FR-006**: System MUST collect HTTP server metrics: request count (by method, route, status code), request duration histogram (by method, route, status code), and active request gauge
- **FR-007**: System MUST expose a Prometheus-compatible `/metrics` endpoint at ROOT level (not under `/api/v1/`) for metric scraping when metrics are enabled; this endpoint MUST be unauthenticated (public, no JWT required). This is SEPARATE from the existing `/api/v1/analytics/metrics` analytics endpoint.
- **FR-008**: System MUST propagate `trace_id` (W3C 32-char hex format), `span_id` (16-char hex), and `legacy_trace_id` (UUID 36-char format with hyphens) from the active OpenTelemetry span into the structured logging context. When OTel is disabled, both `trace_id` and `legacy_trace_id` use UUID format matching current behavior. This is a dual-format transition period: `legacy_trace_id` will be removed in a future release after downstream consumers have migrated.
- **FR-009**: System MUST support enabling/disabling tracing and metrics independently via environment variables (`TELEMETRY_TRACES_ENABLED`, `TELEMETRY_METRICS_ENABLED` — following project convention of `TELEMETRY_` prefix, not `OTEL_` which conflicts with OpenTelemetry SDK reserved vars)
- **FR-010**: System MUST add near-zero overhead when OpenTelemetry is disabled (no span creation, no metric recording, no exporter activity)
- **FR-011**: System MUST gracefully handle OTLP exporter failures by dropping spans/metrics and logging warnings rather than blocking or crashing the API
- **FR-012**: System MUST enrich spans with request context attributes: request_id (from existing middleware), user_id (from JWT), and org_id (from X-Organization-ID header)
- **FR-013**: System MUST support resource attributes for service identification: `service.name` (default: "go-api"), `service.version` (from build info or config), `service.namespace`, and `deployment.environment`
- **FR-014**: System MUST integrate with the existing graceful shutdown pattern, using an independent 5-second timeout context for TracerProvider.Shutdown() and MeterProvider.Shutdown(), placed AFTER worker stops but BEFORE enforcer close in the shutdown sequence
- **FR-015**: System MUST replace the existing UUID-based `extractTraceID()` in `structured_logging.go` with W3C trace ID extraction from OpenTelemetry span context when tracing is enabled. When tracing is disabled, it MUST fall back to the current UUID generation. During the dual-format transition, both `trace_id` (W3C) and `legacy_trace_id` (UUID) MUST be emitted when OTel is enabled.
- **FR-016**: System MUST use always-on trace sampling (100% of requests) when tracing is enabled; volume management is deferred to the OTLP collector/exporter, not within the API
- **FR-017**: OpenTelemetry instrumentation scope is middleware-only for this feature — one root span per HTTP request created by `otelecho` middleware. No manual child spans in service/repository layers. Service-level spans may be added incrementally in future iterations but are explicitly out of scope.
- **FR-018**: System MUST use `go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho` as the Echo v4-compatible OTel middleware. The package `labstack/echo-opentelemetry` MUST NOT be used as it is for Echo v5 only.
- **FR-019**: System MUST NOT use the `go.opentelemetry.io/contrib/bridges/otelslog` bridge. Trace/span ID injection into structured logging MUST be done by manual extraction from `trace.SpanFromContext(ctx).SpanContext()` in the structured logging middleware. This avoids dual `trace_id` field injection.
- **FR-020**: System MUST configure OTLP endpoint via `TELEMETRY_OTLP_ENDPOINT` environment variable (default: `localhost:4318` for development). When this variable is not set and tracing/metrics are enabled, the system MUST log a warning and operate in graceful no-op mode (no spans exported, no metrics exported).

### Key Entities

- **OTelConfig**: Combined configuration structure holding both TracesConfig and MetricsConfig, following the `internal/config/circuit_breaker.go` pattern
  - `TracesEnabled bool` — enable/disable tracing (default: false)
  - `MetricsEnabled bool` — enable/disable metrics (default: false)
  - `OTLPEndpoint string` — OTLP HTTP exporter endpoint (default: "localhost:4318")
  - `ServiceName string` — resource attribute service.name (default: "go-api")
  - `ServiceVersion string` — resource attribute service.version (from build info)
  - `ServiceNamespace string` — resource attribute service.namespace
  - `DeploymentEnvironment string` — resource attribute deployment.environment
  - `ShutdownTimeout time.Duration` — independent timeout for provider shutdown (default: 5s)
  - `HTTPServerTimeout time.Duration` — timeout for OTLP HTTP client (default: 10s)
  - `MetricsPath string` — path for Prometheus metrics endpoint (default: "/metrics")

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Engineers can search for any request ID in the observability backend and retrieve the complete distributed trace with the root span within 5 seconds
- **SC-002**: When OpenTelemetry is disabled, p99 request latency increases by less than 1% compared to baseline (no measurable overhead)
- **SC-003**: When OpenTelemetry is enabled with full tracing and metrics, p99 request latency increases by less than 5% compared to baseline
- **SC-004**: All log entries during a request contain `trace_id` (32-char W3C hex), `span_id` (16-char hex), and `legacy_trace_id` (36-char UUID) fields matching the active OpenTelemetry span when tracing is enabled; when disabled, `trace_id` and `legacy_trace_id` both use UUID format matching current behavior
- **SC-005**: The /metrics endpoint at root level returns standard Prometheus-formatted output with correct label dimensions (method, route, status code), separate from /api/v1/analytics/metrics
- **SC-006**: API remains fully operational when the OTLP backend is unreachable — no request failures or timeouts caused by telemetry

### Acceptance Criteria (Executable)

- **AC-001**: `curl -v http://localhost:8080/api/v1/healthz 2>&1 | grep -i trace` — assert `traceparent` response header present when tracing enabled
- **AC-002**: `curl http://localhost:8080/api/v1/healthz && grep trace_id test.log | head -1` — assert `trace_id` is 32-char lowercase hex when OTel enabled, 36-char UUID when disabled
- **AC-003**: `curl http://localhost:8080/metrics | grep "go_info"` — assert Prometheus text format returned
- **AC-004**: `curl http://localhost:8080/metrics` — assert request does NOT appear in structured request logs (skipped by logging skipper)
- **AC-005**: Send SIGTERM, grep shutdown logs — assert OTel shutdown logged before DB close, within 5-second timeout
- **AC-006**: `curl -H "traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" http://localhost:8080/api/v1/healthz` — assert server continues trace context
- **AC-007**: `TELEMETRY_TRACES_ENABLED=false TELEMETRY_METRICS_ENABLED=true` — assert no spans created but metrics endpoint exposes data
- **AC-008**: `grep trace_id test.log | head -5` — assert exactly 1 `trace_id` field per log line (no dual injection)
- **AC-009**: `curl http://localhost:8080/api/v1/analytics/metrics` — assert analytics endpoint still works independently (no route collision)

## Assumptions

- The project uses Echo v4.12.0 as the HTTP framework; OpenTelemetry middleware MUST use `go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho` (NOT `labstack/echo-opentelemetry` which is Echo v5 only)
- The OTLP exporter endpoints (Jaeger, Prometheus, etc.) are externally managed — this feature only handles the provider/exporter configuration within the API
- W3C Trace Context is the standard for context propagation (not B3 or other proprietary formats). The propagator MUST be explicitly registered via `otel.SetTextMapPropagator(propagation.TraceContext{})`
- Sampling configuration is set at startup via environment variables and requires restart to change; the default sampling strategy is always-on (100%)
- OpenTelemetry instrumentation is middleware-only — one root HTTP span per request. Service-layer and repository-layer child spans are out of scope for this feature and may be added incrementally later
- The existing structured logging middleware (`internal/http/middleware/structured_logging.go`) will be modified to extract trace/span IDs from `trace.SpanFromContext(ctx).SpanContext()` when OTel is enabled, falling back to UUID generation when disabled. The `otelslog` bridge MUST NOT be used to avoid dual `trace_id` field injection.
- No database migration is needed — this is purely infrastructure middleware
- The existing `internal/config/` pattern (Viper-based configuration, `Default*Config()` + `parse*Config()`) will be extended for OpenTelemetry settings, following the `circuit_breaker.go` convention
- Go OpenTelemetry SDK v1.x (otel, otel/trace, otel/metric) will be the instrumentation library
- Resource attributes (service name, version) will be derived from existing configuration where possible, with `service.name` defaulting to "go-api" and `service.version` from build info
- The /metrics endpoint will follow the standard Prometheus text exposition format, registered at ROOT level (not under /api/v1/) to avoid collision with the existing `/api/v1/analytics/metrics` analytics endpoint
- The /metrics endpoint is unauthenticated (no JWT or Basic Auth), following the standard Prometheus scraping pattern and matching the existing /healthz and /readyz endpoints
- Environment variables use `TELEMETRY_` prefix (not `OTEL_`) to avoid conflicts with OpenTelemetry SDK reserved environment variables
- OTel shutdown uses an independent 5-second timeout context (`context.Background()`), NOT sharing the application's 30-second graceful shutdown context. This prevents OTel shutdown from starving other cleanup.
- The OTLP HTTP exporter does NOT need SSRF-safe transport — it communicates with a trusted collector (typically localhost or internal network)

## Out of Scope

- Manual child spans in service/repository layers (future enhancement)
- `go.opentelemetry.io/contrib/bridges/otelslog` bridge (causes dual trace_id injection)
- Circuit breaker metrics, cache metrics, DB connection pool metrics (future enhancement)
- SSRF-safe transport wrapping for OTLP HTTP exporter (collector is trusted)
- Separate port for /metrics (same-port is acceptable for development; separate port is a production hardening recommendation)
- Config hot-reload (requires restart to change telemetry settings)
- Database migrations (purely middleware/config/routing infrastructure)
- B3 trace propagation format (W3C only)