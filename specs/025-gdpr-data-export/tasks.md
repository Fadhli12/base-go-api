# Tasks: GDPR Data Export (Right of Portability)

**Input**: Design documents from `/specs/025-gdpr-data-export/`
**Prerequisites**: plan.md (required), spec.md (required for user stories)

**Tests**: Included per constitution requirement (minimum 80% coverage on business logic).

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3, US4, US5)
- Include exact file paths in descriptions

## Path Conventions

- Go API project: `cmd/api/`, `internal/`, `migrations/`, `tests/`
- Domain entities: `internal/domain/`
- Repositories: `internal/repository/`
- Services: `internal/service/`
- Handlers: `internal/http/handler/`
- Request DTOs: `internal/http/request/`
- Config: `internal/config/`
- Migrations: `migrations/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Domain types, configuration, database migration, and permission seeds — the foundation all user stories depend on.

- [ ] T001 Create domain DTOs and event constants in `internal/domain/data_export_request.go` — DataExportRequestResponse, DataExportListResponse, DataExportEvent struct, status constants (ExportCancelled), EventBus event types (data_export.requested/completed/failed/cancelled), ToWebhookEvent() method
- [ ] T002 [P] Create GDPR data export config struct in `internal/config/gdpr_data_export.go` — GDPRDataExportConfig with env var defaults (FileTTL=7d, MaxFileSize=100MB, StuckTimeout=5m, ReaperInterval=60s, RetentionDays=90, DefaultPageSize=20, MaxPageSize=100), Viper binding, and LoadGDPRDataExportConfig() function
- [ ] T003 [P] Create migration UP file `migrations/000031_gdpr_data_export.up.sql` — Add `processing_started_at TIMESTAMPTZ` column to export_jobs table; Create partial unique index `idx_export_jobs_one_active_per_user` on `(created_by) WHERE status IN ('queued', 'processing')`; Add `cancelled` to status check constraint or handle in application logic
- [ ] T004 [P] Create migration DOWN file `migrations/000031_gdpr_data_export.down.sql` — Drop partial unique index `idx_export_jobs_one_active_per_user`; Drop `processing_started_at` column from export_jobs
- [ ] T005 Add GDPR data export permission seeds in `cmd/api/main.go` — Add 3 permissions to seed data: `data_export:request` (request own data export), `data_export:download` (download own data export), `data_export:manage` (manage all data exports - admin); Add `cfg.GDPRDataExport` config loading
- [ ] T006 Add GDPR data export config to main config struct in `internal/config/config.go` — Add `GDPRDataExport GDPRDataExportConfig` field to Config struct; ensure Viper defaults are registered

**Checkpoint**: Foundation types, migration, and permissions ready. User story implementation can begin after this phase.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Repository and service layer — core business logic that ALL user stories depend on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T007 Create GDPR data export repository in `internal/repository/data_export_request.go` — GDPRDataExportRepository interface with methods: FindByCreatedBy(ctx, userID, page, pageSize) ([]ExportJob, int64, error), HasActiveExport(ctx, userID) (bool, error), CountByCreatedBy(ctx, userID) (int64, error), FindStuckProcessing(ctx, stuckTimeout time.Duration) ([]ExportJob, error), FindExpiredExports(ctx, before time.Time) ([]ExportJob, error), UpdateStatus(ctx, id uuid.UUID, status string, opts ...StatusUpdateOption) error; GORM implementation gdprDataExportRepository struct; Constructor NewGDPRDataExportRepository(db *gorm.DB)
- [ ] T008 Create GDPRJSONEncoder in `internal/service/format_gdpr_json.go` — GDPRJSONEncoder struct implementing existing FormatEncoder interface (or compatible signature); Encode(w io.Writer, records map[string][]any, metadata ExportMetadata) error method producing structured JSON {"export_metadata": {...}, "users": [...], "invoices": [...], ...}; LimitWriter wrapper that tracks bytes written and returns error on MaxFileSize exceeded; Metadata includes user_id, created_at, format_version "1.0"
- [ ] T009 Create GDPRDataExportService in `internal/service/gdpr_data_export.go` — GDPRDataExportService struct with dependencies (exportService, repo, cache, auditService, logger, config); Constructor NewGDPRDataExportService(...); RequestExport(ctx, userID, orgID) (*ExportJob, error) — checks HasActiveExport (409 if active), creates ExportJob with format="gdpr_json" and file_expires_at=now+7d, publishes data_export.requested event; GetExport(ctx, userID, exportID) (*ExportJob, error) — finds export with ownership check (404 if not owner); ListExports(ctx, userID, page, pageSize) ([]ExportJob, int64, error) — paginated list by created_by; DownloadExport(ctx, userID, exportID) (*os.File, *ExportJob, error) — ownership check, status check (409 if not completed), expiry check (410 if expired), returns file handle; CancelExport(ctx, userID, exportID) (*ExportJob, error) — ownership check, status check (409 if terminal), sets status to cancelled, publishes data_export.cancelled event; ListAllExports(ctx, page, pageSize) ([]ExportJob, int64, error) — admin list all exports; TriggerCleanup(ctx) error — find expired exports, delete files, soft-delete records; StartReaper(ctx context.Context) — goroutine for stuck recovery + expired cleanup; SetEventBus(eventBus) and SubscribeToEventBus(eventBus) — same buffered channel pattern as WebhookService/ActivityService

**Checkpoint**: Repository and service layer ready. User story implementation (handlers + wiring) can now begin.

---

## Phase 3: User Story 1 — Request Data Export (Priority: P1) 🎯 MVP

**Goal**: Authenticated users can request a full export of their personal data via POST /api/v1/me/data-export. Returns 202 Accepted with export ID and status. Enforces one-active-export-per-user constraint.

**Independent Test**: Authenticate as a user, call POST /api/v1/me/data-export, verify 202 response with export ID, status "queued", and that a second request returns 409 Conflict.

### Implementation for User Story 1

- [ ] T010 [US1] Create request DTOs in `internal/http/request/gdpr_data_export.go` — DataExportRequestDTO (empty — no body fields needed, export type is implicit); Validation tags; ListExportsRequestDTO with Page and PageSize fields with defaults and max validation
- [ ] T011 [P] [US1] Create GDPR data export handler with POST endpoint in `internal/http/handler/gdpr_data_export.go` — GDPRDataExportHandler struct with dependencies (service, auditService, enforcer); Constructor NewGDPRDataExportHandler(...); RequestExport(c echo.Context) method — extract user_id from JWT context, call service.RequestExport, return 202 Accepted with DataExportRequestResponse; RegisterRoutes method setting up /me/data-export group with RequirePermission(data_export, request) middleware; Audit log on request
- [ ] T012 [US1] Add route registration for /me/data-export in `internal/http/server.go` — Add gdprDataExportHandler field to Server struct; Add SetGDPRDataExportHandler method; Register POST /api/v1/me/data-export route group with JWT + permission middleware

**Checkpoint**: User Story 1 complete. Users can request data exports. One-active-per-user constraint enforced via partial unique index.

---

## Phase 4: User Story 2 + 3 — Check Status & Download Export (Priority: P1)

**Goal**: Users can check their export status (GET /me/data-export) and download completed exports (GET /me/data-export/:id/download). Download enforces ownership (404 for other users) and expiry (410 Gone).

**Independent Test**: Create an export (US1), then call GET /me/data-export to verify status list, and GET /me/data-export/:id/download to verify 409 (not ready) → after worker processing → 200 with JSON file. Verify other user gets 404 on download.

### Implementation for User Story 2

- [ ] T013 [US2] Add ListExports and GetExport handler methods in `internal/http/handler/gdpr_data_export.go` — ListExports(c echo.Context) — extract user_id, parse pagination, call service.ListExports, return 200 with paginated DataExportListResponse; GetExport(c echo.Context) — extract user_id + exportID from path, call service.GetExport with ownership check, return 200 with DataExportRequestResponse
- [ ] T014 [US2] Add GET routes in `internal/http/server.go` RegisterRoutes — GET /api/v1/me/data-export (list, RequirePermission data_export:request) and GET /api/v1/me/data-export/:id (status, RequirePermission data_export:download)

### Implementation for User Story 3

- [ ] T015 [US3] Add DownloadExport handler method in `internal/http/handler/gdpr_data_export.go` — DownloadExport(c echo.Context) — extract user_id + exportID, call service.DownloadExport with ownership check (404 if not owner), set Content-Disposition header with filename, stream file response; Returns 409 if export not completed, 410 if expired, 404 if not owner's export
- [ ] T016 [US3] Add download route in `internal/http/server.go` RegisterRoutes — GET /api/v1/me/data-export/:id/download (RequirePermission data_export:download); Audit log on download

**Checkpoint**: User Stories 2 and 3 complete. Users can list their exports, check status, and download completed exports. Full P1 triad (request → status → download) is functional.

---

## Phase 5: User Story 4 — Admin Manages All Exports (Priority: P2)

**Goal**: Admins with data_export:manage permission can list all export requests and trigger cleanup of expired exports. Admins CANNOT download user data files (GDPR privacy).

**Independent Test**: Authenticate as admin, call GET /api/v1/data-export/admin/requests — verify paginated list of all exports across all users. Call POST /api/v1/data-export/admin/cleanup — verify 202 Accepted and expired exports are soft-deleted. Verify admin cannot download user data (returns 403/404).

### Implementation for User Story 4

- [ ] T017 [US4] Add ListAllExports and TriggerCleanup handler methods in `internal/http/handler/gdpr_data_export.go` — ListAllExports(c echo.Context) — parse pagination, call service.ListAllExports, return 200 with paginated DataExportListResponse; TriggerCleanup(c echo.Context) — call service.TriggerCleanup, return 202 Accepted; Both endpoints enforce RequirePermission(data_export, manage) via middleware
- [ ] T018 [US4] Add admin routes in `internal/http/server.go` RegisterRoutes — GET /api/v1/data-export/admin/requests (RequirePermission data_export:manage) and POST /api/v1/data-export/admin/cleanup (RequirePermission data_export:manage); Audit log on cleanup trigger

**Checkpoint**: User Story 4 complete. Admin can oversee and clean up all exports. Admin download restriction enforced (no /download route in admin group).

---

## Phase 6: User Story 5 — Cancel Export Request (Priority: P2)

**Goal**: Authenticated users can cancel their own queued or processing exports via DELETE /me/data-export/:id. Frees the one-active-per-user slot for a new request. Publishes data_export.cancelled event.

**Independent Test**: Create an export (US1), then call DELETE /me/data-export/:id — verify 200 with cancelled status. Verify another request can be made immediately. Verify cancel on completed/failed export returns 409 Conflict. Verify cancel on another user's export returns 404.

### Implementation for User Story 5

- [ ] T019 [US5] Add CancelExport handler method in `internal/http/handler/gdpr_data_export.go` — CancelExport(c echo.Context) — extract user_id + exportID, call service.CancelExport with ownership check, return 200 with updated DataExportRequestResponse; Returns 409 if export is in terminal state (completed/failed/cancelled); Returns 404 if export belongs to another user; Publishes data_export.cancelled event via EventBus
- [ ] T020 [US5] Add cancel route in `internal/http/server.go` RegisterRoutes — DELETE /api/v1/me/data-export/:id (RequirePermission data_export:request); Audit log on cancel

**Checkpoint**: User Story 5 complete. Users can cancel pending exports. All 5 user stories are now functional.

---

## Phase 7: Startup Wiring & EventBus Integration

**Purpose**: Wire everything together in main.go — service instantiation, route registration, EventBus subscription, reaper startup, graceful shutdown ordering.

- [ ] T021 Wire GDPR service and handler in `cmd/api/main.go` — Instantiate GDPRDataExportRepository, GDPRDataExportService (with exportService, repo, cacheDriver, auditService, logger, config); Instantiate GDPRDataExportHandler (with service, auditService, enforcer); Call RegisterRoutes on handler; Set GDPRDataExportService on server; Call SetEventBus(eventBus) and SubscribeToEventBus(eventBus)
- [ ] T022 Wire GDPR reaper and graceful shutdown in `cmd/api/main.go` — Start gdprExportService.StartReaper(ctx) in background; Add gdprExportService to graceful shutdown chain: server → eventBus → activityReaper → analyticsReaper → idempotencyService → gdprExportService → workers → enforcer → db → redis; Add gdprExportService.StopReaper() to shutdown sequence
- [ ] T023 Add permission entries to `config/permissions.yaml` — Add 3 GDPR data export permissions: data_export:request, data_export:download, data_export:manage with descriptions

**Checkpoint**: Full feature wired and runnable. Server starts with GDPR endpoints, reaper, and EventBus integration.

---

## Phase 8: Unit Tests

**Purpose**: Unit tests for service layer business logic (80% coverage per constitution).

- [ ] T024 [P] Create unit test file `tests/unit/gdpr_data_export_service_test.go` — Test suite GDPRDataExportServiceTest with mock dependencies; Test RequestExport success (creates job, publishes event); Test RequestExport conflict (active export exists → 409); Test RequestExport unauthenticated (401); Test GetExport success; Test GetExport not found / not owner → 404; Test ListExports pagination; Test DownloadExport success (returns file); Test DownloadExport not completed → 409; Test DownloadExport expired → 410; Test DownloadExport not owner → 404; Test CancelExport queued → success; Test CancelExport processing → success; Test CancelExport completed/failed → 409; Test CancelExport not owner → 404; Test ListAllExports admin pagination; Test TriggerCleanup expired exports; Test StartReaper stuck export recovery; Test EventBus subscription (data_export.requested/completed/failed/cancelled events)
- [ ] T025 [P] Create unit test file `tests/unit/gdpr_data_export_handler_test.go` — Test suite GDPRDataExportHandlerTest; Test POST /me/data-export handler (202, 409, 401); Test GET /me/data-export handler (200, empty list); Test GET /me/data-export/:id handler (200, 404); Test GET /me/data-export/:id/download handler (200, 409, 410, 404); Test DELETE /me/data-export/:id handler (200, 409, 404); Test GET /data-export/admin/requests handler (200, 403); Test POST /data-export/admin/cleanup handler (202, 403); Test admin cannot download user export (404/403)

---

## Phase 9: Integration Tests

**Purpose**: End-to-end integration tests with testcontainers (Postgres + Redis).

- [ ] T026 Create integration test file `tests/integration/gdpr_data_export_handler_test.go` — Test suite using TestSuite pattern; Test full lifecycle: request → status(queued) → worker processing → status(completed) → download; Test one-active-per-user constraint: two simultaneous POSTs → one 202 and one 409; Test download after expiry → 410 Gone; Test cancel queued export → 200 + can re-request; Test cancel completed export → 409; Test admin list all exports; Test admin cleanup expired exports; Test admin cannot download user data; Test permission enforcement (401 unauthenticated, 403 unauthorized); Test EventBus events published (data_export.requested, data_export.completed, data_export.cancelled); Test stuck export recovery (reaper resets processing >5min to queued)

---

## Phase 10: Polish & Cross-Cutting Concerns

**Purpose**: Documentation updates, AGENTS.md updates, and final verification.

- [ ] T027 [P] Update `docs/FEATURE_STATUS.md` — Change GDPR Data Export status from ❌ to ✅ FULLY IMPLEMENTED; Add feature number 025, branches, endpoints summary
- [ ] T028 [P] Update `AGENTS.md` — Add WHERE TO LOOK section for GDPR Data Export (domain, repo, service, handler, config, migration entries); Add CODE MAP section (GDPRDataExportService, GDPRDataExportHandler, GDPRJSONEncoder, GDPRDataExportRepository, etc.)
- [ ] T029 Update `internal/http/server.go` route comments — Add GDPR data export route group comments for API documentation
- [ ] T030 Verify migration runs successfully — Run `make migrate` with new migration 000031; Verify partial unique index creation; Verify rollback with `make migrate-down`
- [ ] T031 Verify build and lint — Run `go build ./...` to confirm no compilation errors; Run `golangci-lint run` to confirm no lint errors; Run unit tests `go test -v -race ./tests/unit/...`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: No dependencies — can start immediately
- **Phase 2 (Foundational)**: Depends on Phase 1 completion — BLOCKS all user stories
- **Phase 3 (US1)**: Depends on Phase 2 — core MVP (request export)
- **Phase 4 (US2+3)**: Depends on Phase 2 — status check + download (completes P1 triad)
- **Phase 5 (US4)**: Depends on Phase 2 — admin management
- **Phase 6 (US5)**: Depends on Phase 2 — cancel export
- **Phase 7 (Wiring)**: Depends on Phases 3-6 — integrates all handlers into main.go
- **Phase 8 (Unit Tests)**: Depends on Phase 2 — tests service layer
- **Phase 9 (Integration Tests)**: Depends on Phase 7 — needs full wiring
- **Phase 10 (Polish)**: Depends on Phase 9 — final verification

### User Story Dependencies

- **US1 (P1)**: Can start after Phase 2 — no dependencies on other stories
- **US2 (P1)**: Can start after Phase 2 — needs service layer only (no US1 dependency)
- **US3 (P1)**: Can start after Phase 2 — needs DownloadExport service method
- **US4 (P2)**: Can start after Phase 2 — needs admin service methods
- **US5 (P2)**: Can start after Phase 2 — needs CancelExport service method

### Within Each User Story

- Handler depends on service method being complete
- Route registration depends on handler being complete
- Service depends on repository methods being complete

### Parallel Opportunities

- T002, T003, T004 can all run in parallel (different files, no dependencies)
- T010, T011 can run in parallel (request DTOs and handler skeleton)
- T013, T015 can run in parallel (different handler methods)
- T017, T019 can run in parallel (admin vs cancel, different logic paths)
- T024, T025 can run in parallel (different test files)
- T027, T028 can run in parallel (different doc files)

---

## Parallel Example: Phase 1 (Setup)

```bash
# Launch all setup tasks together (different files):
Task: "Create domain DTOs and event constants in internal/domain/data_export_request.go"
Task: "Create GDPR config struct in internal/config/gdpr_data_export.go"
Task: "Create migration UP in migrations/000031_gdpr_data_export.up.sql"
Task: "Create migration DOWN in migrations/000031_gdpr_data_export.down.sql"
```

## Parallel Example: Phase 2 (Foundational)

```bash
# Repository and encoder can start in parallel with service skeleton:
Task: "Create GDPR data export repository in internal/repository/data_export_request.go"
Task: "Create GDPRJSONEncoder in internal/service/format_gdpr_json.go"
# Then: Service (T009) depends on both being complete
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (domain, config, migration, permissions)
2. Complete Phase 2: Foundational (repository, service, encoder)
3. Complete Phase 3: User Story 1 (request export endpoint)
4. **STOP and VALIDATE**: Test POST /me/data-export independently (202 on success, 409 on conflict, 401 unauthenticated)
5. Wire in main.go if not already done

