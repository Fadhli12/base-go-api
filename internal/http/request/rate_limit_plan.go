package request

import "github.com/go-playground/validator/v10"

// CreateRateLimitPlanRequest represents the request body for creating a rate limit plan.
type CreateRateLimitPlanRequest struct {
	Name              string `json:"name" validate:"required,min=1,max=100,rate_limit_plan_name"`
	RequestsPerWindow int    `json:"requests_per_window" validate:"min=0"`
	WindowSeconds     int    `json:"window_seconds" validate:"min=0"`
	IsUnlimited       bool   `json:"is_unlimited"`
}

// UpdateRateLimitPlanRequest represents the request body for updating a rate limit plan.
// All fields are pointers to support partial updates.
type UpdateRateLimitPlanRequest struct {
	Name              *string `json:"name,omitempty" validate:"omitempty,min=1,max=100,rate_limit_plan_name"`
	RequestsPerWindow *int    `json:"requests_per_window,omitempty" validate:"omitempty,min=1"`
	WindowSeconds     *int    `json:"window_seconds,omitempty" validate:"omitempty,min=1"`
	IsUnlimited       *bool   `json:"is_unlimited,omitempty"`
}

// ListRateLimitPlansQuery represents query parameters for listing rate limit plans.
type ListRateLimitPlansQuery struct {
	Page     int `query:"page" validate:"min=1"`
	PageSize int `query:"page_size" validate:"min=1,max=100"`
}

// Validate validates the CreateRateLimitPlanRequest.
func (r *CreateRateLimitPlanRequest) Validate() error {
	return validate.Struct(r)
}

// Validate validates the UpdateRateLimitPlanRequest.
func (r *UpdateRateLimitPlanRequest) Validate() error {
	return validate.Struct(r)
}

// Validate validates and applies defaults to ListRateLimitPlansQuery.
func (q *ListRateLimitPlansQuery) Validate() error {
	if err := validate.Struct(q); err != nil {
		return err
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}
	if q.PageSize > 100 {
		q.PageSize = 100
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	return nil
}

// GetOffset calculates the offset from page and page size.
func (q *ListRateLimitPlansQuery) GetOffset() int {
	return (q.Page - 1) * q.PageSize
}

// init registers the rate_limit_plan_name custom validator.
func init() {
	validate.RegisterValidation("rate_limit_plan_name", func(fl validator.FieldLevel) bool {
		name := fl.Field().String()
		if len(name) < 1 || len(name) > 100 {
			return false
		}
		for _, c := range name {
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
				return false
			}
		}
		return true
	})
}
