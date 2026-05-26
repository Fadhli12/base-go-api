// Package telemetry provides OpenTelemetry initialization and lifecycle management
// for distributed tracing and Prometheus metrics.
package telemetry

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

// RegisterHTTPMetrics registers standard HTTP server metrics with the global
// MeterProvider. This creates request duration, request count, and response
// size metrics that are automatically populated by the otelecho middleware.
func RegisterHTTPMetrics() error {
	mp := otel.GetMeterProvider()
	meter := mp.Meter("go-api.http")

	// Register HTTP request duration histogram
	if _, err := meter.Float64Histogram(
		"http.server.request.duration",
		metric.WithDescription("Duration of HTTP server requests"),
		metric.WithUnit("s"),
	); err != nil {
		return err
	}

	// Register HTTP request counter
	if _, err := meter.Int64Counter(
		"http.server.request.count",
		metric.WithDescription("Count of HTTP server requests"),
	); err != nil {
		return err
	}

	// Register HTTP response size histogram
	if _, err := meter.Int64Histogram(
		"http.server.response.size",
		metric.WithDescription("Size of HTTP server responses"),
		metric.WithUnit("By"),
	); err != nil {
		return err
	}

	return nil
}

// PrometheusHandler returns an http.Handler that serves Prometheus metrics.
// This handler should be registered at the root /metrics path (NOT /api/v1/metrics)
// to avoid collision with the analytics metrics endpoint.
func PrometheusHandler() http.Handler {
	return promhttp.Handler()
}