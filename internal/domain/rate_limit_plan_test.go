package domain

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestRateLimitPlan_TableName(t *testing.T) {
	plan := RateLimitPlan{}
	assert.Equal(t, "rate_limit_plans", plan.TableName())
}

func TestRateLimitPlan_IsSystemProtected(t *testing.T) {
	sysPlan := &RateLimitPlan{IsSystem: true}
	userPlan := &RateLimitPlan{IsSystem: false}

	assert.True(t, sysPlan.IsSystemProtected(), "system plan should be protected")
	assert.False(t, userPlan.IsSystemProtected(), "user plan should not be protected")
}

func TestRateLimitPlan_ToResponse(t *testing.T) {
	plan := &RateLimitPlan{
		ID:                uuid.MustParse("a0000000-0000-0000-0000-000000000001"),
		Name:              "free",
		RequestsPerWindow: 100,
		WindowSeconds:     60,
		IsSystem:          true,
		IsUnlimited:       false,
	}

	resp := plan.ToResponse()

	assert.Equal(t, "a0000000-0000-0000-0000-000000000001", resp.ID)
	assert.Equal(t, "free", resp.Name)
	assert.Equal(t, 100, resp.RequestsPerWindow)
	assert.Equal(t, 60, resp.WindowSeconds)
	assert.True(t, resp.IsSystem)
	assert.False(t, resp.IsUnlimited)
}

func TestRateLimitPlan_ToCachedConfig(t *testing.T) {
	plan := &RateLimitPlan{
		ID:                uuid.New(),
		Name:              "pro",
		RequestsPerWindow: 1000,
		WindowSeconds:     3600,
		IsUnlimited:       false,
	}

	config := plan.ToCachedConfig()

	assert.Equal(t, 1000, config.RequestsPerWindow)
	assert.Equal(t, 3600, config.WindowSeconds)
	assert.False(t, config.IsUnlimited)
}

func TestRateLimitPlan_ToCachedConfig_Unlimited(t *testing.T) {
	plan := &RateLimitPlan{
		ID:                uuid.New(),
		Name:              "enterprise",
		RequestsPerWindow: 0,
		WindowSeconds:     0,
		IsUnlimited:       true,
	}

	config := plan.ToCachedConfig()

	assert.Equal(t, 0, config.RequestsPerWindow)
	assert.Equal(t, 0, config.WindowSeconds)
	assert.True(t, config.IsUnlimited)
}

func TestRateLimitPlanListResponse(t *testing.T) {
	plans := []RateLimitPlanResponse{
		{ID: "1", Name: "free", RequestsPerWindow: 100, WindowSeconds: 60},
		{ID: "2", Name: "pro", RequestsPerWindow: 1000, WindowSeconds: 3600},
	}

	resp := RateLimitPlanListResponse{
		Plans:    plans,
		Total:    2,
		Page:     1,
		PageSize: 20,
	}

	assert.Len(t, resp.Plans, 2)
	assert.Equal(t, int64(2), resp.Total)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, 20, resp.PageSize)
}

func TestUsageResponse_Unlimited(t *testing.T) {
	resp := UsageResponse{
		Plan:      RateLimitPlanResponse{Name: "enterprise", IsUnlimited: true},
		Limit:     "unlimited",
		Remaining: "unlimited",
	}

	assert.Equal(t, "unlimited", resp.Limit)
	assert.Equal(t, "unlimited", resp.Remaining)
}

func TestUsageResponse_Limited(t *testing.T) {
	resp := UsageResponse{
		Plan:      RateLimitPlanResponse{Name: "free", RequestsPerWindow: 100, WindowSeconds: 60},
		Limit:     100,
		Remaining: 80,
	}

	assert.Equal(t, 100, resp.Limit)
	assert.Equal(t, 80, resp.Remaining)
}
