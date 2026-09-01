# Data Model: Soft Delete Recovery

## Overview

The soft delete recovery feature crosses all domains but requires no new database tables. Instead, it relies on GORM's existing `deleted_at` column and the `Unscoped()` query modifier. We will define an interface that repositories can implement, and a registry to map string resource types to those interfaces.

## Interfaces

### `RecoverableRepository`

Any repository that wants to participate in soft-delete recovery must implement this interface.

```go
package domain

import (
    "context"
    "github.com/google/uuid"
)

// RecoverableItem represents a generic summary for a soft-deleted resource.
type RecoverableItem struct {
    ID             uuid.UUID   `json:"id"`
    ResourceType   string      `json:"resource_type"`
    DeletedAt      *string     `json:"deleted_at"` // ISO8601 string or time.Time
    OrganizationID *uuid.UUID  `json:"organization_id,omitempty"` // For tenant-scoped resources
    Data           interface{} `json:"data"` // A domain-specific summary/DTO
}

// RecoverableListResponse represents a paginated response for soft-deleted items.
type RecoverableListResponse struct {
    Items []RecoverableItem `json:"items"`
    Total int64             `json:"total"`
}

// RecoverableRepository defines the contract for restoring soft-deleted resources.
type RecoverableRepository interface {
    // ListDeleted returns a paginated list of soft-deleted items
    ListDeleted(ctx context.Context, page, perPage int, search string) (*RecoverableListResponse, error)
    
    // RestoreDeleted restores a specific soft-deleted item and returns the restored DTO
    RestoreDeleted(ctx context.Context, id uuid.UUID) (interface{}, error)
}
```

## Internal Registry Pattern

The central `RecoveryService` uses a registry to dispatch operations correctly without tight coupling.

```go
package service

import (
    "github.com/example/go-api-base/internal/domain"
)

type RecoveryRegistry struct {
    adapters map[string]domain.RecoverableRepository
}

func NewRecoveryRegistry() *RecoveryRegistry {
    return &RecoveryRegistry{
        adapters: make(map[string]domain.RecoverableRepository),
    }
}

func (r *RecoveryRegistry) Register(resourceType string, repo domain.RecoverableRepository) {
    r.adapters[resourceType] = repo
}

func (r *RecoveryRegistry) Get(resourceType string) (domain.RecoverableRepository, bool) {
    adapter, exists := r.adapters[resourceType]
    return adapter, exists
}
```

## DTOs

### Response Payload

The standard list payload will output the generalized `RecoverableItem`.
The target APIs are:
- `GET /api/v1/recovery/:resource_type`
- `POST /api/v1/recovery/:resource_type/:id/restore`

When the API restores an item, it should return a DTO representing the restored object.

```go
// in internal/http/request/recovery.go
type RecoveryRestoreResponse struct {
    ID           uuid.UUID   `json:"id"`
    ResourceType string      `json:"resource_type"`
    RestoredAt   time.Time   `json:"restored_at"`
    RestoredBy   uuid.UUID   `json:"restored_by"`
    Data         interface{} `json:"data"`
}
```

## Security & Scoping

- Repositories implementing `ListDeleted` MUST scope queries to the authenticated user's organization (`organization_id`) if the model is tenant-scoped, extracting the OrgID from `ctx` via the standard middleware.
- Only users with `recovery:view` and `recovery:manage` permissions can hit the endpoints.

## GORM Implementation Detail

A standard repository implementation pattern (e.g., `userRepository`) looks like this:

```go
func (r *userRepository) RestoreDeleted(ctx context.Context, id uuid.UUID) (interface{}, error) {
    var user domain.User
    // Find the record ONLY if it's currently soft deleted
    if err := r.db.WithContext(ctx).Unscoped().Where("id = ? AND deleted_at IS NOT NULL", id).First(&user).Error; err != nil {
        if err == gorm.ErrRecordNotFound {
            return nil, errors.ErrNotFound
        }
        return nil, errors.WrapInternal(err)
    }

    // Restore by clearing the DeletedAt field
    if err := r.db.WithContext(ctx).Unscoped().Model(&user).Update("deleted_at", nil).Error; err != nil {
        // Handle pseudo-Duplicate Key conflicts based on GORM's DB error
        // return errors.ErrConflict
        return nil, errors.WrapInternal(err)
    }

    return user.ToResponse(), nil
}
```