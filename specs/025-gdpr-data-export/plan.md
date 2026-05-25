# Implementation Plan: GDPR Data Export (Right of Portability)

**Branch**: `025-gdpr-data-export` | **Date**: 2026-05-25 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/025-gdpr-data-export/spec.md`

## Summary

GDPR Article 20 Right of Portability — user-facing self-service data export. Authenticated users request a full export of their personal data, check status, and download the result. **Extends the existing Data Portability system (feature 020)** rather than building a parallel implementation. Creates a `GDPRDataExportService` that wraps `ExportService` with user-scoping, GDPR-specific structured JSON encoder, 7-day TTL, 100MB limit, and one-active-per-user constraint. Admin endpoints for listing and cleanup only (no user data download per GDPR privacy).

## Technical Context

**Language/Version**: Go 1.22+
**Primary Dependencies**: Echo v4, GORM, Casbin, Redis, golang-migrate
**Storage**: PostgreSQL (existing), Redis (existing), Storage driver (local/S3/MinIO - existing)
**Testing**: testify + testcontainers-go (integration), golangci-lint
**Target Platform**: Linux server (Docker)
**Project Type**: REST API web service
**Performance Goals**: Export completion <5min for 10K records, 100MB max per export
**Constraints**: Extend existing systems (no parallel implementations), handler-level RBAC only, GDPR privacy (admin no-download)
**Scale/Scope**: 5 new endpoints + 1 cancel endpoint, 1 migration, 1 partial unique index

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Production-Ready | ✅ Pass | Edge cases covered, structured logging, graceful shutdown ordering updated |
| II. RBAC Not Hardcoded | ✅ Pass | `data_export:request`, `data_export:download`, `data_export:manage` in permissions.yaml |
| III. Soft Deletes | ✅ Pass | ExportJob uses `deleted_at`; reaper soft-deletes expired records |
| IV. Stateless JWT | ✅ Pass | No changes to auth system |
| V. PostgreSQL + Migrations | ✅ Pass | Migration 000031 with partial unique index |
| VI. Permission Consistency | ✅ Pass | No permission cache changes needed; existing pub/sub handles it |
| VII. Audit Logging | ✅ Pass | All GDPR export operations audit-logged |
| VIII. Org-Scoped Multi-Tenancy | ✅ Pass | Exports include org-scoped data; org_id propagated through EventBus |
| IX. Event-Driven Architecture | ✅ Pass | `data_export.requested/completed/failed/cancelled` events via EventBus |
| X. Background Job Processing | ✅ Pass | Extends existing ExportWorker; adds stuck job recovery |

**No violations. No waivers needed.**

## Project Structure

### Documentation (this feature)

```text
specs/025-gdpr-data-export/
├── spec.md              # Feature specification (COMPLETE)
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── api-v1.md        # API endpoint contracts
└── tasks.md             # Phase 2 output (separate command)
```

### Source Code (new files)

```text
internal/
├── domain/
│   └── data_export_request.go       # GDPR export DTOs + event constants
├── repository/
│   └── data_export_request.go       # GDPR-specific repo methods (extending ExportJob repo)
├── service/
│   ├── gdpr_data_export.go          # GDPRDataExportService (wraps ExportService)
│   └── format_gdpr_json.go         # GDPRJSONEncoder (structured JSON format)
├── http/
│   ├── handler/
│   │   └── gdpr_data_export.go      # GDPR handler (5 endpoints)
│   ├── middleware/
│   │   └── (no new middleware — uses existing RequirePermission)
│   └── request/
│       └── gdpr_data_export.go      # Request DTOs
├── config/
│   └── gdpr_data_export.go          # GDPRDataExportConfig

migrations/
├── 000031_gdpr_data_export.up.sql  # Partial unique index + processing_started_at
└── 000031_gdpr_data_export.down.sql

cmd/api/main.go                      # Wiring (GDPR service, handler, routes)
internal/http/server.go               # Route registration

tests/
├── unit/
│   └── gdpr_data_export_service_test.go  # Unit tests
└── integration/
    └── gdpr_data_export_handler_test.go  # Integration tests
