# Implementation Plan: Circuit Breaker

**Branch**: `026-circuit-breaker` | **Date**: 2026-05-25 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/026-circuit-breaker/spec.md`

## Summary

Implement a Redis-backed circuit breaker system that protects outbound HTTP calls (SendGrid, SES, S3, webhook delivery) from cascading failures. The circuit breaker uses a wrapped HTTP client pattern (`CircuitBreakerHTTPClient`) that decorates the existing SSRF-safe `http.Client`, requiring no call-site changes beyond dependency injection. State is stored in Redis with a 30-second TTL (refreshed on every read/write) for multi-instance coordination. A typed `ErrCircuitOpen` sentinel error provides clear rejection semantics. 3 API endpoints provide observability and manual reset. EventBus integration emits state-change events. Audit logging records manual resets.

## Technical Context

**Language/Version**: Go 1.22+
**Primary Dependencies**: Echo v4, GORM, Casbin, Redis (cache.Driver), testcontainers-go
**Storage**: Redis only (no PostgreSQL table — circuit breaker state is ephemeral)
**Testing**: Go testing + testify/mock (unit), testcontainers-go (integration)
**Target Platform**: Linux server (Docker)
**Project Type**: REST API web service
**Performance Goals**: Circuit opens within 1s of threshold; rejected requests <1ms; API response <100ms
**Constraints**: Fail-open on Redis unavailable; 30s TTL on Redis keys; pre-registered breaker names only
**Scale/Scope**: 4 pre-registered breakers (sendgrid, ses, s3, webhook); multi-instance via Redis

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Production-Ready Foundation | ✅ PASS | Structured logging, context propagation, graceful shutdown, 80%+ test coverage |
| II. RBAC is Mandatory | ✅ PASS | `circuit_breaker:view` and `circuit_breaker:manage` permissions, handler-level enforcement |
| III. Soft Deletes | ⬜ N/A | No database table — Redis-backed ephemeral state only |
| IV. Stateless JWT + Revocation | ⬜ N/A | Not auth-related |
| V. PostgreSQL + Versioned Migrations | ⬜ N/A | No SQL migration needed |
| VI. Multi-Instance Consistency | ✅ PASS | Redis-backed state with 30s TTL + active refresh for cross-instance propagation |
| VII. Audit Logging | ✅ PASS | Manual resets audit-logged with actor, breaker name, previous state |
| VIII. Organization-Scoped Multi-Tenancy | ⬜ N/A | Circuit breaker is system-level, not org-scoped |
| IX. Event-Driven Architecture | ✅ PASS | EventBus event `circuit_breaker.state_changed` on state transitions |
| X. Background Job Processing | ⬜ N/A | No background worker needed — circuit breaker is synchronous state machine |

**Result**: ✅ No violations. Proceeding to Phase 0.

## Project Structure

### Documentation (this feature)

```text
specs/026-circuit-breaker/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── circuit-breaker-api-v1.md
└── tasks.md             # Phase 2 output (/speckit.tasks)
```

### Source Code (repository root)

```text
internal/
├── config/
│   └── circuit_breaker.go          # CircuitBreakerConfig with env var defaults
├── domain/
│   └── circuit_breaker.go          # State, Metrics, DTOs, event constants
├── cache/
│   ├── cache.go                    # Extended Driver interface with IncrBy (already exists)
│   ├── redis.go                    # Redis Driver implementation (already exists)
│   ├── memory.go                   # Memory Driver implementation (already exists)
│   └── noop.go                     # Noop Driver implementation (already exists)
├── service/
│   ├── circuit_breaker.go          # CircuitBreakerService: state machine, Execute, GetState, Reset
│   └── circuit_breaker_http_client.go  # CircuitBreakerHTTPClient decorator
├── http/
│   ├── handler/
│   │   └── circuit_breaker.go     # 3 HTTP endpoints + RequirePermission middleware
│   ├── middleware/
│   │   └── (existing middleware unchanged)
│   └── request/
│       └── circuit_breaker.go      # Request/response DTOs (minimal — no create/update)
├── repository/
│   └── (no repository — Redis-backed via cache.Driver)
└── permission/
    └── (permissions.yaml updated with 2 new permissions)

config/
└── permissions.yaml                # Add circuit_breaker:view, circuit_breaker:manage

cmd/api/
└── main.go                         # DI wiring: config → service → handler → routes → EventBus → startup

tests/
├── unit/
│   ├── service/
│   │   ├── circuit_breaker_test.go          # State machine unit tests
│   │   └── circuit_breaker_http_client_test.go  # HTTP client decorator tests
│   └── http/
│       └── handler/
│           └── circuit_breaker_test.go      # Handler unit tests
└── integration/
    └── circuit_breaker_test.go              # Integration tests (testcontainers)
```

**Structure Decision**: Follows existing project conventions exactly — domain entities, service layer, handler layer, config, DI wiring in cmd/api/main.go. No repository layer since state is Redis-backed via cache.Driver.

## Complexity Tracking

> No constitution violations detected. This section is empty.