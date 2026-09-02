package request

import (
	"errors"

	"github.com/google/uuid"
)

// ListDeletedRequest represents parameters for listing deleted resources
type ListDeletedRequest struct {
	ResourceType string `param:"resource_type" validate:"required"`
	Limit        int    `query:"limit" validate:"omitempty,min=1,max=100"`
	Offset       int    `query:"offset" validate:"omitempty,min=0"`
}

// SetDefaults sets default values for pagination
func (r *ListDeletedRequest) SetDefaults() {
	if r.Limit <= 0 {
		r.Limit = 20
	}
	if r.Limit > 100 {
		r.Limit = 100
	}
	if r.Offset < 0 {
		r.Offset = 0
	}
}

// Validate validates the request fields
func (r *ListDeletedRequest) Validate() error {
	if r.ResourceType == "" {
		return errors.New("resource_type is required")
	}
	return nil
}

// RestoreDeletedRequest represents parameters for restoring a deleted resource
type RestoreDeletedRequest struct {
	ResourceType string `param:"resource_type" validate:"required"`
	ID           string `param:"id" validate:"required,uuid"`
}

// Validate validates the request fields
func (r *RestoreDeletedRequest) Validate() error {
	if r.ResourceType == "" {
		return errors.New("resource_type is required")
	}
	if r.ID == "" {
		return errors.New("id is required")
	}
	if _, err := uuid.Parse(r.ID); err != nil {
		return errors.New("id must be a valid UUID")
	}
	return nil
}
