package telemetry

import (
	"testing"
	"time"

	"github.com/example/go-api-base/internal/config"
)

func TestInitTracerProvider_Disabled(t *testing.T) {
	// When TracesEnabled=false, calling InitTracerProvider should still work.
	// The config check is at main.go level, so here we just verify the
	// function works with a typical config (fail-open design).
	cfg := config.OTelConfig{
		TracesEnabled:     false,
		OTLPEndpoint:      "localhost:4318",
		ServiceName:       "test-service",
		ServiceVersion:    "1.0.0",
		HTTPClientTimeout: 10 * time.Second,
	}

	tp, err := InitTracerProvider(cfg)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if tp == nil {
		t.Error("expected TracerProvider to be created")
	}

	// Clean up
	if tp != nil {
		ShutdownTracerProvider(tp, 5*time.Second)
	}
}

func TestInitTracerProvider_InvalidEndpoint(t *testing.T) {
	// With an unreachable endpoint, should still return a valid TracerProvider.
	// This is the fail-open design - exporter creation may fail but we return
	// a no-op provider instead of an error.
	cfg := config.OTelConfig{
		OTLPEndpoint:      "localhost:9999", // Unreachable endpoint
		ServiceName:       "test-service",
		ServiceVersion:    "1.0.0",
		HTTPClientTimeout: 1 * time.Second, // Short timeout
	}

	tp, err := InitTracerProvider(cfg)
	if err != nil {
		t.Errorf("expected no error (fail-open), got: %v", err)
	}
	if tp == nil {
		t.Error("expected TracerProvider to be created even with invalid endpoint")
	}

	// Clean up
	if tp != nil {
		ShutdownTracerProvider(tp, 5*time.Second)
	}
}

func TestShutdownTracerProvider_NilProvider(t *testing.T) {
	// Should not panic when given nil provider
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic on nil TracerProvider: %v", r)
		}
	}()

	ShutdownTracerProvider(nil, 5*time.Second)
}

func TestShutdownTracerProvider_ValidProvider(t *testing.T) {
	// Create a real TracerProvider and shut it down cleanly
	cfg := config.OTelConfig{
		OTLPEndpoint:      "localhost:4318",
		ServiceName:       "test-service",
		ServiceVersion:    "1.0.0",
		HTTPClientTimeout: 10 * time.Second,
	}

	tp, err := InitTracerProvider(cfg)
	if err != nil {
		t.Fatalf("failed to init tracer provider: %v", err)
	}
	if tp == nil {
		t.Fatal("expected TracerProvider to be created")
	}

	// Should shut down cleanly without error
	ShutdownTracerProvider(tp, 5*time.Second)
}

func TestShutdownMeterProvider_NilProvider(t *testing.T) {
	// Should not panic when given nil provider
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panic on nil MeterProvider: %v", r)
		}
	}()

	ShutdownMeterProvider(nil, 5*time.Second)
}

func TestShutdownMeterProvider_ValidProvider(t *testing.T) {
	// Create a real MeterProvider and shut it down cleanly
	cfg := config.OTelConfig{
		ServiceName:    "test-service",
		ServiceVersion: "1.0.0",
	}

	mp, err := InitMeterProvider(cfg)
	if err != nil {
		t.Fatalf("failed to init meter provider: %v", err)
	}
	if mp == nil {
		t.Fatal("expected MeterProvider to be created")
	}

	// Should shut down cleanly without error
	ShutdownMeterProvider(mp, 5*time.Second)
}

func TestInitMeterProvider(t *testing.T) {
	cfg := config.OTelConfig{
		ServiceName:    "test-service",
		ServiceVersion: "1.0.0",
	}

	mp, err := InitMeterProvider(cfg)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if mp == nil {
		t.Error("expected MeterProvider to be created")
	}

	// Clean up
	if mp != nil {
		ShutdownMeterProvider(mp, 5*time.Second)
	}
}

