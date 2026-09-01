// Package middleware provides HTTP middleware for the Echo-based API server.
package middleware

import (
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	otelecho "go.opentelemetry.io/contrib/instrumentation/github.com/labstack/echo/otelecho"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// IsOTelTracingEnabled returns true when a non-nil TracerProvider is configured,
// indicating that OpenTelemetry tracing is active and middleware should create spans.
var IsOTelTracingEnabled bool

// OTelTracerMiddleware creates an Echo middleware that wraps requests with
// OpenTelemetry spans. It uses the otelecho v4 instrumentation library.
// Health check, readiness, and metrics endpoints are skipped to reduce noise.
//
// Middleware order (CRITICAL): Recover → OTel → RequestID → StructuredLogging → CORS → RateLimit
func OTelTracerMiddleware(tp *sdktrace.TracerProvider) echo.MiddlewareFunc {
	IsOTelTracingEnabled = tp != nil
	if tp == nil {
		// Tracing disabled — pass through without creating spans
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				return next(c)
			}
		}
	}

	// Skip health, readiness, and metrics endpoints to reduce span noise
	skipper := func(c echo.Context) bool {
		path := c.Path()
		return path == "/healthz" || path == "/readyz" || path == "/metrics"
	}

	return otelecho.Middleware("go-api",
		otelecho.WithTracerProvider(tp),
		otelecho.WithSkipper(skipper),
	)
}

// OTelSpanEnrichmentMiddleware enriches the current OpenTelemetry span with
// request context attributes: request_id, user_id, and org_id.
//
// This middleware calls next(c) FIRST, then sets span attributes from context
// populated by downstream middleware (RequestID, JWT, Organization). This ensures
// user_id and org_id are available from JWT claims even though JWT middleware
// runs per-route-group (not globally).
//
// The span is still recording because otelecho middleware (which owns the span
// lifecycle) wraps this middleware in the chain.
//
// When OTel tracing is disabled, this middleware is a no-op pass-through.
func OTelSpanEnrichmentMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if !IsOTelTracingEnabled {
				return next(c)
			}

			// Execute downstream handlers first so JWT claims are populated
			err := next(c)

			// After handler execution, enrich the span with context attributes.
			// The span is still active because otelecho middleware wraps this one.
			span := trace.SpanFromContext(c.Request().Context())
			if span.IsRecording() {
				// request_id: from response header (set by RequestID middleware)
				if requestID := c.Response().Header().Get(echo.HeaderXRequestID); requestID != "" {
					span.SetAttributes(attribute.String("request_id", requestID))
				}

				// user_id: from JWT claims (available after JWT middleware)
				if userID, err := GetUserID(c); err == nil && userID != uuid.Nil {
					span.SetAttributes(attribute.String("user_id", userID.String()))
				}

				// org_id: from X-Organization-ID header (available after Organization middleware)
				if orgID, ok := GetOrganizationID(c); ok && orgID != uuid.Nil {
					span.SetAttributes(attribute.String("org_id", orgID.String()))
				}
			}

			return err
		}
	}
}
