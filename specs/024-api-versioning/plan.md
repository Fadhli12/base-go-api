# Implementation Plan: API Versioning

**Branch**: `024-api-versioning` | **Date**: 2026-05-19 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/024-api-versioning/spec.md`

## Summary

Add URL-based API versioning infrastructure with RFC 8594 deprecation headers, sunset enforcement, version context middleware, and version-aware response envelopes. This is pure middleware/config/routing infrastructure — no database migration needed. Creates the foundation for future v2 routes while adding deprecation signals to existing v1 routes.

## Technical Context

**Language/Version**: Go 1.22+
**Primary Dependencies**: Echo v4 (labstack/echo), existing middleware stack
**Storage**: N/A (no database changes)
**Testing**: Go test + testify (unit), testcontainers-go (integration if needed)
**Target Platform**: Linux server (Docker)
**Project Type**: REST API web service
**Performance Goals**: <1ms middleware overhead per request; zero impact when deprecation not configured
**Constraints**: Must NOT break any existing v1 routes; must be backward compatible; no DB migration
**Scale/Scope**: 17+ feature modules, 50+ endpoints under /api/v1

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Production-Ready | ✅ PASS | Handles edge cases (missing config, zero-value dates, Redis failures N/A) |
| II. RBAC Mandatory | ✅ PASS | No RBAC needed — infrastructure-level, no permission checks |
| III. Soft Deletes | ✅ PASS | No database changes, no entities |
| IV. Stateless JWT | ✅ PASS | No changes to auth; versioning is orthogonal to JWT |
| V. PostgreSQL + Versioned Migrations | ✅ PASS | No migration needed — pure middleware |
| VI. Multi-Instance Consistency | ✅ PASS | No caching needed; version config is local to each instance |
| VII. Audit Logging | ✅ PASS | No mutations to audit (infrastructure middleware only) |
| VIII. Organization Scoping | ✅ PASS | Version headers apply uniformly; no org-scoped behavior |
| IX. Event-Driven | ✅ PASS | No EventBus integration needed for version middleware |
| X. Background Jobs | ✅ PASS | No background processing needed |

**No violations. All gates pass.**

## Project Structure

### Documentation (this feature)

```text
specs/024-api-versioning/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── versioning-middleware.md
└── checklists/
    └── requirements.md  # Spec quality checklist
```

### Source Code (repository root)

```text
internal/
├── config/
│   └── versioning.go                     # VersioningConfig struct with env vars
├── http/
│   ├── middleware/
│   │   ├── api_version.go                 # Version context + header middleware
│   │   ├── api_version_deprecation.go     # RFC 8594 deprecation headers middleware
│   │   ├── api_version_sunset.go          # Sunset enforcement (410 Gone) middleware
│   │   └── api_version_test.go            # Unit tests for version middleware
│   ├── response/
│   │   └── envelope.go                    # Update Meta struct to include api_version
│   └── server.go                          # Wire v2 group + version middleware
cmd/
└── api/
    └── main.go                            # Update Swagger config for versioning
migrations/                                # NONE — no DB changes
tests/
└── unit/
    └── api_version_middleware_test.go      # Unit tests for middleware
