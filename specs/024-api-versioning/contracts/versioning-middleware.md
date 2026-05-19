# Versioning Middleware Contract

**Branch**: `024-api-versioning` | **Date**: 2026-05-19

## API Version Context Middleware

### Function Signature

```go
package middleware

// APIVersionConfig holds configuration for the API version middleware.
type APIVersionConfig struct {
    Version          string
    EnableVersionHeader bool
}

// APIVersion returns middleware that sets the API version in context and headers.
func APIVersion(config APIVersionConfig) echo.MiddlewareFunc
```

### Behavior

**When `EnableVersionHeader` is true (default)**:
- Sets `X-API-Version: <version>` response header on every response
- Sets `api_version` in Echo context (accessible via `GetAPIVersion(c)`)

**When `EnableVersionHeader` is false**:
- Sets `api_version` in Echo context only (no response header)
- Used for testing or when version should be internal-only

### Context Helper

```go
// GetAPIVersion extracts the API version from Echo context.
// Returns "v1" as default if no version is set.
func GetAPIVersion(c echo.Context) string
```

### Applied At

Applied as group-level middleware to each API version group:
```go
v1 := s.echo.Group("/api/v1")
v1.Use(middleware.APIVersion(middleware.APIVersionConfig{
    Version:             "v1",
    EnableVersionHeader: cfg.Versioning.EnableVersionHeader,
}))
```

---

## Deprecation Headers Middleware

### Function Signature

```go
package middleware

// DeprecationConfig holds RFC 8594 deprecation parameters.
type DeprecationConfig struct {
    Version       string        // API version being deprecated (e.g., "v1")
    DeprecatedAt  time.Time     // When deprecation started (Unix timestamp for header)
    SunsetDate    time.Time     // When version will be retired (HTTP-date for header, zero = no sunset)
    MigrationURL  string        // URL for migration documentation (Link header)
}

// DeprecationHeaders returns middleware that adds RFC 8594 deprecation headers.
func DeprecationHeaders(config DeprecationConfig) echo.MiddlewareFunc
```

### Headers Added

| Header | Condition | Format | Example |
|--------|-----------|--------|---------|
| `Deprecation` | Always (when config provided) | `@<unix_timestamp>` or `true` | `@1735689600` |
| `Sunset` | Only if `SunsetDate` is non-zero | HTTP-date format | `Thu, 31 Dec 2026 23:59:59 GMT` |
| `Link` | Only if `MigrationURL` is non-empty | `<url>; rel="deprecation"` | `</api/v2-migration>; rel="deprecation"` |

### RFC 8594 Compliance

- `Deprecation` header uses Unix timestamp format: `@<unix_seconds>` per IETF draft
- `Sunset` header uses HTTP-date format per RFC 8594 Section 1
- `Link` header uses `rel="deprecation"` per RFC 8594 Section 3

### Applied At

Applied to deprecated version groups only:
```go
// Only on v1 if it's deprecated
if cfg.Versioning.IsDeprecated("v1") {
    v1.Use(middleware.DeprecationHeaders(middleware.DeprecationConfig{
        Version:      "v1",
        DeprecatedAt: cfg.Versioning.GetDeprecatedAt("v1"),
        SunsetDate:   cfg.Versioning.SunsetDate,
        MigrationURL: cfg.Versioning.MigrationURL,
    }))
}
```

---

## Sunset Enforcement Middleware

### Function Signature

```go
package middleware

// SunsetConfig holds sunset enforcement parameters.
type SunsetConfig struct {
    SunsetDate    time.Time     // When version is retired
    MigrationURL  string        // URL for migration documentation
    EnableEnforce bool          // Whether to enforce sunset (410 Gone)
}

// SunsetEnforcement returns middleware that blocks requests past sunset date.
func SunsetEnforcement(config SunsetConfig) echo.MiddlewareFunc
```

### Behavior

**When current time is past `SunsetDate` and `EnableEnforce` is true**:
- Returns HTTP 410 Gone
- Response body follows project error envelope format
- Does NOT call next handler (short-circuits)

**When current time is before `SunsetDate` or `EnableEnforce` is false**:
- Passes through to next handler (no intervention)

**When `SunsetDate` is zero value**:
- Passes through to next handler (no sunset configured)

### 410 Gone Response Format

```json
{
  "error": {
    "code": "API_SUNSET",
    "message": "This API version (v1) has been retired.",
    "details": "Sunset date: 2026-12-31. Please migrate to the current API version. See: https://docs.example.com/api/v2-migration"
  },
  "meta": {
    "api_version": "v1",
    "request_id": "req_abc123",
    "timestamp": "2027-01-15T10:00:00Z"
  }
}
```

### Applied At

Applied to version groups that have sunset configured:
```go
// Only if sunset enforcement is enabled and date is set
if cfg.Versioning.SunsetEnforce && !cfg.Versioning.SunsetDate.IsZero() {
    v1.Use(middleware.SunsetEnforcement(middleware.SunsetConfig{
        SunsetDate:    cfg.Versioning.SunsetDate,
        MigrationURL: cfg.Versioning.MigrationURL,
        EnableEnforce: cfg.Versioning.SunsetEnforce,
    }))
}
```

### Middleware Ordering