```

**Structure Decision**: Follows existing project convention exactly. No new top-level directories. GDPR files are clearly namespaced with `gdpr_data_export` prefix.

## Complexity Tracking

> No constitution violations requiring justification.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| (none) | — | — |

## Phase 0: Research

### Research Tasks

| # | Task | Decision | Rationale |
|---|------|----------|-----------|
| R1 | Export format: NDJSON vs structured JSON | **GDPRJSONEncoder** (new format) | Spec requires `{entityType: [records]}`. Existing NDJSON encoder serves data portability import roundtrip. Two formats coexist independently. |
| R2 | Status lifecycle: pending vs queued | **Reuse existing constants** | `ExportQueued/ExportProcessing/ExportCompleted/ExportFailed` from `data_portability.go`. Add `ExportCancelled`. No new status values. |
| R3 | Entity: new table vs extend ExportJob | **Extend ExportJob** | 80% of fields overlap. Add `processing_started_at` column (migration 000031). Partial unique index for one-active-per-user. No new table. |
| R4 | Service: new vs extend | **New GDPRDataExportService** wrapping ExportService** | GDPR service adds user-scoping, 7-day TTL, 100MB limit, and cancel logic. Wraps existing ExportService — does NOT duplicate it. |
| R5 | Permission enforcement: service vs handler | **Handler-level only** | Per project convention (AGENTS.md: "services do NOT call enforcer.Enforce()"). RequirePermission middleware + handler-level scope checks. |
| R6 | Repository: new vs extend | **Add methods to existing ExportJob repo** | `FindByCreatedBy`, `HasActiveExport`, `CountByCreatedBy` — 3 new methods on existing repo. No new repository file. |
| R7 | Stuck export recovery | **Add `processing_started_at` + reaper** | Matches webhook pattern exactly. Worker sets timestamp on claim; reaper resets stuck jobs (>5min) to `queued`. |
| R8 | 100MB size limit | **LimitWriter wrapper** | Wrap `io.Writer` with byte counter. On overflow, mark export as `failed` with descriptive error. |
| R9 | Admin download restriction | **Handler-level scope check** | `created_by != requesting_user_id` → 404 for download endpoint. Admin list/cleanup allowed; download forbidden. |
| R10 | EventBus events | **Separate GDPR event types** | `data_export.requested/completed/failed/cancelled` (not reusing `export.*`). Semantically different: user-initiated vs system-initiated. |

## Phase 1: Design & Contracts

### Data Model

See `data-model.md` for full entity diagram.

**Key design: Extends existing `export_jobs` table, NOT a new table.**

```
export_jobs (EXTENDING)
├── id (UUID, PK) — existing
├── status (TEXT) — existing: queued/processing/completed/failed + cancelled
├── entity_types (TEXT[]) — existing
├── format (TEXT) — existing: "json" or "gdpr_json"
├── file_path (TEXT) — existing
├── file_expires_at (TIMESTAMPTZ) — existing, now set to created_at + 7d for GDPR
├── record_count (INT) — existing
├── error_message (TEXT) — existing
├── hmac_signature (TEXT) — existing
├── sync (BOOLEAN) — existing
├── created_by (UUID) — existing, FK to users
├── org_id (UUID, nullable) — existing, FK to organizations
├── processing_started_at (TIMESTAMPTZ) — NEW (for stuck recovery)
├── created_at (TIMESTAMPTZ) — existing
├── updated_at (TIMESTAMPTZ) — existing
├── deleted_at (TIMESTAMPTZ) — existing (soft delete)
└── [PARTIAL UNIQUE INDEX: (created_by) WHERE status IN ('queued', 'processing')]
```

**Status Lifecycle:**
```
queued ──→ processing ──→ completed (with file_path, file_expires_at, record_count)
  │            │                │
  │            │                └──→ downloadable for 7 days
  │            │
  │            └──→ failed (with error_message)
  │
  └──→ cancelled (user cancellation)
