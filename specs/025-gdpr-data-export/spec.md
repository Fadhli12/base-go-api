# Feature Specification: GDPR Data Export (Right of Portability)

**Feature Branch**: `025-gdpr-data-export`
**Created**: 2026-05-25
**Status**: Clarified — blockers resolved per Metis/Momus review
**Input**: GDPR Article 20 Right of Portability — user-facing self-service data export. Users request a full export of their personal data, check status, and download the result. Differs from admin-facing Data Import/Export (spec 011) — this is scoped to the authenticated user's own data only.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Request Data Export (Priority: P1)

An authenticated user wants to exercise their GDPR right of portability by requesting a downloadable archive of all personal data the platform holds about them. They submit a request and receive confirmation that the export is being prepared.

**Why this priority**: This is the core GDPR compliance requirement — without the ability to request an export, the feature does not exist. It delivers immediate legal compliance value.

**Independent Test**: Can be fully tested by authenticating as a user, calling `POST /me/data-export`, and verifying that an export request is created with status `queued` and a confirmation response is returned.

**Acceptance Scenarios**:

1. **Given** an authenticated user, **When** they request a data export via `POST /api/v1/me/data-export`, **Then** a `DataExportRequest` record is created with status `queued`, and the response includes the request ID, status, and estimated completion time
2. **Given** an authenticated user, **When** they request a data export while another export is already `queued` or `processing`, **Then** the system returns `409 Conflict` with an error indicating an export is already in progress
3. **Given** an unauthenticated request, **When** they call `POST /api/v1/me/data-export`, **Then** the system returns `401 Unauthorized`
4. **Given** an authenticated user, **When** they request a data export, **Then** the system publishes a `data_export.requested` event on the EventBus for audit/notification purposes

---

### User Story 2 - Check Export Status (Priority: P1)

An authenticated user wants to check the status of their previously requested data export. They poll the endpoint to see if their export is still processing, has completed, or has failed.

**Why this priority**: Without status checking, users cannot know when their export is ready. This completes the core UX loop alongside US1.

**Independent Test**: Can be fully tested by creating an export request (US1), then calling `GET /api/v1/me/data-export` and verifying the response includes the correct status (`queued`, `processing`, `completed`, or `failed`), and when completed, includes the download URL.

**Acceptance Scenarios**:

1. **Given** an authenticated user with a pending export, **When** they call `GET /api/v1/me/data-export`, **Then** the response includes the export request with status `queued` or `processing`
2. **Given** an authenticated user with a completed export, **When** they call `GET /api/v1/me/data-export`, **Then** the response includes status `completed` and a downloadable file URL with expiry information
3. **Given** an authenticated user with a failed export, **When** they call `GET /api/v1/me/data-export`, **Then** the response includes status `failed` and an error description
4. **Given** an authenticated user with no export requests, **When** they call `GET /api/v1/me/data-export`, **Then** the response returns an empty list

---

### User Story 3 - Download Export File (Priority: P1)

An authenticated user whose export has completed wants to download their personal data archive. They receive a time-limited download link.

**Why this priority**: The download is the ultimate deliverable — without it, the export has no user value. This completes the GDPR compliance triad (request → status → download).

**Independent Test**: Can be fully tested by creating an export request, advancing its status to `completed` (via worker processing), then calling `GET /api/v1/me/data-export/:id/download` and verifying the response contains the export as a single structured JSON file organized by resource type.

**Acceptance Scenarios**:

1. **Given** an authenticated user, **When** they call `GET /api/v1/me/data-export/:id/download`, **Then** the system returns the export as a single structured JSON file organized by resource type
2. **Given** an authenticated user with a queued or processing export, **When** they call `GET /api/v1/me/data-export/:id/download`, **Then** the system returns `409 Conflict` indicating the export is not yet ready
3. **Given** an authenticated user, **When** they attempt to download another user's export, **Then** the system returns `403 Forbidden` or `404 Not Found`
4. **Given** an authenticated user, **When** they attempt to download an export after its download link has expired (7 days), **Then** the system returns `410 Gone`

