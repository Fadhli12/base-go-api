# Data Model: Bulk Operations

This document defines the data model mapped to the requirements for asynchronous bulk operations. To optimize querying and provide a robust UI experience, we explicitly model the bulk operations in the database rather than solely relying on the underlying job runner structure (e.g. Asynq / River / background queue).

## Entities

### `bulk_operations` Table

This table serves as the primary artifact for tracking a user's bulk operation. Due to the limit of `BULK_MAX_BATCH_SIZE` (default 100), rather than creating a separate table for item results, we use a `jsonb` column to store item-level granularity (including errors and success data).

| Column | Type | Constraints | Description |
|--------|------|-------------|-------------|
| `id` | UUID | Primary Key, Default: `gen_random_uuid()` | Unique identifier for the bulk operation |
| `organization_id` | UUID | Index, Nullable | Tenant identification (null for global operations) |
| `user_id` | UUID | Index, Not Null | The user who initiated the bulk operation |
| `resource_type` | VARCHAR(255) | Not Null | Target entity (e.g., `invoices`, `media`) |
| `operation_type` | VARCHAR(50) | Not Null | Type of operation (`create`, `update`, `delete`) |
| `status` | VARCHAR(50) | Not Null, Default: `pending` | Lifecycle: `pending`, `processing`, `completed`, `failed`, `cancelled` |
| `total_items` | INT | Not Null | Number of items in the bulk request |
| `processed_items`| INT | Not Null, Default: 0 | Number of items processed so far |
| `failed_items` | INT | Not Null, Default: 0 | Number of items that failed processing |
| `errors` | JSONB | Nullable | Detailed item execution results (e.g. `[{"item_index": 0, "status": "failed", "error_message": "invalid format"}]`) |
| `job_id` | VARCHAR(255) | Nullable | Reference tracking ID to the underlying background worker job |
| `created_at` | TIMESTAMPTZ | Not Null | Submission time |
| `updated_at` | TIMESTAMPTZ | Not Null | Last update |
| `started_at` | TIMESTAMPTZ | Nullable | Background processing start time |
| `completed_at` | TIMESTAMPTZ | Nullable | Completion or cancellation time |
| `deleted_at` | TIMESTAMPTZ | Index, Nullable | Soft delete (GORM standard) |

---

## GORM Definition

```go
package domain

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// BulkOperationStatus defines the allowed lifecycle states.
const (
	BulkStatusPending    = "pending"
	BulkStatusProcessing = "processing"
	BulkStatusCompleted  = "completed"
	BulkStatusFailed     = "failed"
	BulkStatusCancelled  = "cancelled"
)

// BulkOperationType defines the action being applied.
const (
	BulkOpCreate = "create"
	BulkOpUpdate = "update"
	BulkOpDelete = "delete"
)

// BulkItemResult models structured results stored inside the Errors/Results JSONB array.
type BulkItemResult struct {
	ItemIndex    int                    `json:"item_index"`
	ResourceID   string                 `json:"resource_id,omitempty"`
	Status       string                 `json:"status"` // succeeded, failed, skipped
	ErrorCode    string                 `json:"error_code,omitempty"`
	ErrorMessage string                 `json:"error_message,omitempty"`
	Data         map[string]interface{} `json:"data,omitempty"`
}

// BulkOperation tracks an asynchronous batch job for API entities.
type BulkOperation struct {
	ID             uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	OrganizationID *uuid.UUID     `gorm:"type:uuid;index"`
	UserID         uuid.UUID      `gorm:"type:uuid;index;not null"`
	ResourceType   string         `gorm:"type:varchar(255);not null"`
	OperationType  string         `gorm:"type:varchar(50);not null"`
	Status         string         `gorm:"type:varchar(50);not null;default:'pending'"`
	TotalItems     int            `gorm:"not null"`
	ProcessedItems int            `gorm:"not null;default:0"`
	FailedItems    int            `gorm:"not null;default:0"`
	JobID          *string        `gorm:"type:varchar(255)"` // Link to background job framework
	Errors         datatypes.JSON `gorm:"type:jsonb"`        // Contains serialized []BulkItemResult

	CreatedAt   time.Time
	UpdatedAt   time.Time
	StartedAt   *time.Time
	CompletedAt *time.Time
	DeletedAt   gorm.DeletedAt `gorm:"index"`
}

// TableName overrides the default table name for BulkOperation
func (BulkOperation) TableName() string {
	return "bulk_operations"
}
```
