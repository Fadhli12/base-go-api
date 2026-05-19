package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/example/go-api-base/internal/cache"
	"github.com/example/go-api-base/internal/service"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// PlanAwareRateLimiter provides per-organization rate limiting based on rate limit plans.
// It replaces the flat global rate limiter for authenticated routes with dynamic,
// plan-based limits. Fail-open on all cache/Redis errors.
type PlanAwareRateLimiter struct {
	planService *service.RateLimitPlanService
	cache        cache.Driver
	logger       *slog.Logger
}

// NewPlanAwareRateLimiter creates a new PlanAwareRateLimiter instance.
func NewPlanAwareRateLimiter(
	planService *service.RateLimitPlanService,
	cache cache.Driver,
	logger *slog.Logger,
) *PlanAwareRateLimiter {
	return &PlanAwareRateLimiter{
		planService: planService,
		cache:       cache,
		logger:       logger,
	}
}

// Middleware returns an Echo middleware that enforces plan-based rate limiting.
// The middleware:
//  1. Extracts orgID from context (set by ExtractOrganizationID middleware)
//  2. If no org context, skips rate limiting (pass through)
//  3. Looks up the rate limit plan for the organization
//  4. If plan is unlimited, sets unlimited headers and proceeds
//  5. Otherwise, increments a per-org counter via cache and enforces limits
//
// Fail-open: Never blocks requests due to cache/Redis errors.
func (rl *PlanAwareRateLimiter) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			ctx := c.Request().Context()

			// Extract org ID from context (set by ExtractOrganizationID middleware)
			orgID, hasOrgID := GetOrganizationID(c)
			if !hasOrgID || orgID == uuid.Nil {
				// No org context - skip rate limiting, pass through
				return next(c)
			}

			// Look up the rate limit plan for this org
			if rl.planService == nil {
				// No plan service configured - skip rate limiting, pass through
				rl.logger.Warn("plan service not configured, skipping rate limiting",
					"org_id", orgID.String(),
				)
				return next(c)
			}

			plan, err := rl.planService.GetPlanByOrgID(ctx, orgID)
			if err != nil {
				// Fail-open: if we can't look up the plan, allow the request
				rl.logger.Warn("failed to get rate limit plan, allowing request",
					"org_id", orgID.String(),
					"error", err.Error(),
				)
				return next(c)
			}

			// If plan is unlimited, set headers and proceed
			if plan.IsUnlimited {
				c.Response().Header().Set("X-RateLimit-Limit", "unlimited")
				c.Response().Header().Set("X-RateLimit-Remaining", "unlimited")
				return next(c)
			}

			// Increment counter for this org
			key := fmt.Sprintf("ratelimit:plan:%s", orgID.String())

			var count int64 = 1
			if rl.cache != nil {
				incrResult, incrErr := rl.cache.IncrBy(ctx, key, 1, plan.WindowSeconds)
				if incrErr != nil {
					// Fail-open on cache error
					rl.logger.Warn("rate limit cache increment failed, allowing request",
						"org_id", orgID.String(),
						"error", incrErr.Error(),
					)
					// Set headers with plan limits but skip enforcement (fail-open)
					c.Response().Header().Set("X-RateLimit-Limit", strconv.Itoa(plan.RequestsPerWindow))
					return next(c)
				}
				count = incrResult
			} else {
				// No cache available - skip rate limiting entirely, pass through
				rl.logger.Debug("rate limit cache not available, skipping rate limiting",
					"org_id", orgID.String(),
				)
				return next(c)
			}

			// Check if limit exceeded
			if count > int64(plan.RequestsPerWindow) {
				remaining := 0
				c.Response().Header().Set("X-RateLimit-Limit", strconv.Itoa(plan.RequestsPerWindow))
				c.Response().Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
				c.Response().Header().Set("Retry-After", strconv.Itoa(plan.WindowSeconds))
				c.Response().Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Duration(plan.WindowSeconds)*time.Second).Unix(), 10))
				return c.JSON(http.StatusTooManyRequests, map[string]interface{}{
					"error": map[string]string{
						"code":    "RATE_LIMIT_EXCEEDED",
						"message": "Rate limit exceeded. Please try again later.",
					},
				})
			}

			// Set rate limit headers
			remaining := plan.RequestsPerWindow - int(count)
			if remaining < 0 {
				remaining = 0
			}
			c.Response().Header().Set("X-RateLimit-Limit", strconv.Itoa(plan.RequestsPerWindow))
			c.Response().Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			c.Response().Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Duration(plan.WindowSeconds)*time.Second).Unix(), 10))

			return next(c)
		}
	}
}