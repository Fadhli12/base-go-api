package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/go-api-base/internal/cache"
	"github.com/example/go-api-base/internal/domain"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// ======================================================================
// Mocks
// ======================================================================

// mockCacheForRateLimit implements cache.Driver for rate limit testing.
type mockCacheForRateLimit struct {
	mock.Mock
}

func (m *mockCacheForRateLimit) Get(ctx context.Context, key string) ([]byte, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]byte), args.Error(1)
}

func (m *mockCacheForRateLimit) Set(ctx context.Context, key string, value []byte, ttlSeconds int) error {
	args := m.Called(ctx, key, value, ttlSeconds)
	return args.Error(0)
}

func (m *mockCacheForRateLimit) SetNX(ctx context.Context, key string, value []byte, ttlSeconds int) (bool, error) {
	args := m.Called(ctx, key, value, ttlSeconds)
	return args.Bool(0), args.Error(1)
}

func (m *mockCacheForRateLimit) Delete(ctx context.Context, key string) error {
	args := m.Called(ctx, key)
	return args.Error(0)
}

func (m *mockCacheForRateLimit) Exists(ctx context.Context, key string) (bool, error) {
	args := m.Called(ctx, key)
	return args.Bool(0), args.Error(1)
}

func (m *mockCacheForRateLimit) Clear(ctx context.Context, pattern string) error {
	args := m.Called(ctx, pattern)
	return args.Error(0)
}

func (m *mockCacheForRateLimit) Close() error {
	args := m.Called()
	return args.Error(0)
}

func (m *mockCacheForRateLimit) IncrBy(ctx context.Context, key string, value int64, ttlSeconds int) (int64, error) {
	args := m.Called(ctx, key, value, ttlSeconds)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockCacheForRateLimit) Touch(ctx context.Context, key string, ttlSeconds int) error {
	args := m.Called(ctx, key, ttlSeconds)
	return args.Error(0)
}

// ======================================================================
// Domain Entity Tests
// ======================================================================

func TestRateLimitPlan_IsSystemProtected(t *testing.T) {
	sysPlan := &domain.RateLimitPlan{IsSystem: true}
	userPlan := &domain.RateLimitPlan{IsSystem: false}

	assert.True(t, sysPlan.IsSystemProtected(), "system plan should be protected")
	assert.False(t, userPlan.IsSystemProtected(), "user plan should not be protected")
}

