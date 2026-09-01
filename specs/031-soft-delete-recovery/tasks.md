# Implementation Tasks: Soft Delete Recovery

**Branch**: `031-soft-delete-recovery` | **Plan**: [plan.md](./plan.md)

---

## Overview

This document defines all implementation tasks for the Soft Delete Recovery feature, organized by phase. Tasks follow strict checklist format with dependencies clearly marked.

**Total Tasks**: 8
**Estimated Effort**: 2 days
**Parallel Opportunities**: 3 tasks can run in parallel

---

## Task Dependency Graph

```
Phase 1 (Interfaces & Contracts)
└── T001: Recovery interfaces and registry

Phase 2 (Domain Adapters - Parallel)
├── T002: Extend UserRepository (depends on T001)
├── T003: Extend OrganizationRepository (depends on T001)
└── T004: Extend ScheduledTaskRepository (depends on T001)

Phase 3 (Service & HTTP)
├── T005: RecoveryService (depends on T001-T004)
└── T006: RecoveryHandler (depends on T005)

Phase 4 (Wiring & Tests)
├── T007: Dependency Injection and Permissions (depends on T006)
└── T008: Integration Tests (depends on T007)
```

---

## Phase 1: Shared Interfaces & Domain Contracts

**Goal**: Define standard interfaces, request DTOs, and the central registry.

- [ ] T001 [P] Create `internal/domain/recovery.go` with `RecoverableItem`, `RecoverableListResponse`, and `RecoverableRepository` interface. Create `internal/http/request/recovery.go` with DTOs. Implement `RecoveryRegistry` in `internal/service/recovery_registry.go`.

**File Paths**:
- `internal/domain/recovery.go` - Entities and interfaces.
- `internal/http/request/recovery.go` - Request parsing/response DTOs.
- `internal/service/recovery_registry.go` - Defines register and locator functions for domain repos.

**Dependencies**: None.

---

## Phase 2: Domain Adapters

**Goal**: Extend core repositories to implement `RecoverableRepository` and allow soft delete listing/restoration.

- [ ] T002 [P] Extend `UserRepository` (`internal/repository/user.go`) to implement `RecoverableRepository` (using `Unscoped()`), mapping deleted items and restoring by wiping `deleted_at`. Handle unique constraint conflicts.
- [ ] T003 [P] Extend `OrganizationRepository` (`internal/repository/organization.go`) to implement `RecoverableRepository`.
- [ ] T004 [P] Extend `ScheduledTaskRepository` (`internal/repository/scheduled_task.go`) to implement `RecoverableRepository`.

**File Paths**:
- `internal/repository/user.go`
- `internal/repository/organization.go`
- `internal/repository/scheduled_task.go`

**Dependencies**: T001.

---

## Phase 3: Service Layer & HTTP Handlers

**Goal**: Build the core service integrating the registry, and expose missing RBAC-protected REST endpoints.

- [ ] T005 Create `internal/service/recovery.go` implementing `RecoveryService`, consuming `RecoveryRegistry` and `AuditService`. Implement `ListDeleted` and `RestoreDeleted`.
- [ ] T006 Create `internal/http/handler/recovery.go` exposing `GET /api/v1/recovery/:resource_type` and `POST /api/v1/recovery/:resource_type/:id/restore`. Map 404 and 409 errors correctly.

**File Paths**:
- `internal/service/recovery.go`
- `internal/http/handler/recovery.go`

**Dependencies**: T002-T004 for stable interfaces to call.

---

## Phase 4: Dependency Injection & Testing

**Goal**: Integrate the feature into the API server lifecycle and cover logic with integration tests.

- [ ] T007 Wire `RecoveryService` and `RecoveryRegistry` in `cmd/api/main.go`. Initialize the registry with `user`, `organization`, and `scheduled_task` repositories. Enforce `recovery:view` and `recovery:manage` in `config/permissions.yaml`.
- [ ] T008 Implement integration tests in `tests/integration/recovery_test.go` covering listing soft deleted items, successful restorations, 409 conflicts on duplicate credentials post-restoration, and audit logging.

**File Paths**:
- `cmd/api/main.go`
- `internal/http/server.go` (if route groups are managed here)
- `config/permissions.yaml`
- `tests/integration/recovery_test.go`

**Dependencies**: T006.

---

## Success Metrics

| Metric | Target |
|--------|--------|
| Test Coverage | ≥ 80% across modified files |
| Audit Consistency | `recovery.restore` event accurately stored |
| Graceful Conflicts | Attempting to restore a user with taken email returns 409 |