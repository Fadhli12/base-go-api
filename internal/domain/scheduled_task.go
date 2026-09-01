package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ScheduledTask defines a recurring automated job schedule.
type ScheduledTask struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	OrganizationID *uuid.UUID      `gorm:"type:uuid;index;null"`
	Name           string          `gorm:"type:varchar(255);not null"`
	Description    string          `gorm:"type:text"`
	TaskType       string          `gorm:"type:varchar(100);not null;index"`
	CronExpression string          `gorm:"type:varchar(100);not null"`
	Timezone       string          `gorm:"type:varchar(50);not null;default:'UTC'"`
	Payload        json.RawMessage `gorm:"type:jsonb"`
	IsActive       bool            `gorm:"not null;default:true;index"`
	LastRunAt      *time.Time
	NextRunAt      *time.Time `gorm:"index"`
	LastStatus     string     `gorm:"type:varchar(50)"`
	LastError      string     `gorm:"type:text"`

	CreatedBy uuid.UUID `gorm:"type:uuid;not null"`
	UpdatedBy uuid.UUID `gorm:"type:uuid;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName returns the table name explicitly.
func (ScheduledTask) TableName() string {
	return "scheduled_tasks"
}

// DTOs for ScheduledTask

// ScheduledTaskResponse represents the task in responses.
type ScheduledTaskResponse struct {
	ID             string          `json:"id"`
	OrganizationID *string         `json:"organization_id,omitempty"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	TaskType       string          `json:"task_type"`
	CronExpression string          `json:"cron_expression"`
	Timezone       string          `json:"timezone"`
	Payload        json.RawMessage `json:"payload,omitempty"`
	IsActive       bool            `json:"is_active"`
	LastRunAt      *time.Time      `json:"last_run_at,omitempty"`
	NextRunAt      *time.Time      `json:"next_run_at,omitempty"`
	LastStatus     string          `json:"last_status,omitempty"`
	LastError      string          `json:"last_error,omitempty"`
	CreatedBy      string          `json:"created_by"`
	UpdatedBy      string          `json:"updated_by"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// ListScheduledTasksResponse is the paginated response wrapper.
type ListScheduledTasksResponse struct {
	Items      []ScheduledTaskResponse `json:"items"`
	Total      int64                   `json:"total"`
	Page       int                     `json:"page"`
	PageSize   int                     `json:"page_size"`
	TotalPages int                     `json:"total_pages"`
}

// ToResponse converts a ScheduledTask to a ScheduledTaskResponse.
func (t *ScheduledTask) ToResponse() ScheduledTaskResponse {
	var orgIDStr *string
	if t.OrganizationID != nil {
		id := t.OrganizationID.String()
		orgIDStr = &id
	}

	return ScheduledTaskResponse{
		ID:             t.ID.String(),
		OrganizationID: orgIDStr,
		Name:           t.Name,
		Description:    t.Description,
		TaskType:       t.TaskType,
		CronExpression: t.CronExpression,
		Timezone:       t.Timezone,
		Payload:        t.Payload,
		IsActive:       t.IsActive,
		LastRunAt:      t.LastRunAt,
		NextRunAt:      t.NextRunAt,
		LastStatus:     t.LastStatus,
		LastError:      t.LastError,
		CreatedBy:      t.CreatedBy.String(),
		UpdatedBy:      t.UpdatedBy.String(),
		CreatedAt:      t.CreatedAt,
		UpdatedAt:      t.UpdatedAt,
	}
}
