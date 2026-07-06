package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// InboundWebhookConfig represents configuration for an inbound webhook endpoint
type InboundWebhookConfig struct {
	ID              uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	OrganizationID  *uuid.UUID     `gorm:"type:uuid" json:"organization_id,omitempty"`
	Name            string         `gorm:"size:255;not null" json:"name"`
	Provider        string         `gorm:"size:50;not null" json:"provider"`
	Secret          string         `gorm:"size:255;not null" json:"-"` // Never serialized
	PreviousSecret  string         `gorm:"size:255" json:"-"`
	SecretRotatedAt *time.Time     `gorm:"type:timestamptz" json:"-"`
	SignatureHeader *string        `gorm:"size:100" json:"signature_header,omitempty"`
	Events          datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'::jsonb" json:"events"`
	Active          bool           `gorm:"not null;default:true" json:"active"`
	EndpointPath    string         `gorm:"size:100;not null;unique" json:"endpoint_path"`
	CreatedAt       time.Time      `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt       time.Time      `gorm:"not null;default:now()" json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName returns the table name for InboundWebhookConfig
func (InboundWebhookConfig) TableName() string {
	return "inbound_webhook_configs"
}

// IsActiveAndNotDeleted returns true only if config is active and not soft-deleted
func (c *InboundWebhookConfig) IsActiveAndNotDeleted() bool {
	return c.Active && !c.DeletedAt.Valid
}

// ToResponse returns API-safe response (excludes secrets)
func (c *InboundWebhookConfig) ToResponse() InboundWebhookConfigResponse {
	var events []string
	if len(c.Events) > 0 {
		_ = json.Unmarshal(c.Events, &events)
	}
	if events == nil {
		events = []string{}
	}

	return InboundWebhookConfigResponse{
		ID:              c.ID,
		OrganizationID:  c.OrganizationID,
		Name:            c.Name,
		Provider:        c.Provider,
		EndpointPath:    c.EndpointPath,
		SignatureHeader: c.SignatureHeader,
		Events:          events,
		Active:          c.Active,
		CreatedAt:       c.CreatedAt,
		UpdatedAt:       c.UpdatedAt,
	}
}

// ToCreateResponse includes the generated secret (only on create/rotate)
func (c *InboundWebhookConfig) ToCreateResponse() InboundWebhookConfigCreateResponse {
	var events []string
	if len(c.Events) > 0 {
		_ = json.Unmarshal(c.Events, &events)
	}
	if events == nil {
		events = []string{}
	}

	return InboundWebhookConfigCreateResponse{
		ID:              c.ID,
		OrganizationID:  c.OrganizationID,
		Name:            c.Name,
		Provider:        c.Provider,
		Secret:          c.Secret,
		EndpointPath:    c.EndpointPath,
		SignatureHeader: c.SignatureHeader,
		Events:          events,
		Active:          c.Active,
		CreatedAt:       c.CreatedAt,
		UpdatedAt:       c.UpdatedAt,
	}
}

// InboundWebhookConfigResponse is the API response for config (excludes secret)
type InboundWebhookConfigResponse struct {
	ID              uuid.UUID  `json:"id"`
	OrganizationID  *uuid.UUID `json:"organization_id,omitempty"`
	Name            string     `json:"name"`
	Provider        string     `json:"provider"`
	EndpointPath    string     `json:"endpoint_path"`
	SignatureHeader *string    `json:"signature_header,omitempty"`
	Events          []string   `json:"events"`
	Active          bool       `json:"active"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// InboundWebhookConfigCreateResponse includes secret (only on create/rotate)
type InboundWebhookConfigCreateResponse struct {
	ID              uuid.UUID  `json:"id"`
	OrganizationID  *uuid.UUID `json:"organization_id,omitempty"`
	Name            string     `json:"name"`
	Provider        string     `json:"provider"`
	Secret          string     `json:"secret"`
	EndpointPath    string     `json:"endpoint_path"`
	SignatureHeader *string    `json:"signature_header,omitempty"`
	Events          []string   `json:"events"`
	Active          bool       `json:"active"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// CreateInboundWebhookConfigDTO is the DTO for creating a config
type CreateInboundWebhookConfigDTO struct {
	Name            string     `json:"name" validate:"required,min=1,max=255"`
	OrganizationID  *uuid.UUID `json:"organization_id,omitempty"`
	Provider        string     `json:"provider" validate:"required,oneof=stripe github slack custom"`
	Events          []string   `json:"events"`
	Active          *bool      `json:"active,omitempty"`
	SignatureHeader *string    `json:"signature_header,omitempty"`
}

// UpdateInboundWebhookConfigDTO is the DTO for updating a config
type UpdateInboundWebhookConfigDTO struct {
	Name            *string    `json:"name,omitempty" validate:"omitempty,min=1,max=255"`
	Events          *[]string  `json:"events,omitempty"`
	Active          *bool      `json:"active,omitempty"`
	SignatureHeader *string    `json:"signature_header,omitempty"`
}
