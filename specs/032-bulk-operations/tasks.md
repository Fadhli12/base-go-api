# Implementation Tasks: Bulk Operations

This document breaks down the implementation plan from `plan.md` into actionable tasks.

## Phase 1: Configuration, Domain, and Migrations

- [ ] [Task1.1] Create `migrations/000037_bulk_operations.up.sql` and `migrations/000037_bulk_operations.down.sql` defining the `bulk_operations` table with a `jsonb` array for tracking errors and item results, and indices on `organization_id`, `user_id`, `status`, and `deleted_at`.
- [ ] [Task1.2] Create `internal/domain/bulk_operation.go` with the `BulkOperation` GORM entity model, status/operation constants, and DTOs (`BulkItemResult`, `BulkOperationResponse`, payload requests).
- [ ] [Task1.3] Create `internal/config/bulk.go` defining the `BulkConfig` struct and mapping environment variables like `BULK_MAX_BATCH_SIZE` (default 100).
- [ ] [Task1.4] Write unit tests in `internal/config/bulk_test.go` to verify parsing of default configurations.

## Phase 2: Repository Layer

- [ ] [Task2.1] Create `internal/repository/bulk_operation.go` and define the `BulkOperationRepository` interface with methods: `Create`, `FindByID`, `List`, `UpdateProgress`, `UpdateStatus`, `SoftDelete`.
- [ ] [Task2.2] Implement GORM queries in `internal/repository/bulk_operation.go` enforcing optional `organization_id` scoping for multi-tenant isolation, and pagination for `List`.
- [ ] [Task2.3] Implement an atomic `UpdateProgress` method in `internal/repository/bulk_operation.go` that safely updates operation counts and appends to the `Errors` JSONB field.
- [ ] [Task2.4] Write integration tests (e.g., `tests/integration/bulk_operation_repo_test.go`) validating CRUD behaviors, pagination, soft deletions, and updating the JSONB errors structure using `testcontainers-go`.

## Phase 3: Worker Integration & Registry

- [ ] [Task3.1] Create `internal/service/bulk_registry.go` defining the `BulkHandler` interface and an extensible registry for mapping `resource_type` to handlers.
- [ ] [Task3.2] Write unit tests in `internal/service/bulk_registry_test.go` to ensure the registry behaves properly (e.g., handling unsupported resource types).
- [ ] [Task3.3] Create `internal/service/bulk_worker.go` to pick up pending bulk jobs, route them via the `BulkHandler`, process results, and update status, processed counts, and the JSONB errors payload.
- [ ] [Task3.4] Add logic to `internal/service/bulk_worker.go` to periodically verify if an operation's `status` has changed to `cancelled` and halt execution.
- [ ] [Task3.5] Write TDD tests in `internal/service/bulk_worker_test.go` mocking the worker routing mechanism, registry handling, and cancellation enforcement.

## Phase 4: Service Layer

- [ ] [Task4.1] Create `internal/service/bulk_operation.go` providing `Submit`, `Get`, `List`, and `Cancel` methods enforcing batch size constraints, valid state transitions, optimistic locking, and organization context bounds.
- [ ] [Task4.2] Integrate `EventBus` signals and emit `AuditService` audit logs upon bulk submissions and cancellations in `internal/service/bulk_operation.go`.
- [ ] [Task4.3] Write TDD unit tests in `internal/service/bulk_operation_test.go` heavily mocking the repository and queue interfaces for checking validation and state enforcement.

## Phase 5: HTTP Endpoints & Authentication

- [ ] [Task5.1] Create `internal/http/request/bulk_operation.go` managing bulk request structuring and strong API validations for payload limits.
- [ ] [Task5.2] Create `internal/http/handler/bulk_operation.go` with implementations for `POST /api/v1/bulk/:resource_type`, `GET /api/v1/bulk`, `GET /api/v1/bulk/:id`, and `POST /api/v1/bulk/:id/cancel`.
- [ ] [Task5.3] Integrate Casbin checks within endpoints (`bulk:create`, `bulk:view`, `bulk:cancel`, `bulk:manage`) and properly inject the `X-Organization-ID` context flow in the handler layer and router definition.
- [ ] [Task5.4] Write E2E HTTP integration tests (e.g., `tests/integration/bulk_operation_handler_test.go`) validating auth bounds, 202 states, and payload validation requirements.
