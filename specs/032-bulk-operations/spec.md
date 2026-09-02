# Feature Specification: Bulk Operations API

**Feature Branch**: `032-bulk-operations`  
**Created**: 2026-09-02  
**Status**: Draft  
**Input**: User description: "SaaS APIs need batch create/update/delete (e.g., create 100 invoices at once, bulk delete media). This uses existing background job queue for async processing to avoid blocking HTTP requests. We need extensible entity registry pattern so we can register handlers per resource type. Partial success semantics are expected (individual item failures don't stop the batch). Max batch size 100 (configurable via `BULK_MAX_BATCH_SIZE`). Service: `bulk_operation`, Handler: `bulk_operation`, Request/Response DTOs: `bulk_operation`, Domain entity: `bulk_operation` (though this might just map to generating a `job` entity for tracking under hood). Endpoints: `POST /api/v1/bulk/:resource_type`, `GET /api/v1/bulk`, `GET /api/v1/bulk/:id`, `POST /api/v1/bulk/:id/cancel`. Permissions: `bulk:create`, `bulk:view`, `bulk:cancel`, `bulk:manage` (admin)."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Submit Asynchronous Batch Operations (Priority: P1)

Users and client applications need to execute batch actions across many records at once, such as generating 100 invoices or deleting multiple media assets. Instead of making dozens of separate HTTP calls that risk timeouts, the client submits a single bulk request with an array of items. The API accepts the batch immediately, assigns a tracking identifier, and queues the items for background processing.

**Why this priority**: Batch submission is the foundational entry point for this feature. It removes client-side network overhead and keeps HTTP response times fast by preventing long-running synchronous database work.

**Independent Test**: Can be tested by sending a POST request to `/api/v1/bulk/:resource_type` with an array of items and a valid action type, verifying that the system returns 202 Accepted with a unique operation identifier and initial queued status.

**Acceptance Scenarios**:

1. **Given** an authenticated user with `bulk:create` permission, **When** they submit `POST /api/v1/bulk/invoices` with action `create` and an array of 50 invoice objects, **Then** the system returns 202 Accepted containing a unique operation ID, status `queued`, total item count of 50, and a tracking URL.
2. **Given** a batch request containing 101 items when the maximum batch size is 100, **When** the user submits the request, **Then** the system rejects it immediately with 400 Bad Request indicating that the item count exceeds the configured limit.
3. **Given** a request payload with an empty items array, **When** the user submits the request, **Then** the system returns 400 Bad Request.
4. **Given** an unsupported or unregistered resource type in the path, **When** the user submits `POST /api/v1/bulk/unknown_resource`, **Then** the system returns 400 Bad Request specifying that the resource type is not supported.
5. **Given** an invalid action type (such as `archive` when only `create`, `update`, `delete` are supported), **When** submitted, **Then** the system returns 400 Bad Request with validation errors.
6. **Given** an authenticated user lacking `bulk:create` permission, **When** they attempt to submit a batch operation, **Then** the system returns 403 Forbidden.

---

### User Story 2 - Track Batch Status and Partial Success Results (Priority: P1)

Clients need to poll or inspect the status of their submitted bulk operations to see progress and review results. Bulk operations follow partial success rules, so valid items succeed even if some items fail validation or hit errors. Once processing finishes, the user receives an itemized breakdown showing which items succeeded with their resulting entity IDs, and which items failed along with specific error reasons.

**Why this priority**: Without status tracking and detailed outcome reporting, clients cannot know when background processing finishes or which records require manual correction.

**Independent Test**: Can be tested by submitting a batch containing both valid and invalid records, polling `GET /api/v1/bulk/:id` until completion, and verifying that the final payload lists succeeded items alongside item-level error details for the failed items.

**Acceptance Scenarios**:

