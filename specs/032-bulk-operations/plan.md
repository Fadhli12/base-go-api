# Implementation Plan: Bulk Operations

This plan outlines the sequential phases to implement the asynchronous bulk operations feature (branch `032-bulk-operations`) following the Go-API architectural standards.

## Phase 1: Configuration, Domain, and Migrations

1. **Database Migration**
   - Create `migrations/000037_bulk_operations.up.sql` and `migrations/000037_bulk_operations.down.sql`.
   - Define the `bulk_operations` table with appropriate columns including `jsonb` array for tracking errors and item results.
   - Attach indexes on `organization_id`, `user_id`, `status`, and `deleted_at`.

2. **Domain Layer**
   - Create `internal/domain/bulk_operation.go`.
   - Implement the `BulkOperation` GORM entity model (as defined in `data-model.md`).
   - Define status constants (`pending`, `processing`, etc.) and operation constants (`create`, `update`, `delete`).
   - Define DTOs for `BulkItemResult`, `BulkOperationResponse`, and API payload requests.

3. **Configuration**
   - Create or update `internal/config/bulk.go`.
   - Define `BulkConfig` struct.
   - Map environment variables: `BULK_MAX_BATCH_SIZE` (default 100).

4. **Testing**
   - Unit tests to verify parsing of default configurations.

## Phase 2: Repository Layer

1. **Interface Definition**
   - Create `internal/repository/bulk_operation.go`.
   - Define `BulkOperationRepository` interface with methods: `Create`, `FindByID`, `List`, `UpdateProgress`, `UpdateStatus`, `SoftDelete`.

2. **GORM Implementation**
   - Build queries explicitly supporting optional `organization_id` scoping to enforce multi-tenant isolation out-of-the-box.
   - Implement pagination inside the `List` query explicitly mapping `resource_type`, `status`, dates.
   - Implement an atomic `UpdateProgress` method that updates the operation counts and merges/appends items to the `Errors` JSONB field without race conditions.

3. **Testing**
   - Use `testcontainers-go` to write integration tests validating CRUD behaviors, pagination, soft deletions, and updating the JSONB errors structure.

## Phase 3: Worker Integration & Registry

1. **Registry Interface**
   - Create an extensible registry (`internal/service/bulk_registry.go` or similar) containing:
     ```go
     type BulkHandler interface {
         ProcessBatch(ctx context.Context, operationType string, items []json.RawMessage) []domain.BulkItemResult
     }
     ```
   - Implement a mechanism in the core bulk service to map `resource_type` (e.g., `"invoices"`) to a registered `BulkHandler`.

2. **Background Processing Setup**
   - Introduce `internal/service/bulk_worker.go` to process background jobs.
   - Mechanism: Picks up a pending bulk job, marks it updating to `processing` state in `bulk_operations` table.
   - Iterates (or batches) routing into the mapped `BulkHandler` implementation.
   - Receives results, performs final updates to `processed_items`, `failed_items`, and sets status to `completed` + populates `Errors` JSONB.

3. **Cancellation Enforcement**
   - Worker must periodically verify if the operation `status` changed to `cancelled` to halt execution.

4. **Testing**
   - Unit tests for the registry (unsupported resource type injection).
   - Mocked testing for the worker routing mechanism.

## Phase 4: Service Layer

1. **BulkOperation Service**
   - Create `internal/service/bulk_operation.go` wrapping the repository and pushing actions to the worker queue.
   - Implement `Submit(ctx, ...)`: Validates batch size constraints, checks registry for target resource handler, creates `pending` bulk operation record in DB, dispatches to worker queue, emits `EventBus` signals.
   - Implement `Get(...)` and `List(...)` honoring organization context bounds and user permissions.
   - Implement `Cancel(...)`: Enforces valid state transitions (only mutable if `pending` or `processing`) via optimistic locking or transactions.
   
2. **Eventing & Auditing**
   - Ensure the service emits appropriate audit events via `AuditService` upon submitting and cancelling.

3. **Testing**
   - Unit test service methods mocking the repository and queue interfaces.

## Phase 5: HTTP Endpoints & Authentication

1. **Request DTOs & Validation**
   - Create `internal/http/request/bulk_operation.go` managing bulk request structuring.
   - Implement strong API validations enforcing required payload schemas limits.

2. **Controller/Handler**
   - Implement `internal/http/handler/bulk_operation.go`.
   - Register endpoints:
     - `POST /api/v1/bulk/:resource_type` (Accepted 202)
     - `GET /api/v1/bulk` (200 OK wrapper envelope)
     - `GET /api/v1/bulk/:id`
     - `POST /api/v1/bulk/:id/cancel`

3. **Middleware & Permissions**
   - Incorporate Casbin checks within endpoints:
     - `bulk:create` for submissions
     - `bulk:view` for fetching
     - `bulk:cancel` for cancellation
     - `bulk:manage` bypassing org separation bounds for superadmins
   - Tie endpoint into `X-Organization-ID` context flow.

4. **Testing**
   - Write E2E HTTP integration tests verifying auth bounds, 202 states, and parameter validations using standard framework setup.