### Incremental Delivery

1. Complete Setup + Foundational → Foundation ready
2. Add User Story 1 → Test request export → Deploy/Demo (MVP!)
3. Add User Stories 2+3 → Test status + download → Deploy/Demo (P1 complete!)
4. Add User Story 4 → Test admin endpoints → Deploy/Demo
5. Add User Story 5 → Test cancel flow → Deploy/Demo (all stories complete!)
6. Add Tests + Polish → Final validation → Merge to master

### Parallel Team Strategy

With multiple developers:

1. Team completes Setup + Foundational together
2. Once Foundational is done:
   - Developer A: User Story 1 (request export)
   - Developer B: User Story 2+3 (status + download)
   - Developer C: Unit tests (can start in parallel with wiring)
3. After P1 complete:
   - Developer A: User Story 4 (admin)
   - Developer B: User Story 5 (cancel)
   - Developer C: Integration tests
4. Final: Startup wiring → Integration tests → Polish → Merge

---

## Summary

| Phase | Tasks | Story | Description |
|-------|-------|-------|-------------|
| 1 (Setup) | T001-T006 | — | Domain, config, migration, permissions |
| 2 (Foundational) | T007-T009 | — | Repository, service, encoder |
| 3 (US1) | T010-T012 | US1 | Request data export (MVP) |
| 4 (US2+3) | T013-T016 | US2,US3 | Status check + download |
| 5 (US4) | T017-T018 | US4 | Admin management |
| 6 (US5) | T019-T020 | US5 | Cancel export |
| 7 (Wiring) | T021-T023 | — | Startup wiring, EventBus, shutdown |
| 8 (Unit Tests) | T024-T025 | — | Service + handler unit tests |
| 9 (Integration) | T026 | — | End-to-end integration tests |
| 10 (Polish) | T027-T031 | — | Docs, migration verify, build/lint |

**Total tasks**: 31
**US1 tasks**: 3 | **US2 tasks**: 2 | **US3 tasks**: 2 | **US4 tasks**: 2 | **US5 tasks**: 2
**Parallel opportunities**: 8 tasks marked [P]
**MVP scope**: Phases 1-3 (T001-T012) = User Story 1 only
**P1 complete scope**: Phases 1-4 (T001-T016) = US1+US2+US3

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story is independently completable and testable
- Migration 000031 extends existing export_jobs table (no new table)
- GDPRDataExportService wraps existing ExportService (no parallel implementation)
- Permission checks at handler level only — service does NOT hold enforcer
- Admin download restriction enforced at handler level (no admin /download route)
- Stuck export recovery mirrors webhook pattern (processing_started_at + reaper)
- GDPRJSONEncoder produces structured JSON (not NDJSON) — separate from existing format
- Commit after each phase or logical task group per implementation plan