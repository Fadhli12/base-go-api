// Package middleware provides HTTP middleware for the API server.
package middleware

import (
	"github.com/labstack/echo/v4"
)

// APIVersionConfig holds configuration for the API version middleware.
type APIVersionConfig struct {
	// Version is the API version identifier (e.g., "v1", "v2").
	Version string
	// EnableVersionHeader controls whether the X-API-Version response header is added.
	EnableVersionHeader bool
}

// APIVersion returns middleware that sets the API version in Echo context
// and optionally adds an X-API-Version response header on every response.
//
// Applied at the route group level to each API version group:
//
//	v1 := s.echo.Group("/api/v1")
//	v1.Use(middleware.APIVersion(middleware.APIVersionConfig{
//	    Version:             "v1",
//	    EnableVersionHeader: cfg.Versioning.EnableVersionHeader,
//	}))
//
// The version is stored in Echo context under "api_version" and can be
// retrieved using GetAPIVersion(c). The response envelope also includes
// the version in the meta field via response.GetAPIVersionFromContext(c).
func APIVersion(config APIVersionConfig) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// Set version in Echo context for downstream handlers and middleware.
			c.Set("api_version", config.Version)

			// Set X-API-Version response header if enabled.
			if config.EnableVersionHeader {
				c.Response().Header().Set("X-API-Version", config.Version)
			}

			return next(c)
		}
	}
}

// GetAPIVersion extracts the API version from Echo context.
// Returns "v1" as default if no version is set (backward compatible).
func GetAPIVersion(c echo.Context) string {
	if v, ok := c.Get("api_version").(string); ok && v != "" {
		return v
	}
	return "v1"
}
