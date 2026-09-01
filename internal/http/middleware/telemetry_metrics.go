// Package middleware provides HTTP middleware for the Echo-based API server.
package middleware

import (
	"time"

	"github.com/labstack/echo/v4"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/example/go-api-base/internal/telemetry"
)

// otelMetricsSkipper returns true for paths that should not be recorded in
// HTTP server metrics. Health, readiness, and the Prometheus scrape endpoint
// itself are excluded to avoid self-referential noise and to keep dashboards
// focused on real traffic.
func otelMetricsSkipper(c echo.Context) bool {
	path := c.Path()
	return path == "/healthz" || path == "/readyz" || path == "/metrics"
}

// OTelHTTPMetricsMiddleware records per-request HTTP server metrics into the
// instruments held by the recorder:
//
//   - http.server.request.duration  (seconds, histogram)
//   - http.server.request.count     (counter)
//   - http.server.response.size     (bytes, histogram)
//
// The middleware records one observation per request after the handler chain
// returns. It is safe to use with a nil or no-op recorder: the middleware
// becomes a pass-through, allowing callers to wire it unconditionally.
//
// Health, readiness, and /metrics endpoints are skipped to avoid noise.
//
// Middleware order: Recover → OTel → RequestID → SpanEnrichment →
// StructuredLogging → CORS → RateLimit → OTelHTTPMetrics → ...
//
// OTelHTTPMetrics is applied AFTER the global rate limiter so that rejected
// (429) requests are not counted as real server traffic.
func OTelHTTPMetricsMiddleware(recorder *telemetry.HTTPMetricsRecorder) echo.MiddlewareFunc {
	if recorder == nil || recorder.RequestDuration == nil || recorder.RequestCount == nil || recorder.ResponseSize == nil {
		// Metrics disabled or incompletely initialized — pass through.
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				return next(c)
			}
		}
	}

	duration := recorder.RequestDuration
	count := recorder.RequestCount
	responseSize := recorder.ResponseSize

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if otelMetricsSkipper(c) {
				return next(c)
			}

			start := time.Now()
			err := next(c)

			elapsed := time.Since(start).Seconds()
			status := c.Response().Status
			if status == 0 {
				status = 200
			}
			size := c.Response().Size
			if size < 0 {
				size = 0
			}

			// HTTP semantic-conventions attributes.
			attrs := []metric.RecordOption{
				metric.WithAttributes(
					attribute.Int("http.response.status_code", status),
					attribute.String("http.request.method", c.Request().Method),
					attribute.String("http.route", c.Path()),
				),
			}
			addAttrs := []metric.AddOption{
				metric.WithAttributes(
					attribute.Int("http.response.status_code", status),
					attribute.String("http.request.method", c.Request().Method),
					attribute.String("http.route", c.Path()),
				),
			}

			ctx := c.Request().Context()
			duration.Record(ctx, elapsed, attrs...)
			count.Add(ctx, 1, addAttrs...)
			responseSize.Record(ctx, size, attrs...)

			return err
		}
	}
}
