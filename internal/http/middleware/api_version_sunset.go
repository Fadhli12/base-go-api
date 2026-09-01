// Package middleware provides HTTP middleware for the API server.
package middleware

import (
	"fmt"
	"net/http"
	"time"

	"github.com/example/go-api-base/internal/http/response"
	"github.com/labstack/echo/v4"
)

// SunsetConfig holds sunset enforcement parameters.
type SunsetConfig struct {
	// SunsetDate is when the API version is retired.
	// If zero, sunset enforcement is not applied (pass-through).
	SunsetDate time.Time
	// MigrationURL is the URL for migration documentation.
	MigrationURL string
	// EnableEnforce controls whether sunset enforcement returns 410 Gone.
	// If false, requests pass through regardless of SunsetDate.
	EnableEnforce bool
}

// SunsetEnforcement returns middleware that blocks requests past the sunset date.
// When the current time is at or past SunsetDate and EnableEnforce is true,
// the middleware returns HTTP 410 Gone with a JSON error body and does NOT call
// the next handler (short-circuits).
//
// Applied at the route group level to retired API version groups:
//
//	v1 := s.echo.Group("/api/v1")
//	v1.Use(middleware.SunsetEnforcement(middleware.SunsetConfig{
//	    SunsetDate:   time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
//	    MigrationURL: "https://docs.example.com/api/v2-migration",
//	    EnableEnforce: true,
//	}))
//
// The response includes the API version (from Echo context) and the sunset date
// in the error message, with the migration URL in the error details.
func SunsetEnforcement(config SunsetConfig) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// Zero sunset date means no sunset configured — pass through.
			if config.SunsetDate.IsZero() {
				return next(c)
			}

			// If enforcement is disabled, pass through regardless of date.
			if !config.EnableEnforce {
				return next(c)
			}

			// If current time is before sunset date, pass through.
			if time.Now().Before(config.SunsetDate) {
				return next(c)
			}

			// Current time is at or past sunset date — return 410 Gone.
			version := GetAPIVersion(c)
			message := fmt.Sprintf(
				"This API version (%s) has been retired.",
				version,
			)
			details := fmt.Sprintf(
				"Sunset date: %s. Please migrate to the current API version. See: %s",
				config.SunsetDate.Format("2006-01-02"),
				config.MigrationURL,
			)

			return c.JSON(
				http.StatusGone,
				response.ErrorWithContextAndDetails(
					c,
					"API_SUNSET",
					message,
					details,
				),
			)
		}
	}
}
