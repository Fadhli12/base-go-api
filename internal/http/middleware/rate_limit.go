package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/example/go-api-base/internal/cache"
	"github.com/labstack/echo/v4"
)

const (
	// DefaultRequestsPerMinute is the default rate limit for public/unauthenticated routes
	DefaultRequestsPerMinute = 100
	// RateLimitWindow is the time window for rate limiting in seconds
	RateLimitWindow = 60
	// RateLimitKeyPrefix is the cache key prefix for rate limiting
	RateLimitKeyPrefix = "ratelimit:"
	// RateLimitRemainingHeader is the header for remaining requests
	RateLimitRemainingHeader = "X-RateLimit-Remaining"
	// AuthenticatedRequestsPerMinute is the high limit for authenticated routes
	// when plan-aware rate limiting is active. This acts as a safety net only.
	AuthenticatedRequestsPerMinute = 10000
)

// SkipperFunc determines whether a request should skip rate limiting.
type SkipperFunc func(c echo.Context) bool

// RateLimiter holds the cache driver and rate limit settings
type RateLimiter struct {
	driver            cache.Driver
	requestsPerMinute int
	ttlSeconds        int
	skipper           SkipperFunc
}

// NewRateLimiter creates a new rate limiter with the given cache driver
func NewRateLimiter(driver cache.Driver, requestsPerMinute int, ttlSeconds int) *RateLimiter {
	if requestsPerMinute <= 0 {
		requestsPerMinute = DefaultRequestsPerMinute
	}
	if ttlSeconds <= 0 {
		ttlSeconds = RateLimitWindow
	}

	return &RateLimiter{
		driver:            driver,
		requestsPerMinute: requestsPerMinute,
		ttlSeconds:        ttlSeconds,
	}
}

// NewRateLimiterWithSkipper creates a new rate limiter with a skipper function.
// Requests where skipper returns true will bypass rate limiting entirely.
func NewRateLimiterWithSkipper(driver cache.Driver, requestsPerMinute int, ttlSeconds int, skipper SkipperFunc) *RateLimiter {
	if requestsPerMinute <= 0 {
		requestsPerMinute = DefaultRequestsPerMinute
	}
	if ttlSeconds <= 0 {
		ttlSeconds = RateLimitWindow
	}

	return &RateLimiter{
		driver:            driver,
		requestsPerMinute: requestsPerMinute,
		ttlSeconds:        ttlSeconds,
		skipper:           skipper,
	}
}

// Middleware returns the rate limiting middleware
func (rl *RateLimiter) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// For no-op cache, allow all requests through (fail open)
			if rl.driver == nil {
				return next(c)
			}

			// Skip rate limiting if skipper returns true
			if rl.skipper != nil && rl.skipper(c) {
				return next(c)
			}

			clientIP := c.RealIP()
			key := fmt.Sprintf("%s%s", RateLimitKeyPrefix, clientIP)
			ctx := c.Request().Context()

			// Get current count
			count := 0
			val, err := rl.driver.Get(ctx, key)
			if err != nil {
				slog.Error("rate limit cache error", slog.String("error", err.Error()))
				// Fail open - allow request through on cache error
				return next(c)
			}

			if val != nil {
				parsed, err := strconv.Atoi(string(val))
				if err == nil {
					count = parsed
				}
			}

			// Check if limit exceeded
			if count >= rl.requestsPerMinute {
				remaining := 0
				c.Response().Header().Set(RateLimitRemainingHeader, strconv.Itoa(remaining))
				return c.JSON(http.StatusTooManyRequests, map[string]interface{}{
					"error": map[string]string{
						"code":    "RATE_LIMIT_EXCEEDED",
						"message": "Rate limit exceeded. Please try again later.",
					},
				})
			}

			// Increment counter
			newCount := count + 1
			if err := rl.driver.Set(ctx, key, []byte(strconv.Itoa(newCount)), rl.ttlSeconds); err != nil {
				slog.Error("rate limit set error", slog.String("error", err.Error()))
				// Fail open - allow request through
				return next(c)
			}

			// Calculate remaining
			remaining := rl.requestsPerMinute - newCount
			if remaining < 0 {
				remaining = 0
			}
			c.Response().Header().Set(RateLimitRemainingHeader, strconv.Itoa(remaining))

			return next(c)
		}
	}
}

// RateLimit returns a rate limiting middleware with default settings
// This function is kept for backward compatibility but now requires a cache driver
func RateLimit(driver cache.Driver) echo.MiddlewareFunc {
	return NewRateLimiter(driver, DefaultRequestsPerMinute, RateLimitWindow).Middleware()
}

// RateLimitWithConfig returns a rate limiting middleware with custom configuration
func RateLimitWithConfig(driver cache.Driver, requestsPerMinute int, ttlSeconds int) echo.MiddlewareFunc {
	return NewRateLimiter(driver, requestsPerMinute, ttlSeconds).Middleware()
}

// AuthenticatedSkipper returns a SkipperFunc that skips rate limiting for authenticated requests.
// This is used when plan-aware rate limiting handles authenticated routes, so the
// global rate limiter only applies to public/unauthenticated routes.
// It checks if the "user" context key (set by JWT middleware) exists.
func AuthenticatedSkipper() SkipperFunc {
	return func(c echo.Context) bool {
		// If JWT middleware has set the "user" key, the request is authenticated
		// and will be handled by the plan-aware rate limiter instead.
		return c.Get("user") != nil
	}
}