---

### User Story 4 - Admin Manages All Exports (Priority: P2)

An administrator needs to view, manage, and clean up data export requests across all users — including listing all requests, triggering cleanup of expired exports, and monitoring system-wide export activity.

**Why this priority**: Administrative oversight is important for production operations but not required for the core GDPR compliance use case. Users can self-serve without admin involvement.

**Independent Test**: Can be tested by authenticating as an admin user and calling admin endpoints to list all exports, trigger cleanup, and verify that expired exports are soft-deleted.

**Acceptance Scenarios**:

1. **Given** an admin with `data_export:manage` permission, **When** they call `GET /api/v1/data-export/admin/requests`, **Then** the system returns a paginated list of all export requests across all users
2. **Given** an admin with `data_export:manage` permission, **When** they call `POST /api/v1/data-export/admin/cleanup`, **Then** the system triggers cleanup of expired export files and records, returning `202 Accepted`
3. **Given** a regular user without `data_export:manage` permission, **When** they call admin endpoints, **Then** the system returns `403 Forbidden`

---

### User Story 5 - Cancel Export Request (Priority: P2)

An authenticated user wants to cancel a pending or processing export request that is no longer needed, freeing up their slot to request a new export.

**Why this priority**: User autonomy and GDPR compliance — users should be able to withdraw their export request. This also unblocks the "one active export" constraint without waiting for the job to complete naturally.

**Independent Test**: Can be tested by creating an export request (US1), then calling `DELETE /api/v1/me/data-export/:id` and verifying the export status changes to `cancelled` and the user can immediately request a new export.

**Acceptance Scenarios**:

1. **Given** an authenticated user with a `queued` export, **When** they call `DELETE /api/v1/me/data-export/:id`, **Then** the export status changes to `cancelled` and a `data_export.cancelled` event is published
2. **Given** an authenticated user with a `processing` export, **When** they call `DELETE /api/v1/me/data-export/:id`, **Then** the export status changes to `cancelled` (worker will skip it on next pickup)
3. **Given** an authenticated user with a `completed` or `failed` export, **When** they call `DELETE /api/v1/me/data-export/:id`, **Then** the system returns `409 Conflict` (cannot cancel a terminal-state export)
4. **Given** an authenticated user, **When** they attempt to cancel another user's export, **Then** the system returns `404 Not Found`

---

### Edge Cases

