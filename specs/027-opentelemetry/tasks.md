# Tasks: OpenTelemetry Integration

**Input**: Design documents from `/specs/027-opentelemetry/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Not explicitly requested in spec. Test tasks are included per the project's 80% coverage requirement.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Path Conventions

- **Project structure**: `cmd/api/`, `internal/`, `pkg/`, `migrations/`, `tests/`
- **Config**: `internal/config/`
- **Middleware**: `internal/http/middleware/`
- **Telemetry**: `internal/telemetry/`
- **Handlers**: `internal/http/handler/`
- **Server**: `internal/http/server.go`
- **Main**: `cmd/api/main.go`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Add Go dependencies and create configuration structure for OpenTelemetry.

- [ ] T001 Add OpenTelemetry Go dependencies to `go.mod`: `go.opentelemetry.io/otel v1.43.0`, `go.opentelemetry.io/otel/sdk`, `go.opentelemetry.io/otel/sdk/metric`, `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp`, `go.opentelemetry.io/otel/exporters/prometheus v0.65.0`, `go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho`. Run `go mod tidy`.
- [ ] T002 [P] Create `internal/config/telemetry.go` with `OTelConfig` struct following the `internal/config/circuit_breaker.go` pattern. Include `DefaultOTelConfig()` and `parseOTelConfig(v *viper.Viper)` functions. Fields: TracesEnabled, MetricsEnabled, OTLPEndpoint, ServiceName, ServiceVersion, ServiceNamespace, DeploymentEnv, ShutdownTimeout, HTTPClientTimeout, MetricsPath. All env vars use `TELEMETRY_` prefix.
- [ ] T003 [P] Wire `OTel OTelConfig` field into `internal/config/config.go` main `Config` struct and `parseConfig()` function. Add `OTel: parseOTelConfig(v)` call.

**Checkpoint**: Dependencies installed, config loads from env vars with defaults, `go build ./...` compiles.

---

## Phase 2: Foundational (Blocking Prerequisites for US1 and US2)

**Purpose**: Create core telemetry provider and middleware — both tracing and metrics depend on this.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T004 Create `internal/telemetry/provider.go` with `InitTracerProvider(cfg config.OTelConfig) (*sdktrace.TracerProvider, error)` function. Creates OTLP HTTP exporter, Resource with `service.name` + `service.version` + `service.namespace` + `deployment.environment` attributes, AlwaysSample sampler, BatchSpanProcessor. Registers `propagation.TraceContext{}` as global propagator via `otel.SetTextMapPropagator()`. Sets global TracerProvider. On exporter creation failure: logs warning, returns no-op provider (fail-open).
- [ ] T005 [P] Create `ShutdownTracerProvider(tp *sdktrace.TracerProvider, timeout time.Duration)` and `ShutdownMeterProvider(mp *sdkmetric.MeterProvider, timeout time.Duration)` in `internal/telemetry/provider.go`. Both use `context.WithTimeout(context.Background(), timeout)` with independent timeout (NOT sharing app's 30s context). Log errors on failure.
- [ ] T006 Create `internal/http/middleware/telemetry.go` with `OTelTracerMiddleware(tp trace.TracerProvider) echo.MiddlewareFunc`. Wrap `otelecho.Middleware("go-api", otelecho.WithTracerProvider(tp))`. Add filter to skip `/healthz`, `/readyz`, `/metrics` paths. Export `IsOTelTracingEnabled() bool` as package-level variable set during init.

**Checkpoint**: TracerProvider initializes with resource attributes, W3C propagator registered, middleware creates spans for non-health-check routes.

---

## Phase 3: User Story 1 - Distributed Request Tracing (Priority: P1) 🎯 MVP

**Goal**: Enable distributed tracing with W3C Trace Context propagation for every HTTP request.

**Independent Test**: Send request with tracing enabled, verify traceparent response header, verify W3C trace_id in logs, verify span attributes in OTLP backend.

- [ ] T007 [US1] Modify `internal/http/middleware/structured_logging.go` `extractTraceID()` function (line ~275-281) to return three values: `(traceID, spanID, legacyTraceID string)`. When OTel enabled (`telemetry.IsOTelTracingEnabled()`): extract from `trace.SpanFromContext(ctx).SpanContext()` → `traceID` = W3C 32-char hex, `spanID` = 16-char hex, `legacyTraceID` = `uuid.New().String()`. When OTel disabled: `traceID` = UUID, `legacyTraceID` = same UUID, `spanID` = empty.
- [ ] T008 [US1] Modify `internal/logger/context.go` to add `SpanIDHeader = "X-Span-ID"` and `LegacyTraceIDHeader = "X-Legacy-Trace-ID"` constants. Add `WithSpanID(ctx, spanID)`, `GetSpanID(ctx)`, `WithLegacyTraceID(ctx, legacyTraceID)`, `GetLegacyTraceID(ctx)` context helpers. Update `ExtractContextFields()` to include `span_id` and `legacy_trace_id` from context.
- [ ] T009 [US1] Modify `internal/http/middleware/structured_logging.go` to use the updated `extractTraceID()` return values. Inject all three fields (`trace_id`, `span_id`, `legacy_trace_id`) into structured log entries. When `spanID` is empty (OTel disabled), omit `span_id` field.
- [ ] T010 [US1] Modify `internal/http/server.go` middleware chain to insert OTel middleware at position: `Recover → OTel → RequestID → StructuredLogging → CORS → RateLimit`. Only register OTel middleware if `tracerProvider != nil`. Wire `TracerProvider` and `OTelConfig` into `Server` struct.
- [ ] T011 [US1] Modify `cmd/api/main.go` to initialize TracerProvider when `cfg.OTel.TracesEnabled` is true. Call `telemetry.InitTracerProvider(cfg.OTel)`. Store provider for server and shutdown. Add OTel shutdown in graceful shutdown sequence (after workers, before enforcer) with independent 5s timeout. Log "trace provider shut down" on success, error on failure.
- [ ] T012 [US1] Add unit test `internal/telemetry/provider_test.go`: `TestInitTracerProvider_CreatesProvider` (verify resource attributes, sampler, exporter config), `TestInitTracerProvider_FailOpen` (verify no-op provider on exporter failure).
- [ ] T013 [US1] Add unit test `internal/http/middleware/telemetry_test.go`: `TestOTelTracerMiddleware_CreatesSpan` (verify span created with method/path attributes), `TestOTelTracerMiddleware_SkipsHealthz` (verify /healthz, /readyz, /metrics skipped), `TestOTelTracerMiddleware_PropagatesTraceContext` (verify traceparent header continuation).
- [ ] T014 [US1] Add unit test for `extractTraceID` in `internal/http/middleware/structured_logging_test.go`: `TestExtractTraceID_OtelEnabled` (returns W3C 32-char hex trace_id, 16-char span_id, UUID legacy_trace_id), `TestExtractTraceID_OtelDisabled` (returns UUID trace_id, empty span_id, same UUID legacy_trace_id).

**Checkpoint**: US1 complete — distributed tracing works, W3C trace IDs in logs, traceparent header propagation.

---

## Phase 4: User Story 2 - Service Metrics Collection (Priority: P2)

**Goal**: Enable Prometheus metrics endpoint for HTTP server metrics and Go runtime metrics.

**Independent Test**: Send 100 requests with mixed status codes, verify Prometheus metrics endpoint returns `http.server.request_duration` histogram and `go_info` metric with correct labels.

- [ ] T015 [US2] Create `internal/telemetry/metrics.go` with `InitMeterProvider(cfg config.OTelConfig) (*sdkmetric.MeterProvider, *prometheus.Exporter, error)`. Creates Prometheus exporter, Resource (same as TracerProvider for consistency), MeterProvider. Sets global MeterProvider. Returns provider and exporter for lifecycle management. On failure: logs warning, returns nil (fail-open).
- [ ] T016 [US2] Create `RegisterHTTPMetrics(mp metric.MeterProvider)` in `internal/telemetry/metrics.go`. Register `http.server.request_duration` (histogram: method, route, status_code), `http.server.active_requests` (updown gauge: method, route), `http.server.request_count` (counter: method, route, status_code). Note: `otelecho` middleware may auto-register HTTP metrics — verify during implementation and adjust accordingly.
- [ ] T017 [US2] Modify `internal/http/server.go` to register Prometheus `/metrics` endpoint at ROOT level (NOT `/api/v1/metrics`). Use `s.echo.GET(cfg.OTel.MetricsPath, echo.WrapHandler(promHandler))`. Only register when `promExporter != nil`. Verify `DefaultLoggingSkipper` already skips `/metrics` path (check `structured_logging.go:39`).
- [ ] T018 [US2] Modify `cmd/api/main.go` to initialize MeterProvider when `cfg.OTel.MetricsEnabled` is true. Call `telemetry.InitMeterProvider(cfg.OTel)`. Store provider and exporter for server and shutdown. Add MeterProvider shutdown in graceful shutdown sequence (after TracerProvider, before enforcer) with independent 5s timeout.
- [ ] T019 [US2] Add unit test `internal/telemetry/metrics_test.go`: `TestInitMeterProvider_CreatesProvider` (verify Prometheus exporter created, MeterProvider initialized), `TestInitMeterProvider_FailOpen` (verify nil return on failure).
- [ ] T020 [US2] Add integration test: verify `GET /metrics` returns Prometheus text format with `go_info` metric, verify `/metrics` requests do NOT appear in structured request logs (skipper check), verify `/api/v1/analytics/metrics` still works independently (no route collision).

**Checkpoint**: US2 complete — Prometheus `/metrics` endpoint works, HTTP metrics collected, no route collision with analytics.

---

## Phase 5: User Story 3 - Observability Context Integration (Priority: P3)

**Goal**: Ensure trace IDs, span IDs, and legacy trace IDs are correctly injected into structured logging across all request paths.

**Independent Test**: Make a request and verify log output contains `trace_id` (W3C format), `span_id`, and `legacy_trace_id` (UUID format) matching the active OpenTelemetry span.

- [ ] T021 [US3] Review and verify all log call sites in `internal/http/middleware/structured_logging.go` use the updated `extractTraceID()` with three return values. Ensure `span_id` and `legacy_trace_id` are always logged alongside `trace_id`. Verify NO other package injects trace_id fields (no otelslog bridge).
- [ ] T022 [US3] Verify `internal/logger/slog_logger.go` `log()` method correctly passes `span_id` and `legacy_trace_id` fields through `ExtractContextFields()` to all log levels (Debug, Info, Warn, Error).
- [ ] T023 [US3] Add acceptance test: enable OTel tracing + structured logging, make request, verify log entry contains exactly 1 `trace_id` field (no dual injection), 1 `span_id` field, and 1 `legacy_trace_id` field. Disable OTel, make request, verify `trace_id` = UUID format, `legacy_trace_id` = same UUID, `span_id` omitted.
- [ ] T024 [US3] Verify W3C trace context propagation: `curl -H "traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01" http://localhost:8080/api/v1/healthz` — assert server continues trace context (child span under parent trace ID).
- [ ] T025 [US3] Verify graceful shutdown: send SIGTERM, grep logs for "trace provider shut down" appearing BEFORE "database closed" and AFTER "workers stopped", within 5-second timeout.