1. **Given** an in-progress bulk operation, **When** the owner requests `GET /api/v1/bulk/:id` with `bulk:view` permission, **Then** the system returns 200 OK with progress metrics including `total_items`, `processed_items`, `succeeded_items`, `failed_items`, and current status `processing`.
2. **Given** a finished batch where 80 items succeeded and 20 items had invalid email formats, **When** the user fetches `GET /api/v1/bulk/:id`, **Then** the status reports `completed` (or `completed_with_errors`), `succeeded_items` is 80, `failed_items` is 20, and the `errors` array provides the item index and error message for each of the 20 failed items.
3. **Given** a non-existent operation ID, **When** queried, **Then** the system returns 404 Not Found.
4. **Given** an operation owned by Organization A, **When** a user from Organization B without administrative rights attempts to fetch its status, **Then** the system returns 404 Not Found to protect tenant privacy.
5. **Given** an unauthenticated request, **When** calling `GET /api/v1/bulk/:id`, **Then** the system returns 401 Unauthorized.

---

### User Story 3 - List and Filter Bulk Operation History (Priority: P2)

Users and administrative teams need to review historical bulk operations to audit past batch jobs, monitor queue throughput, and troubleshoot problematic imports. They can list past operations with pagination and apply filters by status, resource type, or date range.

**Why this priority**: Listing operations gives users visibility into their account activity over time, while letting administrators monitor background batch workloads across the system.

**Independent Test**: Can be tested by creating several batch operations across different resource types, calling `GET /api/v1/bulk` with various filter parameters, and confirming that the returned list matches the query criteria and pagination bounds.

**Acceptance Scenarios**:

1. **Given** an authenticated user with `bulk:view` permission, **When** they call `GET /api/v1/bulk?page=1&per_page=20`, **Then** the system returns 200 OK with a paginated list of bulk operations created by the user or their organization.
2. **Given** query filters `status=completed` and `resource_type=media`, **When** the user queries the list endpoint, **Then** only completed media bulk operations are included in the results.
3. **Given** an administrator with `bulk:manage` permission, **When** they query `GET /api/v1/bulk`, **Then** they can view operations across all tenants and users.
4. **Given** a standard user without `bulk:manage` permission, **When** they query the list endpoint, **Then** the list is strictly scoped to their own tenant organization.

---

### User Story 4 - Cancel Pending or In-Progress Operations (Priority: P2)

When a user realizes they uploaded incorrect data or initiated a batch operation by mistake, they need the ability to cancel it before all items finish. When a cancellation request is accepted, the background processor halts further item execution. Items that already finished stay in place, while remaining unexecuted items are marked as cancelled or skipped.

**Why this priority**: Cancellation allows users to stop unwanted batch actions early, preventing widespread data corruption or wasted system resources.

**Independent Test**: Can be tested by submitting a large batch operation, immediately issuing `POST /api/v1/bulk/:id/cancel` while the job is queued or processing, and confirming that the status changes to `cancelled` with unprocessed items skipped.

**Acceptance Scenarios**:

1. **Given** a bulk operation in `queued` or `processing` status, **When** the owner submits `POST /api/v1/bulk/:id/cancel` with `bulk:cancel` permission, **Then** the system transitions the operation status to `cancelled`, halts further processing, and returns 200 OK.
2. **Given** an operation that has already reached `completed`, `failed`, or `cancelled` status, **When** a user attempts to cancel it, **Then** the system returns 409 Conflict indicating that the operation cannot be cancelled in its current state.
3. **Given** a user who has `bulk:view` but lacks `bulk:cancel` permission, **When** they attempt to cancel an operation, **Then** the system returns 403 Forbidden.
4. **Given** an in-progress batch that gets cancelled after 30 of 100 items processed, **When** its final status is queried, **Then** `processed_items` is 30, `succeeded_items` reflects the processed successes, and remaining 70 items are marked skipped.

---

### User Story 5 - Extensible Domain Resource Registry (Priority: P3)

Backend developers need a clean, decoupled way to register new resource handlers into the bulk operations engine. Each domain (such as invoices, media, users, comments) implements a standard handler contract defining how create, update, and delete actions execute for that specific entity type. The bulk operation service routes incoming requests to the registered handler without hardcoding domain-specific logic in the core engine.

