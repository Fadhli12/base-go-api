// Package telemetry provides OpenTelemetry initialization and lifecycle management
// for distributed tracing and Prometheus metrics.
package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/example/go-api-base/internal/config"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// InitTracerProvider creates and configures an OpenTelemetry TracerProvider.
// It sets up an OTLP HTTP exporter, AlwaysSample sampler, BatchSpanProcessor,
// and registers the W3C TraceContext propagator globally.
// When the OTLP endpoint is unreachable, it logs a warning and returns a no-op
// provider (fail-open design).
func InitTracerProvider(cfg config.OTelConfig) (*sdktrace.TracerProvider, error) {
	exporter, err := otlptracehttp.New(
		context.Background(),
		otlptracehttp.WithEndpoint(cfg.OTLPEndpoint),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithTimeout(cfg.HTTPClientTimeout),
	)
	if err != nil {
		slog.Warn("failed to create OTLP trace exporter, tracing disabled",
			"error", err,
			"endpoint", cfg.OTLPEndpoint,
		)
		// Return no-op provider on failure — fail-open design
		tp := sdktrace.NewTracerProvider()
		otel.SetTracerProvider(tp)
		return tp, nil
	}

	res, err := newResource(cfg)
	if err != nil {
		return nil, fmt.Errorf("creating OTel resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)

	// Register W3C TraceContext propagator globally
	otel.SetTextMapPropagator(propagation.TraceContext{})

	otel.SetTracerProvider(tp)
	slog.Info("OTel tracer provider initialized",
		"endpoint", cfg.OTLPEndpoint,
		"service_name", cfg.ServiceName,
		"service_version", cfg.ServiceVersion,
	)
	return tp, nil
}

// InitMeterProvider creates and configures an OpenTelemetry MeterProvider
// with a Prometheus exporter and registers it globally.
// The Prometheus handler is available via PrometheusHandler() for HTTP endpoint registration.
func InitMeterProvider(cfg config.OTelConfig) (*sdkmetric.MeterProvider, error) {
	exporter, err := prometheus.New()
	if err != nil {
		return nil, fmt.Errorf("creating Prometheus exporter: %w", err)
	}

	res, err := newResource(cfg)
	if err != nil {
		return nil, fmt.Errorf("creating OTel resource: %w", err)
	}

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(exporter),
		sdkmetric.WithResource(res),
	)

	otel.SetMeterProvider(mp)
	slog.Info("OTel meter provider initialized",
		"metrics_path", cfg.MetricsPath,
	)
	return mp, nil
}

// ShutdownTracerProvider gracefully shuts down the TracerProvider with an
// independent timeout. It uses context.Background() to avoid sharing the
// application's graceful shutdown context. Must be called AFTER workers stop
// (they may still emit spans) but BEFORE DB/Redis close.
func ShutdownTracerProvider(tp *sdktrace.TracerProvider, timeout time.Duration) {
	if tp == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := tp.Shutdown(ctx); err != nil {
		slog.Error("failed to shutdown trace provider", "error", err)
		return
	}
	slog.Info("trace provider shut down")
}

// ShutdownMeterProvider gracefully shuts down the MeterProvider with an
// independent timeout.
func ShutdownMeterProvider(mp *sdkmetric.MeterProvider, timeout time.Duration) {
	if mp == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := mp.Shutdown(ctx); err != nil {
		slog.Error("failed to shutdown meter provider", "error", err)
		return
	}
	slog.Info("meter provider shut down")
}

// newResource creates an OTel Resource with service identification attributes.
func newResource(cfg config.OTelConfig) (*resource.Resource, error) {
	opts := []resource.Option{
		resource.WithAttributes(
			semconv.ServiceNameKey.String(cfg.ServiceName),
		),
	}

	// Add service version if configured (falls back to build info)
	if cfg.ServiceVersion != "" {
		opts = append(opts, resource.WithAttributes(
			semconv.ServiceVersionKey.String(cfg.ServiceVersion),
		))
	} else {
		opts = append(opts, resource.WithFromEnv())
	}

	// Add optional namespace
	if cfg.ServiceNamespace != "" {
		opts = append(opts, resource.WithAttributes(
			semconv.ServiceNamespaceKey.String(cfg.ServiceNamespace),
		))
	}

	// Add optional deployment environment
	if cfg.DeploymentEnv != "" {
		opts = append(opts, resource.WithAttributes(
			semconv.DeploymentEnvironmentKey.String(cfg.DeploymentEnv),
		))
	}

	return resource.New(
		context.Background(),
		opts...,
	)
}
