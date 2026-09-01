package domain

import (
	"time"

	"github.com/google/uuid"
)

// GDPR export status constants (extending existing ExportQueued/ExportProcessing/ExportCompleted/ExportFailed).
const (
	ExportCancelled = "cancelled" // New status for GDPR user cancellation
)

// GDPR export event types (separate from existing export.* events).
const (
	EventDataExportRequested = "data_export.requested"
	EventDataExportCompleted = "data_export.completed"
	EventDataExportFailed    = "data_export.failed"
	EventDataExportCancelled = "data_export.cancelled"
)

// GDPR entity types for structured JSON export.
var GDPRExportEntityTypes = []string{
	EntityTypeUser,
	"invoices",
	"comments",
	"media",
	"activities",
	"notifications",
	"settings",
	"tags",
}

// DataExportRequestDTO represents a request to create a GDPR data export.
type DataExportRequestDTO struct {
	// No fields — export type is implicit (GDPR structured JSON, all entity types).
	// The user_id and org_id are extracted from JWT/context.
}

// DataExportRequestResponse is the API response for a GDPR data export request.
type DataExportRequestResponse struct {
	ID            string    `json:"id"`
	Status        string    `json:"status"`
	EntityTypes   []string  `json:"entity_types"`
	Format        string    `json:"format"`
	CreatedBy     string    `json:"created_by"`
	FileExpiresAt *string   `json:"file_expires_at,omitempty"`
	RecordCount   *int      `json:"record_count,omitempty"`
	ErrorMessage  *string   `json:"error_message,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// DataExportListResponse is the paginated API response for listing GDPR exports.
type DataExportListResponse struct {
	Data       []DataExportRequestResponse `json:"data"`
	Total      int64                       `json:"total"`
	Page       int                         `json:"page"`
	PageSize   int                         `json:"page_size"`
	TotalPages int                         `json:"total_pages"`
}

// DataExportEvent represents a GDPR data export event for EventBus publishing.
type DataExportEvent struct {
	Type        string     `json:"type"`
	ExportID    uuid.UUID  `json:"export_id"`
	UserID      uuid.UUID  `json:"user_id"`
	OrgID       *uuid.UUID `json:"org_id,omitempty"`
	EntityTypes []string   `json:"entity_types"`
	Timestamp   time.Time  `json:"timestamp"`
}

// ToWebhookEvent converts a DataExportEvent to a WebhookEvent for EventBus compatibility.
func (e *DataExportEvent) ToWebhookEvent() WebhookEvent {
	return WebhookEvent{
		Type:    e.Type,
		Payload: e,
		OrgID:   e.OrgID,
	}
}

// NewDataExportRequestResponse creates a DataExportRequestResponse from an ExportJob.
func NewDataExportRequestResponse(job *ExportJob) DataExportRequestResponse {
	resp := DataExportRequestResponse{
		ID:          job.ID.String(),
		Status:      job.Status,
		EntityTypes: job.EntityTypes,
		Format:      job.Format,
		CreatedBy:   job.CreatedBy.String(),
		CreatedAt:   job.CreatedAt,
		UpdatedAt:   job.UpdatedAt,
	}
	if job.FileExpiresAt != nil {
		expiresAt := job.FileExpiresAt.Format(time.RFC3339)
		resp.FileExpiresAt = &expiresAt
	}
	if job.RecordCount != nil {
		resp.RecordCount = job.RecordCount
	}
	if job.ErrorMessage != nil {
		resp.ErrorMessage = job.ErrorMessage
	}
	return resp
}
