package request

import (
	"encoding/json"
)

// CreateScheduledTaskRequest represents a request to create a scheduled task
type CreateScheduledTaskRequest struct {
	Name           string          `json:"name" validate:"required,max=255"`
	Description    string          `json:"description" validate:"max=1000"`
	TaskType       string          `json:"task_type" validate:"required,max=100"`
	CronExpression string          `json:"cron_expression" validate:"required,max=100"`
	Timezone       string          `json:"timezone" validate:"max=50"`
	Payload        json.RawMessage `json:"payload"`
	IsActive       *bool           `json:"is_active"`
}

// UpdateScheduledTaskRequest represents a request to update a scheduled task
type UpdateScheduledTaskRequest struct {
	Name           *string         `json:"name" validate:"omitempty,max=255"`
	Description    *string         `json:"description" validate:"omitempty,max=1000"`
	TaskType       *string         `json:"task_type" validate:"omitempty,max=100"`
	CronExpression *string         `json:"cron_expression" validate:"omitempty,max=100"`
	Timezone       *string         `json:"timezone" validate:"omitempty,max=50"`
	Payload        json.RawMessage `json:"payload"`
	IsActive       *bool           `json:"is_active"`
}

// ListScheduledTasksQuery represents query parameters for listing scheduled tasks
type ListScheduledTasksQuery struct {
	Page     int `query:"page" validate:"omitempty,min=1"`
	PageSize int `query:"page_size" validate:"omitempty,min=1,max=100"`
}

// TriggerScheduledTaskRequest represents a request to manually trigger a scheduled task
// Empty for now, but extending it if we need specific execution context
type TriggerScheduledTaskRequest struct {
}

// Validate validates the request struct
func (r *CreateScheduledTaskRequest) Validate() error {
	return validate.Struct(r)
}

// Validate validates the request struct
func (r *UpdateScheduledTaskRequest) Validate() error {
	return validate.Struct(r)
}

// Validate validates the request struct and sets defaults
func (q *ListScheduledTasksQuery) Validate() error {
	if err := validate.Struct(q); err != nil {
		return err
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}
	return nil
}

// Validate validates the request struct
func (r *TriggerScheduledTaskRequest) Validate() error {
	return validate.Struct(r)
}
