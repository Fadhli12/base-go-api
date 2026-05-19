# Quick Start: API Versioning (024)

**Branch**: `024-api-versioning` | **Date**: 2026-05-19

## Prerequisites

- Existing Go API Base project running
- No database migration required
- No external dependencies needed

## Setup

### 1. Configuration

Add the following environment variables to your `.env` file:

```bash
# API Versioning Configuration
API_CURRENT_VERSION=v1                    # Active API version (default: v1)
API_DEPRECATED_VERSIONS=                   # Comma-separated list of deprecated versions (default: empty)
API_SUNSET_DATE=                           # RFC3339 date when v1 will be retired (default: empty = no sunset)
API_SUNSET_ENFORCE=false                  # Enable 410 Gone enforcement (default: false)
API_MIGRATION_URL=                        # URL for v2 migration docs (default: empty)
API_VERSION_HEADER=true                   # Enable X-API-Version response header (default: true)
```

### 2. Gradual Deprecation Timeline

**Phase 1 — Announce deprecation (no sunset yet):**
```bash
API_CURRENT_VERSION=v1
API_DEPRECATED_VERSIONS=v1
API_MIGRATION_URL=https://docs.example.com/api/v2-migration
# No sunset date yet — v1 still works normally
```

**Phase 2 — Set sunset date (6 months notice):**
```bash
API_CURRENT_VERSION=v1
API_DEPRECATED_VERSIONS=v1
API_SUNSET_DATE=2027-06-01T00:00:00Z
API_MIGRATION_URL=https://docs.example.com/api/v2-migration
# v1 returns Deprecation + Sunset headers but still works
```

**Phase 3 — Enforce sunset (after sunset date):**
```bash
API_CURRENT_VERSION=v1
API_DEPRECATED_VERSIONS=v1
API_SUNSET_DATE=2027-06-01T00:00:00Z
API_SUNSET_ENFORCE=true
API_MIGRATION_URL=https://docs.example.com/api/v2-migration
# v1 returns 410 Gone for all requests
```

## Usage

### Checking API Version in Handlers

```go
import "internal/http/middleware"

func (h *Handler) GetUser(c echo.Context) error {
    // Get API version from context
    version := middleware.GetAPIVersion(c)
    
    // Version-specific logic
    if version == "v2" {
        // Return v2 response format
        return h.getUserV2(c)
    }
    
    // Default v1 response
    return h.getUserV1(c)
}
```

### Response Envelope

All responses automatically include `api_version` in the meta object:

```json
{
  "data": { "id": "123", "name": "John" },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-05-19T10:00:00Z",
    "api_version": "v1"
  }
}
```

### Deprecation Headers

When v1 is deprecated, all v1 responses include:

```
HTTP/1.1 200 OK
X-API-Version: v1
Deprecation: @1735689600
Sunset: Thu, 31 Dec 2026 23:59:59 GMT
Link: </api/v2-migration>; rel="deprecation"
```

### Sunset Response (410 Gone)

After the sunset date, with enforcement enabled:

```
HTTP/1.1 410 Gone
X-API-Version: v1
Content-Type: application/json

{
  "error": {
    "code": "API_SUNSET",
    "message": "This API version (v1) has been retired.",
    "details": "Sunset date: 2026-12-31. Please migrate to the current API version. See: https://docs.example.com/api/v2-migration"
  },
  "meta": {
    "api_version": "v1",
    "request_id": "req_xyz",
    "timestamp": "2027-01-15T10:00:00Z"
  }
}
```

## Adding a v2 Endpoint

When you're ready to add v2 endpoints:

```go
// In server.go RegisterRoutes():

v2 := s.echo.Group("/api/v2")
v2.Use(middleware.APIVersion(middleware.APIVersionConfig{
    Version:             "v2",
    EnableVersionHeader: cfg.Versioning.EnableVersionHeader,
}))

// v2 routes — same middleware pattern as v1
usersV2 := v2.Group("/users")
usersV2.Use(middleware.JWT(middleware.JWTConfig{
    Secret:     cfg.JWT.Secret,
    ContextKey: "user",
}))
usersV2.Use(middleware.RequirePermission(enforcer, "users", "view"))
usersV2.GET("", userHandler.ListUsersV2)
usersV2.GET("/:id", userHandler.GetUserV2)
```

## Testing

### Unit Tests

```bash
go test -v ./internal/http/middleware/... -run TestAPIVersion
go test -v ./internal/http/middleware/... -run TestDeprecationHeaders
go test -v ./internal/http/middleware/... -run TestSunsetEnforcement
```

### Integration Tests

```bash
go test -v -tags=integration ./tests/integration/... -run TestAPIVersioning -timeout 5m
```

### Manual Testing

```bash
# Start the server
make serve

# Test version header
curl -i http://localhost:8080/api/v1/auth/login
# Should see: X-API-Version: v1

# Test deprecation headers (when configured)
curl -i http://localhost:8080/api/v1/users
# Should see: Deprecation, Sunset, Link headers

# Test sunset enforcement (when configured and date has passed)
curl -i http://localhost:8080/api/v1/users
# Should see: 410 Gone
```