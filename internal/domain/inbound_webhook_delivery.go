package domain

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Delivery status constants
const (
	DeliveryStatusPending    = "pending"
	DeliveryStatusProcessing = "processing"
	DeliveryStatusCompleted  = "completed"
	DeliveryStatusFailed     = "failed"
)

// InboundWebhookDelivery represents an immutable record of a received inbound webhook
type InboundWebhookDelivery struct {
	ID          uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	ConfigID    uuid.UUID      `gorm:"type:uuid;not null" json:"config_id"`
	Provider    string         `gorm:"size:50;not null" json:"provider"`
	EventType   string         `gorm:"size:255;not null" json:"event_type"`
	Payload     datatypes.JSON `gorm:"type:jsonb;not null" json:"payload"`
	Headers     datatypes.JSON `gorm:"type:jsonb;not null" json:"headers"`
	Status      string         `gorm:"size:20;not null;default:'pending'" json:"status"`
	Attempts    int            `gorm:"not null;default:0" json:"attempts"`
	Error       *string        `gorm:"size:512" json:"error,omitempty"`
	NextRetryAt *time.Time     `gorm:"type:timestamptz" json:"next_retry_at,omitempty"`
	ProcessedAt *time.Time     `gorm:"type:timestamptz" json:"processed_at,omitempty"`
	CreatedAt   time.Time      `gorm:"not null;default:now()" json:"created_at"`
}

// TableName returns the table name for InboundWebhookDelivery
func (InboundWebhookDelivery) TableName() string {
	return "inbound_webhook_deliveries"
}

// ToResponse returns API-safe response
func (d *InboundWebhookDelivery) ToResponse() InboundWebhookDeliveryResponse {
	var payload map[string]interface{}
	var headers map[string]string

	if d.Payload != nil {
		_ = d.Payload.Unmarshal(&payload)
	}
	if d.Headers != nil {
		_ = d.Headers.Unmarshal(&headers)
	}

	return InboundWebhookDeliveryResponse{
		ID:          d.ID,
		ConfigID:    d.ConfigID,
		Provider:    d.Provider,
		EventType:   d.EventType,
		Payload:     payload,
		Headers:     headers,
		Status:      d.Status,
		Attempts:    d.Attempts,
		Error:       d.Error,
		NextRetryAt: d.NextRetryAt,
		ProcessedAt: d.ProcessedAt,
		CreatedAt:   d.CreatedAt,
	}
}

// CanRetry returns true if delivery has remaining retry attempts
func (d *InboundWebhookDelivery) CanRetry(maxAttempts int) bool {
	return d.Attempts < maxAttempts
}

// GetBackoffDuration returns exponential backoff duration for current attempt
// 1min -> 5min -> 30min
func (d *InboundWebhookDelivery) GetBackoffDuration() time.Duration {
	switch d.Attempts {
	case 0:
		return 1 * time.Minute
	case 1:
		return 5 * time.Minute
	default:
		return 30 * time.Minute
	}
}

// InboundWebhookDeliveryResponse is the API response for delivery
type InboundWebhookDeliveryResponse struct {
	ID          uuid.UUID              `json:"id"`
	ConfigID    uuid.UUID              `json:"config_id"`
	Provider    string                 `json:"provider"`
	EventType   string                 `json:"event_type"`
	Payload     map[string]interface{} `json:"payload,omitempty"`
	Headers     map[string]string      `json:"headers,omitempty"`
	Status      string                 `json:"status"`
	Attempts    int                    `json:"attempts"`
	Error       *string                `json:"error,omitempty"`
	NextRetryAt *time.Time             `json:"next_retry_at,omitempty"`
	ProcessedAt *time.Time             `json:"processed_at,omitempty"`
	CreatedAt   time.Time              `json:"created_at"`
}

// ListInboundWebhookDeliveriesQuery is the query DTO for listing deliveries
type ListInboundWebhookDeliveriesQuery struct {
	ConfigID  uuid.UUID `query:"config_id" validate:"required"`
	Status    *string   `query:"status" validate:"omitempty,oneof=pending processing completed failed"`
	Page      *int      `query:"page" validate:"omitempty,min=1"`
	PageSize  *int      `query:"page_size" validate:"omitempty,min=1,max=100"`
}