**Critical**: Sunset enforcement MUST be applied BEFORE route handlers but AFTER version context middleware:
```go
v1.Use(middleware.APIVersion(...))           // 1. Set version in context
v1.Use(middleware.DeprecationHeaders(...))    // 2. Add deprecation headers
v1.Use(middleware.SunsetEnforcement(...))     // 3. Short-circuit if past sunset
// 4. Then regular middleware: JWT, Permission, Audit, etc.
```

---

## Response Envelope Contract

### Meta Struct Update

```go
type Meta struct {
    RequestID  string `json:"request_id"`
    Timestamp   string `json:"timestamp"`
    APIVersion  string `json:"api_version,omitempty"`
}
```

### Behavior

- `api_version` is populated from Echo context (`GetAPIVersion(c)`)
- If no version is in context, defaults to `"v1"`
- `omitempty` tag ensures backward compatibility — responses without a version set don't include the field

### Example Responses

**v1 response with deprecation**:
```json
HTTP/1.1 200 OK
X-API-Version: v1
Deprecation: @1735689600
Sunset: Thu, 31 Dec 2026 23:59:59 GMT
Link: </api/v2-migration>; rel="deprecation"

{
  "data": { ... },
  "meta": {
    "api_version": "v1",
    "request_id": "req_abc123",
    "timestamp": "2026-05-19T10:00:00Z"
  }
}
```

**v2 response (current, no deprecation)**:
```json
HTTP/1.1 200 OK
X-API-Version: v2

{
  "data": { ... },
  "meta": {
    "api_version": "v2",
    "request_id": "req_def456",
    "timestamp": "2026-05-19T10:00:00Z"
  }
}
```

**v1 response after sunset (410 Gone)**:
```json
HTTP/1.1 410 Gone
X-API-Version: v1

{
  "error": {
    "code": "API_SUNSET",
    "message": "This API version (v1) has been retired.",
    "details": "Sunset date: 2026-12-31. Please migrate to the current API version. See: https://docs.example.com/api/v2-migration"
  },
  "meta": {
    "api_version": "v1",
    "request_id": "req_ghi789",
    "timestamp": "2027-01-15T10:00:00Z"
  }
}
```

---

## Config Contract

### VersioningConfig

```go
type VersioningConfig struct {
    CurrentVersion      string        `mapstructure:"api_current_version"`
    DeprecatedVersions  []string      `mapstructure:"api_deprecated_versions"`
    SunsetDate          time.Time     `mapstructure:"api_sunset_date"`
    SunsetEnforce       bool          `mapstructure:"api_sunset_enforce"`
    MigrationURL        string        `mapstructure:"api_migration_url"`
    EnableVersionHeader  bool         `mapstructure:"api_version_header"`
}
```

### Default Values

| Field | Default | Env Var |
|-------|---------|---------|
| CurrentVersion | `"v1"` | `API_CURRENT_VERSION` |
| DeprecatedVersions | `[]` (empty) | `API_DEPRECATED_VERSIONS` (comma-separated) |
| SunsetDate | zero time | `API_SUNSET_DATE` (RFC3339) |
| SunsetEnforce | `false` | `API_SUNSET_ENFORCE` |
| MigrationURL | `""` | `API_MIGRATION_URL` |
| EnableVersionHeader | `true` | `API_VERSION_HEADER` |

### Helper Methods

```go
// IsDeprecated checks if a version is in the deprecated list.
func (c VersioningConfig) IsDeprecated(version string) bool

// GetDeprecatedAt returns the deprecation timestamp for a version.
// Currently returns the config's sunset date (single date for all deprecated versions).
// Future: per-version deprecation dates.
func (c VersioningConfig) GetDeprecatedAt(version string) time.Time
```

---

## v2 Route Group Contract

### Server Wiring

```go
// In server.go RegisterRoutes():

// API v1 routes (existing)
v1 := s.echo.Group("/api/v1")
v1.Use(middleware.APIVersion(middleware.APIVersionConfig{
    Version:             "v1",
    EnableVersionHeader: cfg.Versioning.EnableVersionHeader,
}))

// Add deprecation headers if v1 is deprecated
if cfg.Versioning.IsDeprecated("v1") {
    v1.Use(middleware.DeprecationHeaders(middleware.DeprecationConfig{
        Version:       "v1",
        DeprecatedAt:  cfg.Versioning.GetDeprecatedAt("v1"),
        SunsetDate:    cfg.Versioning.SunsetDate,
        MigrationURL:  cfg.Versioning.MigrationURL,
    }))
}

// Add sunset enforcement if enabled
if cfg.Versioning.SunsetEnforce && !cfg.Versioning.SunsetDate.IsZero() {
    v1.Use(middleware.SunsetEnforcement(middleware.SunsetConfig{
        SunsetDate:    cfg.Versioning.SunsetDate,
        MigrationURL:  cfg.Versioning.MigrationURL,
        EnableEnforce: cfg.Versioning.SunsetEnforce,
    }))
}

// API v2 routes (placeholder for future expansion)
v2 := s.echo.Group("/api/v2")
v2.Use(middleware.APIVersion(middleware.APIVersionConfig{
    Version:             "v2",
    EnableVersionHeader: cfg.Versioning.EnableVersionHeader,
}))

// v2 health endpoint (demonstrates versioning works)
v2.GET("/healthz", func(c echo.Context) error {
    return c.JSON(http.StatusOK, map[string]string{
        "status":      "ok",
        "api_version": "v2",
    })
})
```

### No New Permissions

This feature is infrastructure-level. No Casbin permissions or role checks are needed.