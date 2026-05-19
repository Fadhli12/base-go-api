# Research: API Versioning (024)

**Branch**: `024-api-versioning` | **Date**: 2026-05-19

## Research Tasks

### RT-1: RFC 8594 Deprecation Header Specification

**Decision**: Implement all three RFC 8594 headers: `Deprecation`, `Sunset`, and `Link`.

**Rationale**: RFC 8594 defines the `Sunset` header field for indicating that a resource will become unresponsive. The `Deprecation` header (IETF draft) signals that a resource is deprecated but still functional. The `Link` header with `rel="deprecation"` provides migration documentation. Together, these three headers give API consumers complete lifecycle information.

**Key Format Details**:
- `Deprecation` header value: Unix timestamp prefixed with `@` (e.g., `@1735689600`) or boolean `true` for untimestamped deprecation
- `Sunset` header value: HTTP-date format (e.g., `Thu, 31 Dec 2026 23:59:59 GMT`)
- `Link` header value: URL with `rel="deprecation"` (e.g., `</api/v2-migration>; rel="deprecation"`)

**Alternatives Considered**:
- Header-based versioning (`Accept: application/vnd.api+json;version=2`) — rejected per V2 spec (URL versioning only)
- Custom headers (`X-API-Deprecated`, `X-API-Sunset`) — rejected in favor of RFC standard

### RT-2: Echo v4 Route Group Versioning Pattern

**Decision**: Use Echo's `Group()` method to create separate route groups for each API version, with version-specific middleware applied at the group level.

**Rationale**: Echo's `Group()` method creates a route prefix with shared middleware. This is the canonical pattern for URL-based API versioning in Echo. Each version group can have its own middleware stack (e.g., deprecation headers on v1 only).

**Pattern**:
```go
v1 := s.echo.Group("/api/v1")
v1.Use(middleware.APIVersion(versioning.V1Config))
v1.Use(middleware.DeprecationHeaders(versioning.V1Deprecation))
v1.Use(middleware.SunsetEnforcement(versioning.V1Sunnet))

v2 := s.echo.Group("/api/v2")
v2.Use(middleware.APIVersion(versioning.V2Config))
// No deprecation headers on v2 (current version)
```

**Alternatives Considered**:
- Path param versioning (`/api/:version/users`) — rejected: less explicit, complicates route naming
- Header-based versioning middleware — rejected per V2 spec

### RT-3: Version Context Propagation

**Decision**: Use Echo's `c.Set("api_version", version)` for version context storage, consistent with existing patterns for user claims (`c.Get("user")`) and organization ID (`c.Get("organization_id")`).

**Rationale**: The project already uses Echo's `Set/Get` for context values. Using the same pattern keeps consistency. A helper function `GetAPIVersion(c echo.Context) string` will be provided for extraction, mirroring `GetUserID()` and `GetOrganizationID()`.

**Alternatives Considered**:
- `context.WithValue()` — rejected: requires request wrapping, less consistent with project
- Separate middleware that injects version into request struct — rejected: unnecessary complexity

### RT-4: Sunset Enforcement Strategy

**Decision**: Sunset enforcement middleware runs at the group level, before any route handler. If the sunset date has passed, it returns 410 Gone with a JSON error body containing migration guidance.

**Rationale**: Short-circuiting at middleware level is more efficient than checking sunset in every handler. The 410 Gone response includes a link to migration documentation, helping consumers transition. This is configurable via `API_SUNSET_ENFORCE` env var to allow gradual rollout.

**410 Response Format**:
```json
{
  "error": {
    "code": "API_SUNSET",
    "message": "This API version has been retired. Please migrate to v2.",
    "details": "Sunset date: 2026-12-31. Migration guide: https://docs.example.com/api/v2-migration"
  },
  "meta": {
    "api_version": "v1",
    "request_id": "abc-123",
    "timestamp": "2027-01-15T10:00:00Z"
  }
}
```

**Alternatives Considered**:
- Handler-level sunset checks — rejected: inconsistent, requires changes everywhere
- 301 Redirect to successor version — rejected: changes HTTP method semantics, not per RFC 8594