```

**Structure Decision**: Follows existing project layout exactly. New files in `internal/config/`, `internal/http/middleware/`, and `internal/http/response/`. No new domain, repository, or service layers needed.

## Complexity Tracking

> No constitution violations. Table left empty.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| (none)    |            |                                      |

## Implementation Phases

### Phase 1: Config + Version Context Middleware (Core)

**Goal**: Create VersioningConfig and API version context middleware that sets version in Echo context and adds `X-API-Version` response header.

**Files Changed**:
- `internal/config/versioning.go` (NEW) — VersioningConfig struct
- `internal/config/config.go` (MODIFY) — Add Versioning field to Config struct + parser
- `internal/http/middleware/api_version.go` (NEW) — VersionContext middleware
- `internal/http/response/envelope.go` (MODIFY) — Add ApiVersion to Meta struct

**Commit**: `feat(024): add versioning config and version context middleware`

### Phase 2: Deprecation Headers Middleware (RFC 8594)

**Goal**: Create deprecation headers middleware that adds `Deprecation`, `Sunset`, and `Link` headers to responses from deprecated API versions.

**Files Changed**:
- `internal/http/middleware/api_version_deprecation.go` (NEW) — DeprecationHeaders middleware
- `internal/http/middleware/api_version_deprecation_test.go` (NEW) — Unit tests

**Commit**: `feat(024): add RFC 8594 deprecation headers middleware`

### Phase 3: Sunset Enforcement Middleware (410 Gone)

**Goal**: Create sunset enforcement middleware that returns 410 Gone for API versions past their sunset date.

**Files Changed**:
- `internal/http/middleware/api_version_sunset.go` (NEW) — SunsetEnforcement middleware
- `internal/http/middleware/api_version_sunset_test.go` (NEW) — Unit tests

**Commit**: `feat(024): add sunset enforcement middleware`

### Phase 4: Server Wiring + v2 Route Group

**Goal**: Wire all versioning middleware into the Echo server, create v2 route group, update response helpers, add versioning headers to CORS expose-headers, and add version-aware swagger support.

**Files Changed**:
- `internal/http/server.go` (MODIFY) — Wire versioning middleware, create v2 group placeholder, add versioning headers to CORS expose-headers
- `internal/http/response/envelope.go` (MODIFY) — Update SuccessWithContext/ErrorWithContext to include api_version
- `cmd/api/main.go` (MODIFY) — Update Swagger config for versioning
- `tests/unit/response_test.go` (NEW) — Unit tests for version-aware envelope

**Commit**: `feat(024): wire versioning middleware into server, add v2 route group`

### Phase 5: Integration Tests + Documentation

**Goal**: Integration tests for versioning middleware, update FEATURE_STATUS.md and AGENTS.md.

**Files Changed**:
- `tests/integration/api_version_test.go` (NEW) — Integration tests
- `docs/FEATURE_STATUS.md` (MODIFY) — Add API Versioning section
- `AGENTS.md` (MODIFY) — Add to WHERE TO LOOK and CODE MAP

**Commit**: `docs(024): update FEATURE_STATUS and AGENTS.md for API versioning`

## Key Architecture Decisions

### Decision 1: Version Middleware Chain Position

**Decision**: Version middleware runs inside the v1/v2 route groups, NOT in the global middleware chain.

**Rationale**: Health check endpoints (`/healthz`, `/readyz`) and swagger docs should NOT receive version headers. Placing version middleware at the group level ensures only `/api/{version}/*` routes get versioning behavior.

**Alternative Rejected**: Global middleware — would add version headers to health checks and swagger endpoints, which is incorrect.

### Decision 2: Version Context via Echo Set, Not Context Value

**Decision**: Use `c.Set("api_version", version)` to store version in Echo context.

**Rationale**: Follows existing project pattern (see `middleware/jwt.go` storing user claims, `middleware/organization.go` storing org ID). Echo's `Set/Get` is type-safe, simpler than `context.WithValue`, and consistent with project conventions.

**Alternative Rejected**: `context.WithValue` — requires wrapping request, less consistent with project patterns.

### Decision 3: Sunset Enforcement Before Handler Execution

**Decision**: Sunset enforcement middleware runs before route handlers, short-circuiting with 410 Gone.

**Rationale**: If the sunset date has passed, there's no point executing any handler logic. This is more efficient than checking sunset in every handler, and ensures consistent 410 responses even for routes that might not have explicit sunset checks.

**Alternative Rejected**: Handler-level sunset checks — would require every handler to check sunset, inconsistent with DRY principle.

### Decision 4: Config-Driven Version Lifecycle

**Decision**: All version lifecycle data (deprecation date, sunset date, migration URL) comes from `VersioningConfig` struct via environment variables, not from a database.

**Rationale**: Version lifecycle changes are deployment-level decisions, not runtime data. Using environment variables follows the existing project config pattern (compare IdempotencyConfig, SessionConfig, SSRFConfig). No database migration means zero-downtime deployment.

**Alternative Rejected**: Database-stored version metadata — adds complexity for data that changes rarely and is deployment-specific.

### Decision 5: Meta.ApiVersion Field in Response Envelope

**Decision**: Add `api_version` field to the `Meta` struct in response envelope.

**Rationale**: This provides programmatic version discovery without relying solely on URL paths or headers. Consumers can parse the response body to determine the API version. This follows the existing `Meta` struct pattern (`RequestID`, `Timestamp`).

**Alternative Rejected**: Header-only version discovery — less ergonomic for API consumers who parse response bodies.

### Decision 6: v2 Group as Empty Placeholder

**Decision**: Create a v2 route group in server.go with only a health/status endpoint, leaving room for future v2 handlers.

**Rationale**: Demonstrates the versioning infrastructure works without committing to any v2 endpoints. Provides a concrete example for platform engineers to follow when adding v2 routes. The v2 group gets the same middleware stack as v1 except deprecation headers.

**Alternative Rejected**: No v2 group until needed — would mean the versioning infrastructure can't be verified until a v2 feature is actually built.

### Decision 7: Swagger Per-Version Support

**Decision**: Update Swagger config to support versioned API documentation (`/swagger/v1/`, potential `/swagger/v2/`).

**Rationale**: Each API version needs its own documentation. Echo's echo-swagger supports `@BasePath` annotation which can be version-specific.

**Alternative Rejected**: Single swagger for all versions — would be confusing and inaccurate when v2 introduces breaking changes.

### Decision 8: URL Path Exclusively Determines Version (CL-001)

**Decision**: The URL path (`/api/v1/`, `/api/v2/`) exclusively determines the API version. Request headers like `X-API-Version` are ignored. The response `X-API-Version` header always reflects the URL-determined version.

**Rationale**: Aligns with the "URL versioning only" approach. A request `X-API-Version` header conflicting with the URL path creates ambiguity. Consumers should rely on the URL path, not request headers, to select the API version.

**Alternative Rejected**: Header override or 400 rejection — both add complexity and contradict the URL versioning model.

### Decision 9: Versioning Headers in CORS Expose-Headers (CL-002)

**Decision**: Add `X-API-Version`, `Deprecation`, `Sunset`, and `Link` to the CORS `Access-Control-Expose-Headers` allowlist so browser-based consumers can programmatically read these headers from cross-origin responses.

**Rationale**: Without `Access-Control-Expose-Headers`, browsers hide custom headers from `fetch()`/`XMLHttpRequest` in cross-origin scenarios. RFC 8594 deprecation headers are only useful if consumers can read them — making them invisible to browser JS defeats their purpose.

**Alternative Rejected**: Skip CORS changes (headers invisible to cross-origin JS) — contradicts RFC 8594 intent. Configurable flag adds unnecessary complexity for a feature that should be on by default.

## Downstream Effects

### On Existing Code

- `internal/http/response/envelope.go` — Meta struct gains `ApiVersion` field (backward compatible — JSON omitempty)
- `internal/http/server.go` — Add v2 route group and versioning middleware wiring
- `internal/config/config.go` — Add Versioning field to Config struct and parser
- `cmd/api/main.go` — Minor: Swagger config update for version annotation

### On Future Features

- When creating a v2 endpoint, developers add handlers to the v2 group using the same `RegisterRoutes` pattern
- V2 handlers can share services with v1 handlers — service layer stays version-agnostic
- Breaking changes in v2 are isolated to the v2 route group