```

### API Contracts

See `contracts/api-v1.md` for full endpoint specifications.

**User-self-service endpoints (authenticated, ownership-enforced):**

| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| POST | `/api/v1/me/data-export` | `data_export:request` | Request data export |
| GET | `/api/v1/me/data-export` | `data_export:request` | List own exports |
| GET | `/api/v1/me/data-export/:id` | `data_export:download` | Get export status |
| GET | `/api/v1/me/data-export/:id/download` | `data_export:download` | Download export file |
| DELETE | `/api/v1/me/data-export/:id` | `data_export:request` | Cancel own export |

**Admin endpoints (authenticated, manage permission):**

| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| GET | `/api/v1/data-export/admin/requests` | `data_export:manage` | List all export requests |
| POST | `/api/v1/data-export/admin/cleanup` | `data_export:manage` | Trigger expired export cleanup |

**Key contract details:**
- POST request returns `202 Accepted` (async processing via job queue)
- GET download returns `409 Conflict` if status is not `completed`
- GET download returns `410 Gone` if `file_expires_at` has passed
- GET download enforces `created_by == requesting_user_id` (404 for other users' exports)
- DELETE only works on `queued` or `processing` status (409 on terminal states)

### Configuration

```go
type GDPRDataExportConfig struct {
    FileTTL           time.Duration `mapstructure:"file_ttl"`            // default: 7*24h
    MaxFileSize        int64         `mapstructure:"max_file_size"`       // default: 104857600 (100MB)
    StuckTimeout      time.Duration `mapstructure:"stuck_timeout"`      // default: 5min
    ReaperInterval    time.Duration `mapstructure:"reaper_interval"`     // default: 60s
    RetentionDays     int          `mapstructure:"retention_days"`      // default: 90
    DefaultPageSize   int          `mapstructure:"default_page_size"`   // default: 20
    MaxPageSize       int          `mapstructure:"max_page_size"`       // default: 100
}
```

**Environment variables:**
| Variable | Default | Description |
|----------|---------|-------------|
| `GDPR_DATA_EXPORT_FILE_TTL` | 168h (7 days) | Download link TTL |
| `GDPR_DATA_EXPORT_MAX_FILE_SIZE` | 104857600 | Max export size in bytes (100MB) |
| `GDPR_DATA_EXPORT_STUCK_TIMEOUT` | 5m | Time before stuck export is reset |
| `GDPR_DATA_EXPORT_REAPER_INTERVAL` | 60s | Interval for expired export cleanup |
| `GDPR_DATA_EXPORT_RETENTION_DAYS` | 90 | Days to retain export records |
| `GDPR_DATA_EXPORT_DEFAULT_PAGE_SIZE` | 20 | Default pagination page size |
| `GDPR_DATA_EXPORT_MAX_PAGE_SIZE` | 100 | Maximum pagination page size |

### Startup Wiring (cmd/api/main.go)

```go
// GDPR Data Export
gdprExportRepo := repository.NewGDPRDataExportRepository(db) // extends ExportJobRepository
gdprExportService := service.NewGDPRDataExportService(
    exportService,     // wraps existing ExportService
    gdprExportRepo,    // user-scoped queries
    cacheDriver,       // for size limit caching
    auditService,      // audit logging (NO enforcer)
    slog.Default(),
    cfg.GDPRDataExport,
)
gdprExportHandler := handler.NewGDPRDataExportHandler(gdprExportService, auditService, enforcer)
gdprExportHandler.RegisterRoutes(v1, jwtSecret)
gdprExportService.StartReaper(ctx)  // stuck export recovery + expired export cleanup
server.SetGDPRDataExportService(gdprExportService)

// EventBus subscription
gdprExportService.SetEventBus(eventBus)

// Graceful shutdown (add before enforcer):
// server → eventBus → activityReaper → analyticsReaper → idempotencyService → gdprExportService → workers → enforcer → db → redis
```

### Permission Seeds (cmd/api/main.go)

```go
// GDPR Data Export permissions
{Resource: "data_export", Action: "request", Description: "Request own data export"},
{Resource: "data_export", Action: "download", Description: "Download own data export"},
{Resource: "data_export", Action: "manage", Description: "Manage all data exports (admin)"},
```

### GDPRJSONEncoder Format

```json
{
  "export_metadata": {
    "user_id": "uuid",
    "created_at": "2026-05-25T10:00:00Z",
    "format_version": "1.0"
  },
  "users": [...],
  "invoices": [...],
  "comments": [...],
  "media": [...],
  "activities": [...],
  "notifications": [...],
  "settings": {...},
  "tags": [...]
}
```

Each entity array contains only non-deleted records owned by the requesting user. The `export_metadata` block provides context for verification.

### EventBus Events (internal/domain/data_export_request.go)

```go
const (
    EventDataExportRequested  = "data_export.requested"
    EventDataExportCompleted  = "data_export.completed"
    EventDataExportFailed     = "data_export.failed"
    EventDataExportCancelled  = "data_export.cancelled"
)