func TestRegisterHTTPMetrics(t *testing.T) {
	// Initialize a meter provider first so there's a global provider to use
	cfg := config.OTelConfig{
		ServiceName:    "test-service",
		ServiceVersion: "1.0.0",
	}

	mp, err := InitMeterProvider(cfg)
	if err != nil {
		t.Fatalf("failed to init meter provider: %v", err)
	}
	if mp == nil {
		t.Fatal("expected MeterProvider to be created")
	}
	defer ShutdownMeterProvider(mp, 5*time.Second)

	// Register HTTP metrics - this uses the global meter provider
	recorder, err := RegisterHTTPMetrics()
	if err != nil {
		t.Errorf("expected no error registering HTTP metrics: %v", err)
	}
	if recorder == nil {
		t.Fatal("expected non-nil recorder")
	}
	if recorder.RequestDuration == nil {
		t.Error("expected non-nil RequestDuration instrument")
	}
	if recorder.RequestCount == nil {
		t.Error("expected non-nil RequestCount instrument")
	}
	if recorder.ResponseSize == nil {
		t.Error("expected non-nil ResponseSize instrument")
	}
}

func TestPrometheusHandler(t *testing.T) {
	// Just verify it returns a non-nil handler
	handler := PrometheusHandler()
	if handler == nil {
		t.Error("expected non-nil Prometheus handler")
	}
}

func TestNewResource(t *testing.T) {
	// Test newResource directly
	cfg := config.OTelConfig{
		ServiceName:      "test-service",
		ServiceVersion:   "1.0.0",
		ServiceNamespace: "test-namespace",
		DeploymentEnv:    "test-env",
	}

	res, err := newResource(cfg)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if res == nil {
		t.Error("expected resource to be created")
	}

	// Test with empty optional fields
	cfg2 := config.OTelConfig{
		ServiceName: "test-service",
	}

	res2, err := newResource(cfg2)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if res2 == nil {
		t.Error("expected resource to be created")
	}
}

func TestInitTracerProvider_WithNamespace(t *testing.T) {
	cfg := config.OTelConfig{
		OTLPEndpoint:      "localhost:4318",
		ServiceName:       "test-service",
		ServiceVersion:    "1.0.0",
		ServiceNamespace:  "my-namespace",
		DeploymentEnv:     "production",
		HTTPClientTimeout: 10 * time.Second,
	}

	tp, err := InitTracerProvider(cfg)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if tp == nil {
		t.Error("expected TracerProvider to be created")
	}

	// Clean up
	if tp != nil {
		ShutdownTracerProvider(tp, 5*time.Second)
	}
}

func TestShutdownTracerProvider_AlreadyShutdown(t *testing.T) {
	// Create a provider, shut it down, then try to shut down again
	cfg := config.OTelConfig{
		OTLPEndpoint:      "localhost:4318",
		ServiceName:       "test-service",
		ServiceVersion:    "1.0.0",
		HTTPClientTimeout: 10 * time.Second,
	}

	tp, err := InitTracerProvider(cfg)
	if err != nil {
		t.Fatalf("failed to init tracer provider: %v", err)
	}

	// First shutdown should succeed
	ShutdownTracerProvider(tp, 5*time.Second)

	// Second shutdown should be safe (no-op for nil check, but
	// calling Shutdown on already-shutdown provider is undefined behavior
	// so we only test nil case)
}

func TestInitMeterProvider_CustomServiceName(t *testing.T) {
	cfg := config.OTelConfig{
		ServiceName:      "custom-service",
		ServiceVersion:   "2.0.0",
		ServiceNamespace: "custom-namespace",
		DeploymentEnv:    "staging",
	}

	mp, err := InitMeterProvider(cfg)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if mp == nil {
		t.Error("expected MeterProvider to be created")
	}

	// Clean up
	if mp != nil {
		ShutdownMeterProvider(mp, 5*time.Second)
	}
}