- What happens when a user requests an export while another is already `queued`? → Return `409 Conflict`
- What happens if the background worker fails mid-export? → Export status moves to `failed` with error details; user can re-request
- What happens if the export file exceeds storage limits? → Export fails with status `failed` and a descriptive error message; user is advised to contact support. Maximum export file size is 100MB per request
- What happens when a user downloads an export that belongs to another user? → Return `404 Not Found` (no information leakage)
- What happens when an export file expires (7-day TTL)? → `410 Gone` on download attempt
- What happens if a user deletes their account while an export is `processing`? → Export continues to completion; file is available until TTL expiry
- What happens with concurrent requests from the same user? → Only one active export at a time; subsequent requests return `409`
- What happens if Redis or the job queue is temporarily unavailable? → Request is persisted to DB; worker picks it up when queue recovers

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST allow authenticated users to request a full export of their personal data via `POST /api/v1/me/data-export`
- **FR-002**: System MUST prevent users from submitting concurrent export requests — only one active export per user at a time (`pending` or `processing`); however, users MAY immediately request a new export once the previous request reaches a terminal state (`completed`, `failed`, or expired) with no cooldown period
- **FR-003**: System MUST process export requests asynchronously via the existing background job queue
- **FR-004**: System MUST collect user data from the following resources: user profile, invoices, comments, media, activities, notifications, settings, tags, and any other entity owned by the user
- **FR-005**: System MUST generate the export as a single structured JSON file organized by resource type (reusing the existing `ExportService` format pipeline), with a maximum file size of 100MB per export request
- **FR-006**: System MUST allow authenticated users to check their export status via `GET /api/v1/me/data-export`
- **FR-007**: System MUST allow authenticated users to download completed exports via `GET /api/v1/me/data-export/:id/download`
- **FR-008**: System MUST enforce download authorization — users can only download their own exports; admins with `data_export:manage` may list and cleanup exports but MUST NOT download user data files (privacy protection per GDPR)
- **FR-009**: System MUST set an expiry TTL on export files (default: 7 days), after which downloads return `410 Gone`
- **FR-010**: System MUST publish EventBus events: `data_export.requested`, `data_export.completed`, `data_export.failed`
- **FR-011**: System MUST enforce RBAC permissions: `data_export:request` (user self-service), `data_export:download` (download own export), `data_export:manage` (admin: view all, cleanup)
- **FR-012**: System MUST audit-log all export request, download, and cleanup operations
- **FR-013**: System MUST include organization-scoped data when the user belongs to an organization — the export contains data from all organizations the user is a member of
- **FR-014**: System MUST provide admin endpoints for listing all export requests and triggering cleanup of expired exports
- **FR-015**: System MUST soft-delete expired export records via a background reaper (configurable retention days)
- **FR-016**: System MUST fail open on Redis/queue errors — persist the request to DB and let the worker pick it up on recovery
- **FR-017**: System MUST allow authenticated users to cancel their own `queued` or `processing` export requests via `DELETE /api/v1/me/data-export/:id`
- **FR-018**: System MUST enforce user-scoping on all `/me/data-export` endpoints — users can only access their own exports; attempts to access another user's export return `404 Not Found`
- **FR-019**: System MUST recover stuck exports — if an export remains in `processing` status for more than 5 minutes, a reaper resets it to `queued` for retry (matching the webhook stuck-delivery pattern)
- **FR-020**: System MUST enforce the 100MB file size limit during export generation — if exceeded, the export fails with status `failed` and error message indicating the size limit
- **FR-021**: System MUST produce structured JSON output (not NDJSON) for GDPR exports — format: `{"users": [...], "invoices": [...], ...}` organized by resource type
- **FR-022**: System MUST use a 7-day download TTL for GDPR exports (overriding the data portability default of 24h), configurable via `GDPR_DATA_EXPORT_FILE_TTL`
- **FR-023**: System MUST include only non-deleted data for self-service GDPR exports — soft-deleted entities (`deleted_at IS NOT NULL`) are excluded from the export

### Key Entities

- **DataExportRequest**: Extends the existing `ExportJob` entity with GDPR-specific fields — reuses: ID (UUID), Status (queued/processing/completed/failed/cancelled), EntityTypes, Format, FilePath, FileExpiresAt, RecordCount, ErrorMessage, HmacSignature, CreatedBy. GDPR-specific additions: `file_expires_at` overridden to 7-day TTL, `processing_started_at` for stuck job recovery. **Note**: This reuses the existing `export_jobs` table, NOT a new table. A partial unique index `(created_by) WHERE status IN ('queued', 'processing')` enforces the one-active-per-user constraint.
- **GDPRJSONEncoder**: New `FormatEncoder` implementation producing structured JSON (`{entityType: [records]}`) — separate from the existing NDJSON encoder used by data portability import/export roundtrip.
- **DataExportEvent**: EventBus event types — `data_export.requested`, `data_export.completed`, `data_export.failed`, `data_export.cancelled` — carrying user_id, export_id, and organization context. Separate from existing `export.created/completed/failed` events.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Any authenticated user can request, track, and download their personal data export within 3 clicks/actions
- **SC-002**: Export requests transition from `queued` to `completed` within 5 minutes for accounts with up to 10,000 records across all resource typess
- **SC-003**: Users can only access their own export data — cross-user access attempts fail with no information leakage
- **SC-004**: Expired export downloads return `410 Gone` consistently within the configured TTL window
- **SC-005**: All export request, completion, failure, and download events are recorded in the audit log
- **SC-006**: Concurrent export requests by the same user are properly rejected with `409 Conflict`