type DataExportEvent struct {
    Type      string
    ExportID   uuid.UUID
    UserID     uuid.UUID
    OrgID      *uuid.UUID
    EntityTypes []string
    Timestamp  time.Time
}

func (e *DataExportEvent) ToWebhookEvent() domain.WebhookEvent { ... }
```

### Stuck Export Recovery Pattern (matches webhook pattern)

```go
// In GDPRDataExportService.StartReaper():
// Every cfg.StuckTimeout:
//   1. Find exports WHERE status = 'processing' AND processing_started_at < now - stuckTimeout
//   2. Reset status to 'queued', increment attempt_count
//   3. Log warning with export ID and stuck duration

// Every cfg.ReaperInterval:
//   1. Find exports WHERE file_expires_at < now AND deleted_at IS NULL
//   2. Delete physical files from storage
//   3. Soft-delete export records (set deleted_at)
```

## Implementation Phases

### Phase 1: Domain, Config, Migration, Permissions

**Files:**
- `internal/domain/data_export_request.go` — DTOs, response types, event constants, status constants
- `internal/config/gdpr_data_export.go` — Config struct with env var defaults
- `migrations/000031_gdpr_data_export.up.sql` — Add `processing_started_at` column + partial unique index
- `migrations/000031_gdpr_data_export.down.sql` — Drop index and column
- `cmd/api/main.go` — Permission seeds + config wiring

**Commit:** `feat(025): add GDPR data export domain, config, migration, permissions (Phase 1)`

### Phase 2: Repository + Service Layer

**Files:**
- `internal/repository/data_export_request.go` — `GDPRDataExportRepository` interface with `FindByCreatedBy`, `HasActiveExport`, `CountByCreatedBy`, `FindStuckProcessing`, `FindExpiredExports` (extends ExportJob repository)
- `internal/service/gdpr_data_export.go` — `GDPRDataExportService`: RequestExport, GetExport, ListExports, DownloadExport, CancelExport, ListAllExports (admin), TriggerCleanup (admin), StartReaper, SetEventBus, SubscribeToEventBus
- `internal/service/format_gdpr_json.go` — `GDPRJSONEncoder` producing structured `{entityType: [records]}` format

**Commit:** `feat(025): add GDPR data export repository, service, and JSON encoder (Phase 2)`

### Phase 3: Handler, Request DTOs, Route Registration

**Files:**
- `internal/http/handler/gdpr_data_export.go` — `GDPRDataExportHandler` with 7 endpoints, handler-level permission + ownership enforcement
- `internal/http/request/gdpr_data_export.go` — Request DTOs with validation
- `internal/http/server.go` — Route registration for `/me/data-export` and `/data-export/admin`

**Commit:** `feat(025): add GDPR handler, request DTOs, and route registration (Phase 3)`

### Phase 4: Startup Wiring + Integration

**Files:**
- `cmd/api/main.go` — Wire GDPR service, handler, reaper, EventBus subscription, graceful shutdown order
- `internal/http/server.go` — SetGDPRDataExportService, route groups

**Commit:** `feat(025): add startup wiring, EventBus subscription, and graceful shutdown (Phase 4)`

### Phase 5: Tests + Docs Update

**Files:**
- `tests/unit/gdpr_data_export_service_test.go` — Unit tests for service layer
- `tests/integration/gdpr_data_export_handler_test.go` — Integration tests for all 7 endpoints
- `docs/FEATURE_STATUS.md` — Update GDPR Data Export status to ✅ FULLY IMPLEMENTED
- `AGENTS.md` — Add WHERE TO LOOK and CODE MAP entries

**Commit:** `feat(025): add unit tests, integration tests, and documentation (Phase 5)`