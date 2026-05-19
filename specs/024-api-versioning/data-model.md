# Data Model: API Versioning (024)

**Branch**: `024-api-versioning` | **Date**: 2026-05-19

## Overview

This feature has **no database entities**. API versioning is purely middleware, configuration, and routing infrastructure. The "data model" consists of configuration structs and middleware state.

## Configuration Entity

### VersioningConfig

**Location**: `internal/config/versioning.go`

**Purpose**: Drive all versioning behavior from environment variables.

```
VersioningConfig
├── CurrentVersion: string       (default: "v1")
├── DeprecatedVersions: []string (default: [])
├── SunsetDate: time.Time       (default: zero value = no sunset)
├── SunsetEnforce: bool          (default: false)
├── MigrationURL: string         (default: "")
└── EnableVersionHeader: bool    (default: true)
```

**Environment Variable Mapping**:

| Field | Env Var | Default | Description |
|-------|---------|---------|-------------|
| CurrentVersion | `API_CURRENT_VERSION` | `v1` | The active/current API version |
| DeprecatedVersions | `API_DEPRECATED_VERSIONS` | `` (empty) | Comma-separated list of deprecated versions |
| SunsetDate | `API_SUNSET_DATE` | `` (empty = no sunset) | RFC3339 date when deprecated version becomes unresponsive |
| SunsetEnforce | `API_SUNSET_ENFORCE` | `false` | Enable/disable 410 Gone enforcement |
| MigrationURL | `API_MIGRATION_URL` | `` | URL for v2 migration documentation |
| EnableVersionHeader | `API_VERSION_HEADER` | `true` | Enable/disable X-API-Version response header |

**Config Parser**: `parseVersioningConfig(v *viper.Viper, cfg *Config) error` following existing pattern.

**Integration into Config struct** (`internal/config/config.go`):
```go
type Config struct {
    // ... existing fields ...
    Versioning VersioningConfig `mapstructure:"versioning"`
}
```

## Middleware Entities

### APIVersionMiddleware

**Location**: `internal/http/middleware/api_version.go`

**Purpose**: Set `api_version` in Echo context and add `X-API-Version` response header.

**State**:
```
APIVersionMiddleware
├── version: string              (e.g., "v1", "v2")
├── enableHeader: bool           (from VersioningConfig.EnableVersionHeader)
└── next: echo.HandlerFunc       (chain continuation)
```

**Context Values Set**:
- `api_version` → string (e.g., "v1", "v2")

**Response Headers Set**:
- `X-API-Version` → string (e.g., "v1", "v2") — only if `enableHeader` is true

### DeprecationMiddleware

**Location**: `internal/http/middleware/api_version_deprecation.go`

**Purpose**: Add RFC 8594 deprecation headers for deprecated API versions.

**State**:
```
DeprecationMiddleware
├── version: string              (e.g., "v1")
├── deprecatedAt: time.Time     (when this version was deprecated)
├── sunsetDate: time.Time        (when this version will be retired, zero = no sunset)
├── migrationURL: string          (link to migration docs)
└── next: echo.HandlerFunc
```

**Response Headers Set** (conditionally):
- `Deprecation` → `@<unix_timestamp>` — always set if version is in deprecated list
- `Sunset` → `<HTTP-date>` — set only if sunsetDate is non-zero
- `Link` → `<migration_url>; rel="deprecation"` — set only if migrationURL is non-empty

### SunsetEnforcementMiddleware

**Location**: `internal/http/middleware/api_version_sunset.go`

**Purpose**: Return 410 Gone for requests to API versions past their sunset date.

**State**:
```
SunsetEnforcementMiddleware
├── sunsetDate: time.Time     (when this version was retired)
├── migrationURL: string      (link to migration docs)
└── next: echo.HandlerFunc
```

**Behavior**:
- If `time.Now().After(sunsetDate)` → return 410 Gone with JSON error body
- Error body format follows project error envelope pattern:
  ```json
  {
    "error": {
      "code": "API_SUNSET",
      "message": "This API version has been retired.",
      "details": "Please migrate to v2. See: <migration_url>"
    },
    "meta": {
      "api_version": "v1",
      "request_id": "...",
      "timestamp": "..."
    }
  }
  ```

## Response Envelope Modification

### Meta Struct Update

**Location**: `internal/http/response/envelope.go`

**Current**:
```go
type Meta struct {
    RequestID string `json:"request_id"`
    Timestamp string `json:"timestamp"`
}
```

**Updated**:
```go
type Meta struct {
    RequestID  string `json:"request_id"`
    Timestamp   string `json:"timestamp"`
    APIVersion  string `json:"api_version,omitempty"`
}
```

**Helper Functions** (in middleware/api_version.go):
```go
func GetAPIVersion(c echo.Context) string {
    v, _ := c.Get("api_version").(string)
    if v == "" {
        return "v1" // default
    }
    return v
}
```

**Integration**: Update `SuccessWithContext` and `ErrorWithContext` to populate `ApiVersion` from Echo context.

## No Database Tables

This feature requires **no database migration**. All versioning state is configuration-driven via environment variables.