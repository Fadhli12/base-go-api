// Package domain provides domain entities and DTOs for the rate limit plan feature.
package domain

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Rate limit plan event constants for EventBus integration.
const (
	EventRateLimitPlanCreated  = "rate_limit_plan.created"
	EventRateLimitPlanUpdated  = "rate_limit_plan.updated"
	EventRateLimitPlanDeleted  = "rate_limit_plan.deleted"
	EventRateLimitPlanAssigned = "rate_limit_plan.assigned"
)

// RateLimitPlan represents a per-plan rate limiting configuration.
// Organizations are assigned a rate limit plan that determines their API quota.
type RateLimitPlan struct {
	ID                uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name              string         `gorm:"size:100;not null;uniqueIndex:idx_rate_limit_plans_name_where_deleted_at_null" json:"name"`
	RequestsPerWindow int            `gorm:"not null;check:requests_per_window > 0 OR is_unlimited = true" json:"requests_per_window"`
	WindowSeconds     int            `gorm:"not null;check:window_seconds > 0 OR is_unlimited = true" json:"window_seconds"`
	IsSystem          bool           `gorm:"not null;default:false" json:"is_system"`
	IsUnlimited       bool           `gorm:"not null;default:false" json:"is_unlimited"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName returns the table name for RateLimitPlan.
func (RateLimitPlan) TableName() string {
	return "rate_limit_plans"
}

// IsSystemProtected returns true if the plan is a system plan and cannot be deleted.
func (r *RateLimitPlan) IsSystemProtected() bool {
	return r.IsSystem
}

// ToResponse converts RateLimitPlan to RateLimitPlanResponse.
func (r *RateLimitPlan) ToResponse() RateLimitPlanResponse {
	return RateLimitPlanResponse{
		ID:                r.ID.String(),
		Name:              r.Name,
		RequestsPerWindow: r.RequestsPerWindow,
		WindowSeconds:     r.WindowSeconds,
		IsSystem:          r.IsSystem,
		IsUnlimited:       r.IsUnlimited,
		CreatedAt:         r.CreatedAt.Format(time.RFC3339),
		UpdatedAt:         r.UpdatedAt.Format(time.RFC3339),
	}
}

// ToCachedConfig converts RateLimitPlan to RateLimitPlanCachedConfig for Redis caching.
func (r *RateLimitPlan) ToCachedConfig() RateLimitPlanCachedConfig {
	return RateLimitPlanCachedConfig{
		RequestsPerWindow: r.RequestsPerWindow,
		WindowSeconds:     r.WindowSeconds,
		IsUnlimited:       r.IsUnlimited,
	}
}

// RateLimitPlanResponse is the DTO for returning rate limit plans in API responses.
type RateLimitPlanResponse struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	RequestsPerWindow int    `json:"requests_per_window"`
	WindowSeconds     int    `json:"window_seconds"`
	IsSystem          bool   `json:"is_system"`
	IsUnlimited       bool   `json:"is_unlimited"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

// RateLimitPlanListResponse is the paginated response for listing rate limit plans.
type RateLimitPlanListResponse struct {
	Plans    []RateLimitPlanResponse `json:"data"`
	Total    int64                   `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
}

// UsageResponse represents a user's current rate limit usage and remaining quota.
type UsageResponse struct {
	Plan          RateLimitPlanResponse `json:"plan"`
	Limit         interface{}           `json:"limit"`           // int or "unlimited"
	Remaining     interface{}           `json:"remaining"`       // int or "unlimited"
	WindowResetAt *string               `json:"window_reset_at"` // RFC3339 or null
}

// CreateRateLimitPlanRequest is the DTO for creating a new rate limit plan.
type CreateRateLimitPlanRequest struct {
	Name              string `json:"name" validate:"required,min=1,max=100"`
	RequestsPerWindow int    `json:"requests_per_window" validate:"required,min=1"`
	WindowSeconds     int    `json:"window_seconds" validate:"required,min=1"`
	IsUnlimited       bool   `json:"is_unlimited"`
}

// UpdateRateLimitPlanRequest is the DTO for updating a rate limit plan.
// All fields are pointers to support partial updates.
type UpdateRateLimitPlanRequest struct {
	Name              *string `json:"name,omitempty" validate:"omitempty,min=1,max=100"`
	RequestsPerWindow *int    `json:"requests_per_window,omitempty" validate:"omitempty,min=1"`
	WindowSeconds     *int    `json:"window_seconds,omitempty" validate:"omitempty,min=1"`
	IsUnlimited       *bool   `json:"is_unlimited,omitempty"`
}

// RateLimitPlanCachedConfig is the DTO for caching rate limit plan config in Redis.
// Only includes fields needed for rate limit enforcement.
type RateLimitPlanCachedConfig struct {
	RequestsPerWindow int  `json:"requests_per_window"`
	WindowSeconds     int  `json:"window_seconds"`
	IsUnlimited       bool `json:"is_unlimited"`
}
