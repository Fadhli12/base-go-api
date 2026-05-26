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

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Distributed Request Tracing (Priority: P1)

As a backend engineer debugging a production issue, I need to trace a request across multiple service boundaries so that I can identify exactly where latency is introduced or where errors originate. When a user reports a slow API response, I can search by request ID in my observability backend and see the full trace — from HTTP handler through service calls to database queries — with timing at each step.

**Why this priority**: Without distributed tracing, debugging multi-service issues requires manually correlating logs across services by timestamp and request ID. This is the core value proposition and the foundation for all other telemetry.

**Independent Test**: Can be fully tested by sending a request through the API with tracing enabled, then querying the OTLP backend for the trace by request ID and verifying all child spans appear with correct timing.

**Acceptance Scenarios**:

1. **Given** OpenTelemetry is enabled, **When** a request arrives at the API, **Then** a root span is created for the HTTP request with method, path, and status code attributes; this is the only automatic span (middleware-only, no service-layer child spans within this feature's scope)
2. **Given** OpenTelemetry is enabled, **When** a request fails with a 5xx error, **Then** the span records the error type, message, and the span status is set to ERROR
3. **Given** OpenTelemetry is disabled via configuration, **When** a request arrives, **Then** no spans are created and no telemetry data is exported (near-zero overhead)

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

As a developer supporting the platform, I need trace IDs and span IDs automatically injected into structured log entries so that I can correlate log lines with traces in my observability backend. When I look at a log line, I see `trace_id` and `span_id` fields that link directly to the corresponding trace view.

**Why this priority**: This bridges the existing structured logging investment with new tracing capability, making both more valuable together than either alone.

**Independent Test**: Can be tested by making a request and checking that both the trace backend and log output contain matching trace/span IDs for the same request.

**Acceptance Scenarios**:

1. **Given** OpenTelemetry tracing and structured logging are both active, **When** a request is processed, **Then** all log entries emitted during that request contain `trace_id` and `span_id` fields that match the active OpenTelemetry span
2. **Given** OpenTelemetry is disabled, **When** a request is processed, **Then** log entries contain `trace_id` and `span_id` fields set to empty strings (or omitted), matching current behavior without any errors

---

### Edge Cases

- What happens when the OTLP exporter cannot reach the backend (network failure)? → Spans should be dropped gracefully with a warning log; the API must not block or return errors
- What happens when OpenTelemetry is enabled mid-request (config hot-reload)? → Not in scope; changes require restart
- What happens when the context has an incoming `traceparent` header from an upstream service? → Extract the parent trace context and create child spans (W3C Trace Context propagation)
- What happens when a request times out while a span is active? → The span should record the timeout error and be ended in a deferred function
- What happens with very high throughput — does telemetry add unacceptable latency? → Overhead must remain under 5% p99 latency increase when enabled

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST create an OpenTelemetry trace provider that supports both OTLP (HTTP and gRPC) and stdout exporters, configurable via environment variables
- **FR-002**: System MUST create a root span for every incoming HTTP request with attributes for method, path, route, status code, and user agent
- **FR-003**: System MUST propagate W3C Trace Context (`traceparent` and `tracestate` headers) on incoming requests, allowing distributed traces across services
- **FR-004**: System MUST inject OpenTelemetry trace provider into the Echo middleware chain after the request ID middleware but before the handler, ensuring trace context is available to all downstream handlers and services
- **FR-005**: System MUST record span errors for HTTP responses with status code >= 500, including error type and message
- **FR-006**: System MUST collect HTTP server metrics: request count (by method, route, status code), request duration histogram (by method, route, status code), and active request gauge
- **FR-007**: System MUST expose a Prometheus-compatible `/metrics` endpoint for metric scraping when metrics are enabled; this endpoint MUST be unauthenticated (public, no JWT required), matching the pattern of existing `/healthz` and `/readyz` endpoints
- **FR-008**: System MUST propagate trace_id and span_id from the active OpenTelemetry span into the structured logging context, so log entries are correlated with traces
- **FR-009**: System MUST support enabling/disabling tracing and metrics independently via environment variables (`OTEL_TRACING_ENABLED`, `OTEL_METRICS_ENABLED`)
- **FR-010**: System MUST add near-zero overhead when OpenTelemetry is disabled (no span creation, no metric recording, no exporter activity)
- **FR-011**: System MUST gracefully handle OTLP exporter failures by dropping spans/metrics and logging warnings rather than blocking or crashing the API
- **FR-012**: System MUST enrich spans with request context attributes: request_id (from existing middleware), user_id (from JWT), and org_id (from X-Organization-ID header)
- **FR-013**: System MUST support resource attributes for service identification: service.name, service.version, service.namespace, and deployment.environment
- **FR-014**: System MUST integrate with the existing graceful shutdown pattern, ensuring all pending telemetry is flushed before the server stops
- **FR-015**: System MUST replace the existing `X-Trace-ID` header generation in structured_logging middleware with proper W3C Trace Context propagation when tracing is enabled
- **FR-016**: System MUST use always-on trace sampling (100% of requests) when tracing is enabled; volume management is deferred to the OTLP collector/exporter, not within the API
- **FR-017**: OpenTelemetry instrumentation scope is middleware-only for this feature — one root span per HTTP request created by Echo middleware. No manual child spans in service/repository layers. Service-level spans may be added incrementally in future iterations but are explicitly out of scope.

### Key Entities

- **TracingConfig**: Configuration for trace provider (enabled, exporter type, endpoint, sampling strategy=always-on, resource attributes). Sampling is always-on (100% of requests traced); volume reduction is handled at the collector/exporter level.
- **MetricsConfig**: Configuration for meter provider (enabled, exporter type, endpoint, collection interval)
- **OTelConfig**: Combined configuration structure holding both TracingConfig and MetricsConfig

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Engineers can search for any request ID in the observability backend and retrieve the complete distributed trace with all child spans within 5 seconds
- **SC-002**: When OpenTelemetry is disabled, p99 request latency increases by less than 1% compared to baseline (no measurable overhead)
- **SC-003**: When OpenTelemetry is enabled with full tracing and metrics, p99 request latency increases by less than 5% compared to baseline
- **SC-004**: All log entries during a request contain trace_id and span_id fields matching the active OpenTelemetry span
- **SC-005**: The metrics endpoint returns standard Prometheus-formatted output with correct label dimensions (method, route, status code)
- **SC-006**: API remains fully operational when the OTLP backend is unreachable — no request failures or timeouts caused by telemetry

## Assumptions

- The project uses Echo v4 as the HTTP framework; OpenTelemetry middleware must be Echo-compatible
- The OTLP exporter endpoints (Jaeger, Prometheus, etc.) are externally managed — this feature only handles the provider/exporter configuration within the API
- W3C Trace Context is the standard for context propagation (not B3 or other proprietary formats)
- Sampling configuration is set at startup via environment variables and requires restart to change; the default sampling strategy is always-on (100%)
- OpenTelemetry instrumentation is middleware-only — one root HTTP span per request. Service-layer and repository-layer child spans are out of scope for this feature and may be added incrementally later
- The existing structured logging middleware (`internal/http/middleware/structured_logging.go`) will be modified to extract trace/span IDs from the OpenTelemetry context rather than generating its own `X-Trace-ID`
- No database migration is needed — this is purely infrastructure middleware
- The existing `internal/config/` pattern (Viper-based configuration) will be extended for OpenTelemetry settings
- Go OpenTelemetry SDK v1.x (otel, otel/trace, otel/metric) will be the instrumentation library
- Resource attributes (service name, version) will be derived from existing configuration where possible
- The /metrics endpoint will follow the standard Prometheus text exposition format
- The /metrics endpoint is unauthenticated (no JWT or Basic Auth), following the standard Prometheus scraping pattern and matching the existing /healthz and /readyz endpoints