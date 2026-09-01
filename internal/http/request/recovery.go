package request

// ListDeletedRequest represents parameters for listing deleted resources
type ListDeletedRequest struct {
	ResourceType string `param:"resource_type" validate:"required"`
	Limit        int    `query:"limit" validate:"omitempty,min=1,max=100"`
	Offset       int    `query:"offset" validate:"omitempty,min=0"`
}

// SetDefaults sets default values for pagination
func (r *ListDeletedRequest) SetDefaults() {
	if r.Limit == 0 {
		r.Limit = 20
	}
	if r.Limit > 100 {
		r.Limit = 100
	}
}

// RestoreDeletedRequest represents parameters for restoring a deleted resource
type RestoreDeletedRequest struct {
	ResourceType string `param:"resource_type" validate:"required"`
	ID           string `param:"id" validate:"required,uuid"`
}