### RT-5: Config-Driven Version Lifecycle

**Decision**: All version lifecycle data stored in `VersioningConfig` struct, populated from environment variables.

**Config Structure**:
```go
type VersioningConfig struct {
    CurrentVersion     string        `mapstructure:"api_current_version"`
    DeprecatedVersions []string      `mapstructure:"api_deprecated_versions"`
    SunsetDate         time.Time     `mapstructure:"api_sunset_date"`
    SunsetEnforce      bool          `mapstructure:"api_sunset_enforce"`
    MigrationURL       string        `mapstructure:"api_migration_url"`
    EnableVersionHeader bool         `mapstructure:"api_version_header"`
}
```

**Environment Variables**:
| Variable | Default | Description |
|----------|---------|-------------|
| `API_CURRENT_VERSION` | `v1` | Active API version |
| `API_DEPRECATED_VERSIONS` | `` | Comma-separated list of deprecated versions |
| `API_SUNSET_DATE` | `` | RFC3339 date when v1 will become unresponsive |
| `API_SUNSET_ENFORCE` | `false` | Enable/disable 410 Gone enforcement |
| `API_MIGRATION_URL` | `` | URL for v2 migration documentation |
| `API_VERSION_HEADER` | `true` | Enable/disable X-API-Version response header |

**Rationale**: Follows established project config pattern (see IdempotencyConfig, SessionConfig, OAuthConfig). Environment variables are deployment-specific, not runtime data. Changes require a restart (acceptable for version lifecycle changes).

**Alternatives Considered**:
- Database-stored version config — rejected: over-engineered for data that changes rarely
- Hot-reload via config file — rejected: adds complexity; version lifecycle changes are deployment events

### RT-6: Response Envelope Version Metadata

**Decision**: Add `ApiVersion string` field to the `Meta` struct in response envelope.

**Current Meta struct** (response/envelope.go):
```go
type Meta struct {
    RequestID string `json:"request_id"`
    Timestamp string `json:"timestamp"`
}
```

**Updated Meta struct**:
```go
type Meta struct {
    RequestID  string `json:"request_id"`
    Timestamp   string `json:"timestamp"`
    APIVersion  string `json:"api_version,omitempty"`
}
```

**Rationale**: Adding `ApiVersion` with `omitempty` tag ensures backward compatibility — existing responses that don't set the version field will not include it in JSON output. New responses will include `"api_version": "v1"` in meta.

**Alternatives Considered**:
- Separate `X-API-Version` header only — rejected: less discoverable for consumers parsing response bodies
- Version in response `data` object — rejected: violates existing envelope pattern

### RT-7: Swagger Versioning Support

**Decision**: Update Swagger config to support version-specific API documentation.

**Implementation**:
1. Change `@BasePath` from `/api/v1` to dynamic based on config
2. Add `API_CURRENT_VERSION` to Swagger info
3. Provide separate Swagger endpoints per version (`/swagger/v1/`, potential `/swagger/v2/`)

**Rationale**: Each API version needs its own documentation. The `echo-swagger` package supports `@BasePath` annotation in main.go that can be configured per version group.

**Alternatives Considered**:
- Single swagger with version selector — rejected: echo-swagger doesn't support this natively
- No swagger changes — rejected: documentation would be incorrect for v2 when it arrives

### RT-8: v2 Route Group as Placeholder

**Decision**: Create an empty v2 route group with a single health endpoint (`GET /api/v2/healthz`) that returns `{"status": "ok", "api_version": "v2"}`.

**Rationale**: This proves the versioning infrastructure works end-to-end. When a v2 feature is needed, developers simply add routes to the v2 group using the same patterns as v1. The v2 group gets all the same middleware as v1 except deprecation headers.

**Alternatives Considered**:
- No v2 group until needed — rejected: versioning infrastructure can't be verified without it
- Full v2 clone of v1 routes — rejected: premature, v1 and v2 will diverge when breaking changes occur