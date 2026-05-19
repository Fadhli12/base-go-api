# Feature Specification: API Versioning

**Feature Branch**: `024-api-versioning`
**Created**: 2026-05-19
**Status**: Draft
**Input**: "With 17+ features and growing, breaking changes are inevitable. Add URL-based API versioning with RFC 8594 deprecation headers to provide a clean migration path when v2 is introduced."

## User Scenarios & Testing

### User Story 1 - API Consumer Receives Deprecation Notice (Priority: P1)

As an API consumer, when I make a request to a deprecated v1 endpoint, I receive standard deprecation headers (`Deprecation`, `Sunset`, `Link`) so my tooling can alert me to migrate before the API is retired.

**Why this priority**: Without deprecation headers, consumers have no automated way to detect API retirement timelines. This is the foundation — all other features depend on versioning infrastructure existing first.

**Independent Test**: Can be fully tested by making a request to any v1 endpoint and verifying the response contains the correct deprecation headers based on configuration. Delivers immediate value: consumers get automated migration signals.

**Acceptance Scenarios**:

1. **Given** a v1 API is configured as deprecated, **When** a consumer makes a GET request to `/api/v1/users`, **Then** the response includes `Deprecation: @<timestamp>`, `Sunset: <HTTP-date>`, and `Link: <migration-url>; rel="deprecation"` headers
2. **Given** a v1 API is not configured as deprecated, **When** a consumer makes a request to `/api/v1/users`, **Then** the response does NOT include `Deprecation` or `Sunset` headers
3. **Given** a v1 API with deprecation configured, **When** a consumer makes a request, **Then** the `Link` header points to the successor version documentation URL
4. **Given** a v1 API with no sunset date configured, **When** a consumer makes a request, **Then** only the `Deprecation` header is present (no `Sunset` header)

---

### User Story 2 - API Consumer Gets 410 Gone After Sunset (Priority: P2)

As an API consumer, after the v1 API sunset date has passed, all requests to v1 endpoints return 410 Gone with a migration guide link, so I know the API is permanently unavailable and must migrate.

**Why this priority**: Sunset enforcement is critical for operational clarity but depends on the deprecation headers being in place first. Without P1, consumers have no warning period.

**Independent Test**: Can be tested by setting a sunset date in the past and verifying all v1 requests return 410 Gone with a migration guide.

**Acceptance Scenarios**:

1. **Given** a v1 API with a sunset date in the past, **When** a consumer makes a request to `/api/v1/users`, **Then** the response status is 410 Gone with a JSON body containing `error.code` = "API_SUNSET" and a `migration_guide` URL
2. **Given** a v1 API with a sunset date in the future, **When** a consumer makes a request, **Then** the request is processed normally with deprecation headers (not 410)
3. **Given** sunset enforcement is disabled via configuration, **When** a consumer makes a request to a past-sunset API, **Then** the request is processed normally (deprecation headers still present)

---

### User Story 3 - API Platform Engineer Creates v2 Route Group (Priority: P3)

As a platform engineer, when I need to introduce breaking changes, I can create a new `/api/v2` route group with its own middleware stack and handlers while keeping v1 operational, so consumers can migrate at their own pace.

**Why this priority**: The v2 route group creation is the infrastructure that enables smooth version transitions. It's important but only needed when a v2 is actually planned — the versioning middleware and deprecation headers (P1-P2) provide value immediately for existing v1.

**Independent Test**: Can be tested by registering a test route under `/api/v2` and verifying it responds independently of v1 routes with correct version context.

**Acceptance Scenarios**:

1. **Given** a v2 route group is created, **When** a consumer makes a request to `/api/v2/healthz`, **Then** the response includes `X-API-Version: v2` header
2. **Given** both v1 and v2 route groups exist, **When** a consumer makes a request to `/api/v1/users` and `/api/v2/users`, **Then** both respond correctly with their respective version headers
3. **Given** a v2 route group with its own middleware, **When** a consumer makes a request to v2, **Then** the v2-specific middleware (e.g., v2-specific rate limits) applies correctly

---

### User Story 4 - API Consumer Sees Version in Response Metadata (Priority: P4)

As an API consumer, every response includes the API version in the metadata envelope, so I can programmatically verify which version I'm communicating with without inspecting the URL or headers.

**Why this priority**: Response metadata version is a convenience feature that supplements the header-based versioning. It's useful but not a hard dependency for other stories.

**Independent Test**: Can be tested by making a request to any v1 endpoint and checking the `meta.api_version` field in the response body.

**Acceptance Scenarios**:

1. **Given** a request to `/api/v1/users`, **When** the response is received, **Then** the response body contains `"meta": {"api_version": "v1", ...}`
2. **Given** a request to a v2 endpoint (when v2 exists), **When** the response is received, **Then** the response body contains `"meta": {"api_version": "v2", ...}`

---

### Edge Cases

- What happens when a request hits a URL that doesn't match any version prefix (e.g., `/api/v3/` or `/api/users`)? → Returns 404 (Echo default behavior, no versioning middleware runs)
- What happens if deprecation headers are configured but the version is not deprecated? → No deprecation headers are added
- What happens if sunset date is configured as empty string or zero value? → Sunset enforcement is skipped, only deprecation header is added
- What happens when sunset enforcement is enabled and the sunset date is exactly now (same second)? → 410 Gone is returned (sunset date is inclusive)
- What happens if `API_CURRENT_VERSION` is set to a version that doesn't have a route group? → Middleware sets version context but routes return 404 (no crash)
- What happens to health check endpoints (`/healthz`, `/readyz`)? → No version headers added (they exist outside `/api/v1`)