**Checkpoint**: US3 complete — trace context fully integrated into structured logging, dual-format transition working.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Documentation, configuration examples, and final verification.

- [ ] T026 [P] Update `AGENTS.md` WHERE TO LOOK table with OTel entries (already done during planning — verify completeness).
- [ ] T027 [P] Update `docs/FEATURE_STATUS.md` with final implementation status (already updated to IN PROGRESS — change to ✅ COMPLETE after all phases pass).
- [ ] T028 Verify `go build ./...` compiles without errors.
- [ ] T029 Verify `go test -v -race ./tests/unit/...` passes (all existing + new OTel tests).
- [ ] T030 Verify `TELEMETRY_TRACES_ENABLED=false TELEMETRY_METRICS_ENABLED=false` results in near-zero overhead (no providers initialized, no middleware registered, no /metrics endpoint).

---

## Dependencies

```
Phase 1 (Setup) ──────────────────────── MUST complete first
    │
Phase 2 (Foundational) ────────────────── MUST complete before US work
    │
    ├── Phase 3 (US1: Tracing) ────────── Can start after Phase 2
    │       │
    │       └── Phase 5 (US3: Logging) ─── Depends on US1 (extractTraceID)
    │
    └── Phase 4 (US2: Metrics) ────────── Can start after Phase 2 (parallel with US1)
            │
Phase 6 (Polish) ─────────────────────── After all US phases
```

## Parallel Execution Opportunities

- **Phase 1**: T001 → T002 + T003 (parallel after dependencies)
- **Phase 2**: T004 + T005 (parallel, different functions) → T006 (depends on T004)
- **Phase 3 + Phase 4**: US1 and US2 CAN run in parallel after Phase 2
- **Phase 5**: US3 depends on US1 (needs extractTraceID changes)
- **Phase 6**: T026 + T027 (parallel), T028-T030 (sequential verification)

## Implementation Strategy

**MVP Scope**: Phase 1 + Phase 2 + Phase 3 (US1: Distributed Request Tracing)
- This delivers the core value: distributed tracing across services with W3C Trace Context propagation
- Metrics (US2) and logging integration (US3) can follow as incremental additions

**Risk Mitigation**:
- OTel providers fail-open: if initialization fails, API continues without tracing/metrics
- Feature toggles (`TELEMETRY_TRACES_ENABLED`, `TELEMETRY_METRICS_ENABLED`) allow safe rollout
- Dual-format trace IDs prevent breaking downstream consumers
- Independent shutdown timeout prevents OTel from starving other cleanup