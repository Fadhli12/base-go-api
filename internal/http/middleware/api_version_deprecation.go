// Package middleware provides HTTP middleware for the API server.
package middleware

import (
	"fmt"
	"time"

	"github.com/labstack/echo/v4"
)

// DeprecationConfig holds RFC 8594 deprecation parameters.
type DeprecationConfig struct {
	// Version is the API version being deprecated (e.g., "v1").
	Version string
	// DeprecatedAt is when deprecation started. Unix timestamp for the Deprecation header.
	// If zero, the Deprecation header falls back to "true" per RFC 8594 Section 2.
	DeprecatedAt time.Time
	// SunsetDate is when the version will be retired. HTTP-date for the Sunset header.
	// If zero, the Sunset header is omitted.
	SunsetDate time.Time
	// MigrationURL is the URL for migration documentation. Used in the Link header.
	// If empty, the Link header is omitted.
	MigrationURL string
}

// DeprecationHeaders returns middleware that adds RFC 8594 deprecation headers
// to responses from deprecated API versions.
//
// Applied at the route group level to deprecated version groups:
//
//	v1 := s.echo.Group("/api/v1")
//	v1.Use(middleware.DeprecationHeaders(middleware.DeprecationConfig{
//	    Version:      "v1",
//	    DeprecatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
//	    SunsetDate:   time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
//	    MigrationURL: "https://docs.example.com/api/v2-migration",
//	}))
//
// Headers added (conditionally):
//   - Deprecation: @<unix_timestamp> (or "true" if DeprecatedAt is zero)
//   - Sunset: <HTTP-date> (only if SunsetDate is non-zero)
//   - Link: <url>; rel="deprecation" (only if MigrationURL is non-empty)
func DeprecationHeaders(config DeprecationConfig) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			headers := c.Response().Header()

			// Deprecation header: always set per RFC 8594.
			// Use "true" fallback if DeprecatedAt is zero (Section 2).
			if !config.DeprecatedAt.IsZero() {
				headers.Set("Deprecation", fmt.Sprintf("@%d", config.DeprecatedAt.Unix()))
			} else {
				headers.Set("Deprecation", "true")
			}

			// Sunset header: only set if SunsetDate is non-zero.
			if !config.SunsetDate.IsZero() {
				headers.Set("Sunset", config.SunsetDate.Format(time.RFC1123))
			}

			// Link header: only set if MigrationURL is non-empty.
			if config.MigrationURL != "" {
				headers.Set("Link", fmt.Sprintf("<%s>; rel=\"deprecation\"", config.MigrationURL))
			}

			return next(c)
		}
	}
}
