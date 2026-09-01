// Package telemetry provides OpenTelemetry initialization and lifecycle management
// for distributed tracing and Prometheus metrics.
package telemetry

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

// HTTPMetricsRecorder holds the OpenTelemetry instruments used by the HTTP
// metrics middleware to record per-request duration, count, and response size.
//
// A nil-safe no-op recorder is returned when metrics are disabled, so callers
// can unconditionally wire the middleware without branching on feature flags.
//
// All instruments use the semantic-conventions naming scheme
// (https://opentelemetry.io/docs/specs/semconv/http/http-metrics/):
//
//	http.server.request.duration   Float64Histogram, seconds
//	http.server.request.count      Int64Counter
//	http.server.response.size      Int64Histogram, bytes
type HTTPMetricsRecorder struct {
	RequestDuration metric.Float64Histogram
	RequestCount    metric.Int64Counter
	ResponseSize    metric.Int64Histogram
}

// RegisterHTTPMetrics creates the standard HTTP server instruments on the
// global MeterProvider and returns a recorder holding references to them.
//
// The recorder is then passed to middleware.OTelHTTPMetricsMiddleware which
// records one observation per request. Without that middleware, the
// instruments remain registered but emit zero data points — so callers MUST
// wire the middleware for the metrics to be meaningful.
//
// Returns a no-op recorder (nil instruments) if the global MeterProvider is
// the default no-op provider; in that case the middleware will short-circuit.
func RegisterHTTPMetrics() (*HTTPMetricsRecorder, error) {
	mp := otel.GetMeterProvider()
	meter := mp.Meter("go-api.http")

	duration, err := meter.Float64Histogram(
		"http.server.request.duration",
		metric.WithDescription("Duration of HTTP server requests"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, err
	}

	count, err := meter.Int64Counter(
		"http.server.request.count",
		metric.WithDescription("Count of HTTP server requests"),
	)
	if err != nil {
		return nil, err
	}

	responseSize, err := meter.Int64Histogram(
		"http.server.response.size",
		metric.WithDescription("Size of HTTP server responses"),
		metric.WithUnit("By"),
	)
	if err != nil {
		return nil, err
	}

	return &HTTPMetricsRecorder{
		RequestDuration: duration,
		RequestCount:    count,
		ResponseSize:    responseSize,
	}, nil
}

// PrometheusHandler returns an http.Handler that serves Prometheus metrics.
// This handler should be registered at the root /metrics path (NOT /api/v1/metrics)
// to avoid collision with the analytics metrics endpoint.
func PrometheusHandler() http.Handler {
	return promhttp.Handler()
}