**Why this priority**: An extensible registry lets new application modules add bulk capabilities effortlessly without modifying core bulk handling code or creating circular dependencies.

**Independent Test**: Can be tested by registering multiple distinct domain handlers during application startup and verifying that bulk operations for each registered resource execute through their respective domain handlers.

**Acceptance Scenarios**:

1. **Given** a registered domain handler for a resource type, **When** a bulk operation executes for that type, **Then** the bulk worker delegates each item execution to the registered domain handler.
2. **Given** a request specifying an unregistered resource type, **When** submitted at API boundaries, **Then** the system rejects the request immediately before creating an operation record.
3. **Given** domain-specific validations within a handler, **When** an individual item fails validation, **Then** the handler returns a structured error that gets recorded in the bulk operation item results.

---

### Edge Cases

- What happens if a batch payload exceeds the configured `BULK_MAX_BATCH_SIZE`? The API immediately rejects the request with 400 Bad Request without enqueuing any job.
- What happens if an individual item in a batch experiences a database timeout or unique constraint violation? The worker records the failure for that specific item in the results list and continues processing the remaining items in the batch.
- What happens if the background worker process crashes midway through a batch? The job system detects the stuck job via timeout or heartbeat and marks it failed, or allows safe retry if configured.
- What happens if a user submits an update or delete batch with non-existent entity IDs? The domain handler marks those individual items as failed with not-found errors, while valid IDs proceed normally.
- What happens if a client submits an invalid UUID in `:id`? The endpoint validates path parameters and returns 400 Bad Request.
- What happens if two cancel requests for the same operation arrive simultaneously? The first request updates the status to `cancelled`. The second request receives 409 Conflict because the operation is already cancelled.
- What happens if a batch contains duplicate records within the same payload? The domain handler processes them sequentially. If the second item causes a unique conflict, it fails individually while the first succeeds.
- What happens if the background queue service is temporarily unavailable during submission? The submission endpoint fails gracefully and returns 503 Service Unavailable so the client knows to retry.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST provide an asynchronous bulk operations service that receives, queues, and tracks multi-item operations.
- **FR-002**: System MUST implement a resource registry that maps resource type string identifiers (e.g., `invoices`, `media`, `users`, `comments`) to domain-specific bulk action handlers.
- **FR-003**: System MUST expose `POST /api/v1/bulk/:resource_type` to accept batch requests containing an action (`create`, `update`, `delete`) and an array of item payloads.
- **FR-004**: System MUST validate that the number of items in a batch is between 1 and the configured maximum limit (`BULK_MAX_BATCH_SIZE`, defaulting to 100), returning 400 Bad Request if empty or oversized.
- **FR-005**: System MUST validate that the requested `:resource_type` exists in the registry, returning 400 Bad Request when the type is unknown.
- **FR-006**: System MUST return HTTP 202 Accepted upon successful submission, including the operation identifier, current status (`queued`), item count, and creation timestamp.
- **FR-007**: System MUST process bulk items asynchronously in the background using an internal job queue to avoid blocking HTTP connections.
- **FR-008**: System MUST apply partial success semantics, ensuring that errors on individual items do not abort or roll back other items in the same batch.
- **FR-009**: System MUST expose `GET /api/v1/bulk/:id` to retrieve real-time status, summary metrics, and itemized results of a specific bulk operation.
- **FR-010**: System MUST track progress metrics for each bulk operation, including `total_items`, `processed_items`, `succeeded_items`, and `failed_items`.
- **FR-011**: System MUST record structured error details for failed items, capturing the item index, target entity identifier if applicable, error code, and error message.
- **FR-012**: System MUST expose `GET /api/v1/bulk` to list bulk operations with pagination (`page`, `per_page`) and optional filters (`resource_type`, `status`, `since`, `until`).
- **FR-013**: System MUST expose `POST /api/v1/bulk/:id/cancel` to cancel a bulk operation in `queued` or `processing` status, skipping any remaining unprocessed items.
- **FR-014**: System MUST return 409 Conflict if a cancellation request is submitted for an operation that is already in a terminal state (`completed`, `failed`, `cancelled`).
- **FR-015**: System MUST enforce role-based access control requiring `bulk:create` permission to submit batch operations.
- **FR-016**: System MUST enforce role-based access control requiring `bulk:view` permission to inspect status and list operations.
- **FR-017**: System MUST enforce role-based access control requiring `bulk:cancel` permission to cancel operations.
- **FR-018**: System MUST enforce role-based access control requiring `bulk:manage` permission for administrators to view, filter, or manage operations across all users and organizations.
- **FR-019**: System MUST enforce tenant and user isolation, preventing non-administrative users from viewing or modifying bulk operations belonging to other organizations or users.
- **FR-020**: System MUST generate an audit log record when a bulk operation is created, completed, or cancelled.

