package domain

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Bulk Operation Statuses
const (
	BulkStatusPending    = "pending"
	BulkStatusProcessing = "processing"
	BulkStatusCompleted  = "completed"
	BulkStatusFailed     = "failed"
	BulkStatusCancelled  = "cancelled"
)

// BulkOperation represents a bulk processing job in the system
type BulkOperation struct {
	ID             uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	OrganizationID *uuid.UUID     `gorm:"type:uuid;index" json:"organization_id,omitempty"`
	StartedBy      uuid.UUID      `gorm:"type:uuid;not null;index" json:"started_by"`
	ResourceType   string         `gorm:"size:255;not null" json:"resource_type"`
	Action         string         `gorm:"size:255;not null" json:"action"`
	Status         string         `gorm:"size:50;not null;default:'pending';index" json:"status"`
	TotalItems     int            `gorm:"not null;default:0" json:"total_items"`
	ProcessedItems int            `gorm:"not null;default:0" json:"processed_items"`
	FailedItems    int            `gorm:"not null;default:0" json:"failed_items"`
	Errors         datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'" json:"errors"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}

func (BulkOperation) TableName() string {
	return "bulk_operations"
}

// BulkItemResult represents a single item's outcome in a bulk operation
type BulkItemResult struct {
	Index    int    `json:"index"`
	TargetID string `json:"target_id,omitempty"`
	Error    string `json:"error,omitempty"`
}

// BulkOperationResponse is the DTO for responding to clients
type BulkOperationResponse struct {
	ID             uuid.UUID        `json:"id"`
	OrganizationID *uuid.UUID       `json:"organization_id,omitempty"`
	StartedBy      uuid.UUID        `json:"started_by"`
	ResourceType   string           `json:"resource_type"`
	Action         string           `json:"action"`
	Status         string           `json:"status"`
	TotalItems     int              `json:"total_items"`
	ProcessedItems int              `json:"processed_items"`
	FailedItems    int              `json:"failed_items"`
	Errors         []BulkItemResult `json:"errors"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

// BulkOperationCreateRequest is the initial DTO payload to create the bulk operation
type BulkOperationCreateRequest struct {
	ResourceType string      `json:"resource_type" validate:"required"`
	Action       string      `json:"action" validate:"required"`
	Payload      interface{} `json:"payload" validate:"required"`
}
