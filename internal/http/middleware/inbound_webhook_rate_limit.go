package middleware

import (
	"net/http"

	"github.com/example/go-api-base/internal/service"
	"github.com/labstack/echo/v4"
)

// InboundWebhookRateLimitConfig holds configuration for rate limiting middleware.
type InboundWebhookRateLimitConfig struct {
	// Skipper defines a function to skip middleware.
	Skipper func(c echo.Context) bool
	// Limiter is the rate limiter service.
	Limiter *service.InboundWebhookRateLimiter
	// ErrorHandler is a function to handle rate limit errors.
	ErrorHandler func(c echo.Context, retryAfter int64) error
}

// DefaultInboundWebhookRateLimitConfig returns the default configuration.
func DefaultInboundWebhookRateLimitConfig() InboundWebhookRateLimitConfig {
	return InboundWebhookRateLimitConfig{
		Skipper: func(c echo.Context) bool {
			return false
		},
		ErrorHandler: func(c echo.Context, retryAfter int64) error {
			return c.JSON(http.StatusTooManyRequests, map[string]interface{}{
				"error": map[string]string{
					"code":    "TOO_MANY_REQUESTS",
					"message": "Rate limit exceeded",
				},
				"meta": map[string]interface{}{
					"retry_after": retryAfter,
				},
			})
		},
	}
}

// InboundWebhookRateLimit creates a rate limiting middleware for public ingestion endpoint.
// HIGH-1: Per-IP rate limiting to prevent abuse of public endpoint.
func InboundWebhookRateLimit(config InboundWebhookRateLimitConfig) echo.MiddlewareFunc {
	if config.Skipper == nil {
		config.Skipper = DefaultInboundWebhookRateLimitConfig().Skipper
	}
	if config.ErrorHandler == nil {
		config.ErrorHandler = DefaultInboundWebhookRateLimitConfig().ErrorHandler
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if config.Skipper(c) {
				return next(c)
			}

			if config.Limiter == nil {
				// No limiter configured - pass through
				return next(c)
			}

			// Extract client IP using Echo's trusted proxy configuration
			ip := c.RealIP()

			allowed, retryAfter, err := config.Limiter.Allow(c.Request().Context(), ip)
			if err != nil {
				// Log error but don't block - fail open
				return next(c)
			}

			if !allowed {
				return config.ErrorHandler(c, retryAfter)
			}

			return next(c)
		}
	}
}