## Requirements

### Functional Requirements

- **FR-001**: System MUST add RFC 8594-compliant `Deprecation` header to responses from deprecated API versions, containing a Unix timestamp indicating when the version was deprecated
- **FR-002**: System MUST add RFC 8594-compliant `Sunset` header to responses when a sunset date is configured, containing an HTTP-date timestamp indicating when the API version will become unresponsive
- **FR-003**: System MUST add a `Link` header with `rel="deprecation"` pointing to migration documentation when a version is deprecated
- **FR-004**: System MUST add an `X-API-Version` response header indicating the current API version (e.g., `v1`, `v2`) on all responses under `/api/{version}/`
- **FR-005**: System MUST return 410 Gone with a descriptive JSON error body when a request is made to an API version past its sunset date, if sunset enforcement is enabled
- **FR-006**: System MUST set `api_version` in the Echo context so downstream handlers and middleware can access the current version
- **FR-007**: System MUST include `api_version` in the response `Meta` envelope for all JSON responses under versioned routes
- **FR-008**: System MUST provide a `VersioningConfig` struct configurable via environment variables with sensible defaults
- **FR-009**: System MUST NOT break any existing `/api/v1` routes — all v1 routes continue to function identically when no deprecation is configured
- **FR-010**: System MUST NOT require a database migration — this is purely middleware, config, and routing infrastructure
- **FR-011**: System MUST allow sunset enforcement to be disabled via configuration (`API_SUNSET_ENFORCE=false`)
- **FR-012**: System MUST support multiple concurrent API versions (v1 and v2 can coexist)
- **FR-013**: System MUST apply version middleware at the route group level, not per individual route

### Key Entities

- **APIVersion**: Represents a version of the API with deprecation and sunset metadata. Not a database entity — purely configuration. Key attributes: version identifier (string), deprecation date (optional), sunset date (optional), migration URL (optional), whether it's the current version (bool).

## Success Criteria

### Measurable Outcomes

- **SC-001**: When deprecation is configured, every response from the deprecated version includes all three RFC 8594 headers (`Deprecation`, `Sunset`, `Link`) within 1ms of additional latency
- **SC-002**: After sunset date, all v1 endpoints return HTTP 410 Gone within 1 response cycle, with a JSON body containing a migration guide URL
- **SC-003**: Existing v1 API consumers experience zero breaking changes — all existing endpoints, request/response shapes, and middleware behavior remain identical when deprecation is not configured
- **SC-004**: A platform engineer can create a new `/api/v2` route group by adding a single `v2 := s.echo.Group("/api/v2")` call and reusing existing handlers
- **SC-005**: All configuration is driven by environment variables with sensible defaults, requiring zero code changes to enable/disable deprecation headers

## Clarifications

### CL-001: URL Path Determines Version Exclusively

**Decision**: URL path takes precedence. Request headers like `X-API-Version` are ignored — the version is determined solely by the URL path (`/api/v1/` → v1, `/api/v2/` → v2). The response `X-API-Version` header always reflects the URL-determined version.

**Rationale**: Aligns with the "URL versioning only" assumption. A request `X-API-Version` header conflicting with the URL path would create ambiguity. Consumers should rely on the URL path, not request headers, to select the API version.

### CL-002: Versioning Headers Added to CORS Expose-Headers

**Decision**: Add `X-API-Version`, `Deprecation`, `Sunset`, and `Link` to the CORS `Access-Control-Expose-Headers` allowlist so that browser-based consumers can programmatically read these headers from cross-origin responses.

**Rationale**: Without `Access-Control-Expose-Headers`, browsers hide custom headers from `fetch()`/`XMLHttpRequest` in cross-origin scenarios. RFC 8594 deprecation headers are only useful if consumers can read them — making them invisible to browser JS defeats their purpose.

## Assumptions

- URL-based versioning is the sole versioning strategy; header-based version negotiation (e.g., `Accept: application/vnd.api+json;version=2`) is out of scope for this feature
- The URL path exclusively determines the API version — request `X-API-Version` headers are ignored (see CL-001)
- Versioning response headers (`X-API-Version`, `Deprecation`, `Sunset`, `Link`) are added to CORS `Access-Control-Expose-Headers` so browser JS can read them (see CL-002)
- Health check endpoints (`/healthz`, `/readyz`) exist outside any version group and will NOT receive version headers
- Swagger documentation per version is a future enhancement — the current feature only prepares the routing infrastructure for it
- v2 route group creation is demonstrated but left empty (no v2 handlers) — actual v2 endpoints will be added when breaking changes are needed
- The `v1` group remains the default and fully functional even when deprecation headers are added
- Sunset enforcement returning 410 Gone happens at middleware level before any handler processes the request
- The `Meta.ApiVersion` field in response envelopes defaults to `"v1"` for all current routes if no version context is available
- Version lifecycle (deprecation date, sunset date) is configuration-driven, not stored in a database
- This feature does not implement v2-specific handlers or request/response mapping — that is a future feature