## Clarifications

### Session 2026-05-25

- Q: What is the deliverable format for the data export (ZIP or JSON)? → A: Single structured JSON file containing all user data organized by resource type
- Q: Can users immediately request a new export after the previous one expires or fails? → A: Yes, immediate re-request allowed — no cooldown after any terminal state (completed, expired, or failed)
- Q: Should admins with data_export:manage be able to download any user's export file? → A: No — admins can only list and cleanup exports, NOT download user data (privacy protection per GDPR)
- Q: What is the maximum export file size and what happens when exceeded? → A: 100MB maximum per export file; if exceeded, the export fails with a descriptive error and the user is advised to contact support

### Pre-Plan Review (Metis + Momus)

**Resolved Blockers:**
1. **B1 — Format conflict**: Existing `JSONEncoder` produces NDJSON; GDPR spec requires structured JSON. Resolution: Create `GDPRJSONEncoder` (separate from existing NDJSON encoder).
2. **B2 — Status mismatch**: Spec said "pending" but existing code uses "queued". Resolution: Reuse existing status constants (`queued`, `processing`, `completed`, `failed`, `cancelled`). Spec updated throughout.
3. **B3 — Service-level enforcer**: Existing `exportService` stores `*permission.Enforcer` (convention violation). Resolution: GDPR handler enforces permissions at handler/middleware level only. GDPR service MUST NOT hold enforcer.

**Resolved Gaps:**
- G1: Added US5 (Cancel Export) with `DELETE /me/data-export/:id`
- G2: Added `FindByCreatedBy`, `HasActiveExport` repository methods (extend existing repo)
- G3: Admin download restriction enforced via handler-level scope check (`created_by == requesting_user_id`)
- G4: GDPS-specific event types (`data_export.*`) separate from existing `export.*`
- G5: Race condition test added (two simultaneous POSTs → exactly one 201, one 409)

**Architecture Decision: Extend, don't parallel.** GDPR feature wraps existing `ExportService` with user-scoping, GDPR-specific encoder, and 7-day TTL. No parallel service. Reuses `ExportJob` entity with partial unique index.

## Assumptions

- Users have stable internet connectivity for file download
- The existing `ExportService` (feature 020) is extended/reused for user-scoped data collection and file generation — NO parallel service
- The existing background job queue (`internal/service/job_worker.go`) handles async export processing
- The existing `ExportJob` domain entity and `export_jobs` table are reused with GDPR-specific additions (partial unique index, processing_started_at)
- Export file format is structured JSON (`{entityType: [records]}`) via a new `GDPRJSONEncoder` — NOT the existing NDJSON encoder
- The status lifecycle uses existing constants: `queued → processing → completed/failed/cancelled` — NOT a new "pending" status
- Storage driver (local/S3/MinIO) for export files uses the same configuration as media uploads
- GDPR export file TTL is 7 days (configurable via `GDPR_DATA_EXPORT_FILE_TTL`), separate from the data portability default of 24h
- Maximum concurrent exports per user: 1 (enforced via partial unique index on `(created_by) WHERE status IN ('queued', 'processing')`)
- The export is a single structured JSON file containing all user-owned non-deleted entities
- Organization-scoped data is included only for organizations where the user is an active (non-deleted) member
- Self-service GDPR exports include only non-deleted data (soft-deleted entities excluded)
- Mobile support is out of scope for v1; the API endpoints are REST-only
- Export requests are scoped to the user — admins cannot request exports on behalf of users
- GDPR service MUST NOT hold `*permission.Enforcer` — all permission checks at handler/middleware level
- Admin users with `data_export:manage` can list and cleanup exports but MUST NOT download user data files (GDPR privacy)
- Stuck export recovery follows the webhook pattern: jobs in `processing` for >5 minutes are reset to `queued`