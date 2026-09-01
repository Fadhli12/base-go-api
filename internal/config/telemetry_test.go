package config

import (
	"os"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultOTelConfig(t *testing.T) {
	cfg := DefaultOTelConfig()

	assert.False(t, cfg.TracesEnabled)
	assert.False(t, cfg.MetricsEnabled)
	assert.Equal(t, "localhost:4318", cfg.OTLPEndpoint)
	assert.Equal(t, "go-api", cfg.ServiceName)
	assert.Equal(t, "", cfg.ServiceVersion)
	assert.Equal(t, "", cfg.ServiceNamespace)
	assert.Equal(t, "", cfg.DeploymentEnv)
	assert.Equal(t, 5*time.Second, cfg.ShutdownTimeout)
	assert.Equal(t, 10*time.Second, cfg.HTTPClientTimeout)
	assert.Equal(t, "/metrics", cfg.MetricsPath)
}

func TestOTelConfigDefaultsMatchConstants(t *testing.T) {
	cfg := DefaultOTelConfig()

	// Verify defaults match the env var documentation in AGENTS.md
	assert.Equal(t, "localhost:4318", cfg.OTLPEndpoint)
	assert.Equal(t, "go-api", cfg.ServiceName)
	assert.Equal(t, 5*time.Second, cfg.ShutdownTimeout)
	assert.Equal(t, 10*time.Second, cfg.HTTPClientTimeout)
	assert.Equal(t, "/metrics", cfg.MetricsPath)
}

func TestParseOTelConfig_Defaults(t *testing.T) {
	// Clear environment
	os.Clearenv()

	// Set up viper with defaults for telemetry
	v := viper.New()
	v.Set("telemetry.traces_enabled", false)
	v.Set("telemetry.metrics_enabled", false)
	v.Set("telemetry.otlp_endpoint", "localhost:4318")
	v.Set("telemetry.service_name", "go-api")
	v.Set("telemetry.service_version", "")
	v.Set("telemetry.service_namespace", "")
	v.Set("telemetry.deployment_env", "")
	v.Set("telemetry.shutdown_timeout", "5s")
	v.Set("telemetry.http_client_timeout", "10s")
	v.Set("telemetry.metrics_path", "/metrics")

	cfg := &Config{}
	err := parseOTelConfig(v, cfg)
	require.NoError(t, err)

	// Verify defaults from DefaultOTelConfig() are applied
	assert.False(t, cfg.OTel.TracesEnabled)
	assert.False(t, cfg.OTel.MetricsEnabled)
	assert.Equal(t, "localhost:4318", cfg.OTel.OTLPEndpoint)
	assert.Equal(t, "go-api", cfg.OTel.ServiceName)
	assert.Equal(t, 5*time.Second, cfg.OTel.ShutdownTimeout)
	assert.Equal(t, 10*time.Second, cfg.OTel.HTTPClientTimeout)
	assert.Equal(t, "/metrics", cfg.OTel.MetricsPath)
}

func TestParseOTelConfig_CustomValues(t *testing.T) {
	tests := []struct {
		name     string
		envKey   string
		envValue string
		expected interface{}
		checkFn  func(*OTelConfig) interface{}
	}{
		{
			name:     "TELEMETRY_TRACES_ENABLED=true",
			envKey:   "TELEMETRY_TRACES_ENABLED",
			envValue: "true",
			expected: true,
			checkFn:  func(c *OTelConfig) interface{} { return c.TracesEnabled },
		},
		{
			name:     "TELEMETRY_METRICS_ENABLED=true",
			envKey:   "TELEMETRY_METRICS_ENABLED",
			envValue: "true",
			expected: true,
			checkFn:  func(c *OTelConfig) interface{} { return c.MetricsEnabled },
		},
		{
			name:     "TELEMETRY_OTLP_ENDPOINT=otel.company.com:4317",
			envKey:   "TELEMETRY_OTLP_ENDPOINT",
			envValue: "otel.company.com:4317",
			expected: "otel.company.com:4317",
			checkFn:  func(c *OTelConfig) interface{} { return c.OTLPEndpoint },
		},
		{
			name:     "TELEMETRY_SERVICE_NAME=my-service",
			envKey:   "TELEMETRY_SERVICE_NAME",
			envValue: "my-service",
			expected: "my-service",
			checkFn:  func(c *OTelConfig) interface{} { return c.ServiceName },
		},
		{
			name:     "TELEMETRY_SERVICE_VERSION=1.2.3",
			envKey:   "TELEMETRY_SERVICE_VERSION",
			envValue: "1.2.3",
			expected: "1.2.3",
			checkFn:  func(c *OTelConfig) interface{} { return c.ServiceVersion },
		},
		{
			name:     "TELEMETRY_SERVICE_NAMESPACE=production",
			envKey:   "TELEMETRY_SERVICE_NAMESPACE",
			envValue: "production",
			expected: "production",
			checkFn:  func(c *OTelConfig) interface{} { return c.ServiceNamespace },
		},
		{
			name:     "TELEMETRY_DEPLOYMENT_ENV=staging",
			envKey:   "TELEMETRY_DEPLOYMENT_ENV",
			envValue: "staging",
			expected: "staging",
			checkFn:  func(c *OTelConfig) interface{} { return c.DeploymentEnv },
		},
		{
			name:     "TELEMETRY_METRICS_PATH=/custom-metrics",
			envKey:   "TELEMETRY_METRICS_PATH",
			envValue: "/custom-metrics",
			expected: "/custom-metrics",
			checkFn:  func(c *OTelConfig) interface{} { return c.MetricsPath },
		},
		{
			name:     "TELEMETRY_SHUTDOWN_TIMEOUT=10s",
			envKey:   "TELEMETRY_SHUTDOWN_TIMEOUT",
			envValue: "10s",
			expected: 10 * time.Second,
			checkFn:  func(c *OTelConfig) interface{} { return c.ShutdownTimeout },
		},
		{
			name:     "TELEMETRY_HTTP_CLIENT_TIMEOUT=30s",
			envKey:   "TELEMETRY_HTTP_CLIENT_TIMEOUT",
			envValue: "30s",
			expected: 30 * time.Second,
			checkFn:  func(c *OTelConfig) interface{} { return c.HTTPClientTimeout },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Clearenv()
			defer os.Clearenv()

			os.Setenv(tt.envKey, tt.envValue)

			v := viper.New()
			v.SetEnvPrefix("")
			v.AutomaticEnv()
			setDefaults(v)

			cfg := &Config{}
			err := parseOTelConfig(v, cfg)
			require.NoError(t, err)

			got := tt.checkFn(&cfg.OTel)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestParseOTelConfig_InvalidDurations(t *testing.T) {
	tests := []struct {
		name        string
		envKey      string
		envValue    string
		expectedErr string
	}{
		{
			name:        "TELEMETRY_SHUTDOWN_TIMEOUT=invalid",
			envKey:      "TELEMETRY_SHUTDOWN_TIMEOUT",
			envValue:    "invalid",
			expectedErr: "invalid TELEMETRY_SHUTDOWN_TIMEOUT",
		},
		{
			name:        "TELEMETRY_HTTP_CLIENT_TIMEOUT=bad",
			envKey:      "TELEMETRY_HTTP_CLIENT_TIMEOUT",
			envValue:    "bad",
			expectedErr: "invalid TELEMETRY_HTTP_CLIENT_TIMEOUT",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.envKey, tt.envValue)

			v := viper.New()
			v.SetEnvPrefix("")
			v.AutomaticEnv()
			setDefaults(v)

			cfg := &Config{}
			err := parseOTelConfig(v, cfg)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expectedErr)
		})
	}
}
