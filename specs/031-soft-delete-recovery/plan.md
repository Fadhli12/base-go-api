# Implementation Plan: Soft Delete Recovery

## Overview

This implementation plan details the steps to introduce a centralized soft-delete recovery system. The design relies on the `RecoveryRegistry` pattern to decouple domains, and uses GORM's `Unscoped()` function to locate and restore softly deleted models. 

The feature branch is `031-soft-delete-recovery`.

## Phase 1: Shared Interfaces & Domain Contracts
**Goal:** Define the standard interfaces and structures without modifying existing logic.

1. Create `internal/domain/recovery.go`.
   - Define `RecoverableItem` and `RecoverableListResponse` structs.
   - Define `RecoverableRepository` interface with `ListDeleted` and `RestoreDeleted`.
2. Create `internal/http/request/recovery.go`.
   - Define DTOs: `RecoveryRestoreResponse`.
3. Create `internal/service/recovery_registry.go`.
   - Define `RecoveryRegistry` with `Register` and `Get` functions.

## Phase 2: Domain Adapters
**Goal:** Extend core repositories to implement `RecoverableRepository`. (To start, we'll implement `users` and `organizations`).

1. Update `internal/repository/user.go` to implement `RecoverableRepository`.
   - `ListDeleted`: Query using `db.Unscoped().Where("deleted_at IS NOT NULL")`. Return mapped `RecoverableItem` payload.
   - `RestoreDeleted`: Use `db.Unscoped().Model(&user).Where("deleted_at IS NOT NULL").Update("deleted_at", nil)`.
   - Account for unique constraint conflicts when restoring (e.g. restoring a user whose email is now in use), translating standard DB errors to `409 Conflict`.
2. Update `internal/repository/organization.go` (if exists) or another prominent domain model (like `invoice` or `media`).
   - Implement `RecoverableRepository` with similarly scoped queries.

## Phase 3: Service Layer
**Goal:** Implement the centralized standard service.

1. Create `internal/service/recovery.go`.
   - Define `RecoveryService` struct receiving `*RecoveryRegistry` and `AuditService`.
   - `ListDeleted(ctx, resourceType, page, perPage, search)`:
     - Check registry. Return 400 Bad Request if missing.
     - Call `repo.ListDeleted`.
   - `RestoreDeleted(ctx, resourceType, id)`:
     - Check registry, return 400 if missing.
     - Validate ID parsing.
     - Call `repo.RestoreDeleted`.
     - Log an audit event (`recovery.restore`) marking actor and action.

## Phase 4: HTTP Handlers
**Goal:** Expose endpoints mapped to permissions.

1. Create `internal/http/handler/recovery.go`.
   - Implement `GET /api/v1/recovery/:resource_type` using `ListDeleted`.
   - Implement `POST /api/v1/recovery/:resource_type/:id/restore` using `RestoreDeleted`.
2. Map response DTOs and handle specific Sentinel errors like `ErrNotFound` and `ErrConflict`.

## Phase 5: Dependency Injection & Wiring
**Goal:** Wire everything together at startup.

1. Update `cmd/api/main.go`.
   - Initialize `RecoveryRegistry`.
   - Register the available adapters (`registry.Register("users", userRepo)`).
   - Initialize `RecoveryService` and `RecoveryHandler`.
   - Hand the handler off to `RegisterRoutes(v1, jwtSecret)` and connect RBAC checks.
2. Update `config/permissions.yaml`.
   - Add resources `recovery`.
   - Map roles to `recovery:view` and `recovery:manage`.
3. Ensure the test suite passes and migration of seeded permissions completes seamlessly.

## Phase 6: Integration Tests
**Goal:** Prove the multi-domain capabilities and authorization properly.

1. Create `tests/integration/recovery_test.go`.
   - Test P1 (List Endpoints): Mock delete a user, list missing, test unauth.
   - Test P1 (Restore Endpoint): Restore deleted user, expect normal access to return it.
   - Test P3 (Conflicts): Soft delete user A, create user B with same email, restore A -> should 409.
   - Test P4 (Audit): Verify audit log contains restore actions.
