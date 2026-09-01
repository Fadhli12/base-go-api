package config

import "time"

// OTelConfig holds configuration for OpenTelemetry tracing and metrics.
// Environment variables use TELEMETRY_ prefix to avoid conflicts with
// OpenTelemetry SDK reserved OTEL_ environment variables.
type OTelConfig struct {
	TracesEnabled     bool          `mapstructure:"traces_enabled"`
	MetricsEnabled    bool          `mapstructure:"metrics_enabled"`
	OTLPEndpoint      string        `mapstructure:"otlp_endpoint"`
	ServiceName       string        `mapstructure:"service_name"`
	ServiceVersion    string        `mapstructure:"service_version"`
	ServiceNamespace  string        `mapstructure:"service_namespace"`
	DeploymentEnv     string        `mapstructure:"deployment_env"`
	ShutdownTimeout   time.Duration `mapstructure:"shutdown_timeout"`
	HTTPClientTimeout time.Duration `mapstructure:"http_client_timeout"`
	MetricsPath       string        `mapstructure:"metrics_path"`
}

// DefaultOTelConfig returns the default OpenTelemetry configuration.
func DefaultOTelConfig() OTelConfig {
	return OTelConfig{
		TracesEnabled:     false,
		MetricsEnabled:    false,
		OTLPEndpoint:      "localhost:4318",
		ServiceName:       "go-api",
		ServiceVersion:    "", // populated from build info at runtime
		ServiceNamespace:  "",
		DeploymentEnv:     "",
		ShutdownTimeout:   5 * time.Second,
		HTTPClientTimeout: 10 * time.Second,
		MetricsPath:       "/metrics",
	}
}