### Key Entities *(include if feature involves data)*

- **Bulk Operation**:
  - `id`: Unique identifier of the bulk operation (UUID).
  - `organization_id`: Tenant organization identifier (UUID, nullable for global scope).
  - `user_id`: Identifier of the user who initiated the operation (UUID).
  - `resource_type`: Target resource name registered in the engine, such as `invoices` or `media` (string).
  - `action`: Type of batch operation: `create`, `update`, or `delete` (string).
  - `status`: Current lifecycle state: `queued`, `processing`, `completed`, `failed`, `cancelled` (string).
  - `total_items`: Total count of items submitted in the batch (integer).
  - `processed_items`: Count of items processed so far (integer).
  - `succeeded_items`: Count of items that completed successfully (integer).
  - `failed_items`: Count of items that failed during processing (integer).
  - `error_summary`: High-level error message if the entire operation encountered a system failure (string, nullable).
  - `created_at`: Timestamp when the operation was submitted (timestamp).
  - `started_at`: Timestamp when background processing began (timestamp, nullable).
  - `completed_at`: Timestamp when processing finished or was halted (timestamp, nullable).

- **Bulk Item Result**:
  - `id`: Unique identifier of the item result record (UUID).
  - `bulk_operation_id`: Reference to the parent bulk operation (UUID).
  - `item_index`: Zero-based index of the item as submitted in the original request payload (integer).
  - `resource_id`: Identifier of the created, updated, or deleted entity if available (UUID or string, nullable).
  - `status`: Individual item outcome: `succeeded`, `failed`, `skipped` (string).
  - `error_code`: Machine-readable error code if the item failed (string, nullable).
  - `error_message`: Human-readable error description if the item failed (string, nullable).
  - `data`: Optional returned summary data from the domain handler for successful items (structured object, nullable).

- **Resource Registry Handler**:
  - `resource_type`: Identifier key for the registered domain (string).
  - `supported_actions`: Set of permitted actions (`create`, `update`, `delete`).
  - `handler_fn`: Execution callback or interface method that processes individual items within the domain.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Batch submission endpoint responds with 202 Accepted in under 100 milliseconds for batches of up to 100 items.
- **SC-002**: Background worker throughput processes a full batch of 100 items within 5 seconds under normal system load.
- **SC-003**: 100% of failed items within a batch capture structured error codes and messages without halting the remaining valid items.
- **SC-004**: Cancellation requests take effect within 1 second, ensuring no further unexecuted items are processed.
- **SC-005**: 100% of unauthorized requests lacking appropriate permissions (`bulk:create`, `bulk:view`, `bulk:cancel`) are rejected with 401 or 403 status codes.
- **SC-006**: Registering a new domain resource type requires only implementing the standard domain handler interface and registering it, with zero modifications to the core bulk operation engine.

## Assumptions

- Bulk operations process asynchronously through the existing background worker and job infrastructure.
- The maximum allowed batch size is controlled by configuration (`BULK_MAX_BATCH_SIZE`) with a default of 100 items.
- Domain handlers handle their own per-item transaction boundaries or validation checks.
- Results and error details are persisted so clients can fetch them after background processing completes.
- Default pagination for listing bulk operations returns 20 records per page with a maximum limit of 100 records per page.
- Storage of completed bulk operation results follows standard retention policies or cleanup schedules.