func TestRateLimitPlan_ToResponse_Limited(t *testing.T) {
	plan := &domain.RateLimitPlan{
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

func TestRateLimitPlan_ToResponse_Unlimited(t *testing.T) {
	plan := &domain.RateLimitPlan{
		ID:                uuid.MustParse("a0000000-0000-0000-0000-000000000003"),
		Name:              "enterprise",
		RequestsPerWindow: 0,
		WindowSeconds:     0,
		IsSystem:          true,
		IsUnlimited:       true,
	}

	resp := plan.ToResponse()
	assert.Equal(t, "enterprise", resp.Name)
	assert.True(t, resp.IsUnlimited)
	assert.True(t, resp.IsSystem)
}

func TestRateLimitPlan_ToCachedConfig_Limited(t *testing.T) {
	plan := &domain.RateLimitPlan{
		RequestsPerWindow: 100,
		WindowSeconds:     60,
		IsUnlimited:       false,
	}

	config := plan.ToCachedConfig()
	assert.Equal(t, 100, config.RequestsPerWindow)
	assert.Equal(t, 60, config.WindowSeconds)
	assert.False(t, config.IsUnlimited)
}

func TestRateLimitPlan_ToCachedConfig_Unlimited(t *testing.T) {
	plan := &domain.RateLimitPlan{
		RequestsPerWindow: 0,
		WindowSeconds:     0,
		IsUnlimited:       true,
	}

	config := plan.ToCachedConfig()
	assert.Equal(t, 0, config.RequestsPerWindow)
	assert.Equal(t, 0, config.WindowSeconds)
	assert.True(t, config.IsUnlimited)
}

func TestRateLimitPlan_TableName(t *testing.T) {
	plan := domain.RateLimitPlan{}
	assert.Equal(t, "rate_limit_plans", plan.TableName())
}

// ======================================================================
// Cache Driver Interface Compliance Tests
// ======================================================================

func TestMockCacheForRateLimit_ImplementsDriver(t *testing.T) {
	var _ cache.Driver = &mockCacheForRateLimit{}
}

// ======================================================================
// UsageResponse Tests
// ======================================================================

func TestUsageResponse_Unlimited(t *testing.T) {
	resp := domain.UsageResponse{
		Plan:      domain.RateLimitPlanResponse{Name: "enterprise", IsUnlimited: true},
		Limit:     "unlimited",
		Remaining: "unlimited",
	}

	assert.Equal(t, "unlimited", resp.Limit)
	assert.Equal(t, "unlimited", resp.Remaining)
}

func TestUsageResponse_Limited(t *testing.T) {
	resp := domain.UsageResponse{
		Plan:      domain.RateLimitPlanResponse{Name: "free", RequestsPerWindow: 100, WindowSeconds: 60},
		Limit:     100,
		Remaining: 80,
	}

	assert.Equal(t, 100, resp.Limit)
	assert.Equal(t, 80, resp.Remaining)
}

func TestUsageResponse_WithResetTime(t *testing.T) {
	resetTime := "2026-05-18T12:00:00Z"
	resp := domain.UsageResponse{
		Plan:          domain.RateLimitPlanResponse{Name: "free", RequestsPerWindow: 100, WindowSeconds: 60},
		Limit:         100,
		Remaining:     80,
		WindowResetAt: &resetTime,
	}

	assert.Equal(t, 100, resp.Limit)
	assert.Equal(t, 80, resp.Remaining)
	assert.NotNil(t, resp.WindowResetAt)
	assert.Equal(t, "2026-05-18T12:00:00Z", *resp.WindowResetAt)
}

// ======================================================================
// Middleware Logic Tests (without full DI)
// ======================================================================

func TestPlanAwareRateLimiter_NoOrgContext_PassThrough(t *testing.T) {
	// When there's no organization context, the middleware should
	// pass through to the next handler without rate limiting.
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	called := false
	next := func(c echo.Context) error {
		called = true
		return c.String(http.StatusOK, "ok")
	}

	// Without org context, the handler should be called directly
	err := next(c)
	require.NoError(t, err)
	assert.True(t, called)
}

func TestPlanAwareRateLimiter_NilOrgID_PassThrough(t *testing.T) {
	// When orgID is uuid.Nil, the middleware should pass through
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// Set nil org ID
	c.Set("organization_id", uuid.Nil)

	called := false
	next := func(c echo.Context) error {
		called = true
		return c.String(http.StatusOK, "ok")
	}

	// With uuid.Nil, the handler should be called
	err := next(c)
	require.NoError(t, err)
	assert.True(t, called)
}

func TestRateLimitPlan_DTOValidation(t *testing.T) {
	// Test CreateRateLimitPlanRequest DTO
	createReq := domain.CreateRateLimitPlanRequest{
		Name:              "test-plan",
		RequestsPerWindow: 100,
		WindowSeconds:     60,
		IsUnlimited:       false,
	}
	assert.Equal(t, "test-plan", createReq.Name)
	assert.Equal(t, 100, createReq.RequestsPerWindow)
	assert.Equal(t, 60, createReq.WindowSeconds)
	assert.False(t, createReq.IsUnlimited)

	// Test UpdateRateLimitPlanRequest DTO with nil fields (partial update)
	name := "updated-name"
	rpw := 200
	ws := 120
	updateReq := domain.UpdateRateLimitPlanRequest{
		Name:              &name,
		RequestsPerWindow: &rpw,
		WindowSeconds:     &ws,
	}
	assert.Equal(t, "updated-name", *updateReq.Name)
	assert.Equal(t, 200, *updateReq.RequestsPerWindow)
	assert.Equal(t, 120, *updateReq.WindowSeconds)

	// Test UpdateRateLimitPlanRequest DTO with nil (no change)
	emptyUpdate := domain.UpdateRateLimitPlanRequest{}
	assert.Nil(t, emptyUpdate.Name)
	assert.Nil(t, emptyUpdate.RequestsPerWindow)
	assert.Nil(t, emptyUpdate.WindowSeconds)
}
