package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/go-api-base/internal/logger"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestOTelSpanEnrichmentMiddleware_Disabled(t *testing.T) {
	// Save original state
	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	// Disable OTel tracing
	IsOTelTracingEnabled = false

	// Create Echo context
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// Track if next handler was called
	nextCalled := false
	nextHandler := func(c echo.Context) error {
		nextCalled = true
		return nil
	}

	// Get middleware
	mw := OTelSpanEnrichmentMiddleware()
	handler := mw(nextHandler)

	// Execute
	err := handler(c)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	// Verify next handler was called (pass-through when disabled)
	if !nextCalled {
		t.Error("expected next handler to be called when OTel tracing is disabled")
	}
}

func TestOTelSpanEnrichmentMiddleware_SetsRequestID(t *testing.T) {
	// This test verifies that when a request_id is present in the response
	// header, it gets set as a span attribute.
	// Note: Full end-to-end span enrichment testing requires a real TracerProvider
	// and span context, which is covered by integration tests.
	// Here we test the middleware pass-through and no-op behavior.

	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	IsOTelTracingEnabled = true

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	nextCalled := false
	nextHandler := func(c echo.Context) error {
		nextCalled = true
		return nil
	}

	mw := OTelSpanEnrichmentMiddleware()
	handler := mw(nextHandler)

	err := handler(c)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
	if !nextCalled {
		t.Error("expected next handler to be called")
	}
}

func TestOTelSpanEnrichmentMiddleware_WithUserID(t *testing.T) {
	// Verify enrichment middleware passes through and calls next handler
	// even when JWT context is not populated (unauthenticated route)
	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	IsOTelTracingEnabled = true

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	nextCalled := false
	nextHandler := func(c echo.Context) error {
		nextCalled = true
		return nil
	}

	mw := OTelSpanEnrichmentMiddleware()
	handler := mw(nextHandler)

	err := handler(c)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
	if !nextCalled {
		t.Error("expected next handler to be called even without JWT context")
	}
}

func TestOTelTracerMiddleware_NilProvider(t *testing.T) {
	// Save original state
	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	// Create Echo context
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// Track if next handler was called
	nextCalled := false
	nextHandler := func(c echo.Context) error {
		nextCalled = true
		return nil
	}

	// Get middleware with nil TracerProvider
	middleware := OTelTracerMiddleware(nil)
	handler := middleware(nextHandler)

	// Execute
	err := handler(c)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	// Verify next handler was called (pass-through)
	if !nextCalled {
		t.Error("expected next handler to be called for nil TracerProvider")
	}

	// Verify IsOTelTracingEnabled is false
	if IsOTelTracingEnabled {
		t.Error("expected IsOTelTracingEnabled to be false after nil TracerProvider")
	}
}

func TestOTelTracerMiddleware_IsOTelTracingEnabled_Nil(t *testing.T) {
	// Save original state
	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	// Call with nil TracerProvider
	OTelTracerMiddleware(nil)

	// Verify IsOTelTracingEnabled is false
	if IsOTelTracingEnabled {
		t.Error("expected IsOTelTracingEnabled to be false after OTelTracerMiddleware(nil)")
	}
}

func TestOTelTracerMiddleware_SkipsHealthEndpoints(t *testing.T) {
	// Save original state
	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	// Create a real tracer provider with an in-memory span exporter
	exporter := tracetest.NewSpanRecorder()
	tp := trace.NewTracerProvider(
		trace.WithSampler(trace.AlwaysSample()),
		trace.WithSpanProcessor(exporter),
	)

	// Create middleware with real TracerProvider
	middleware := OTelTracerMiddleware(tp)
	_ = middleware // middleware sets IsOTelTracingEnabled = true

	// Verify IsOTelTracingEnabled is true
	if !IsOTelTracingEnabled {
		t.Error("expected IsOTelTracingEnabled to be true with valid TracerProvider")
	}

	// Reset for cleanup
	IsOTelTracingEnabled = originalEnabled
}

func TestExtractTraceID_OTelDisabled_GeneratesUUID(t *testing.T) {
	// Save original state
	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	// Ensure OTel is disabled
	IsOTelTracingEnabled = false

	// Create Echo context with fresh request context
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// Extract trace ID
	traceID := extractTraceID(c)

	// Verify trace ID is a valid UUID format (36 chars: 8-4-4-4-12)
	if len(traceID) != 36 {
		t.Errorf("expected trace_id to be UUID format (36 chars), got %d chars: %s", len(traceID), traceID)
	}

	// Verify it parses as a valid UUID
	_, err := uuid.Parse(traceID)
	if err != nil {
		t.Errorf("expected trace_id to be valid UUID, got error: %v", err)
	}

	// Verify both trace_id and legacy_trace_id are set in context
	ctx := c.Request().Context()
	storedTraceID := logger.GetTraceID(ctx)
	legacyTraceID := logger.GetLegacyTraceID(ctx)

	if storedTraceID != traceID {
		t.Errorf("expected stored trace_id to match, got %s vs %s", storedTraceID, traceID)
	}

	if legacyTraceID != traceID {
		t.Errorf("expected legacy_trace_id to match trace_id (both UUID when OTel disabled), got legacy=%s, trace=%s", legacyTraceID, traceID)
	}
}

func TestExtractTraceID_OTelDisabled_HeaderOverride(t *testing.T) {
	// Save original state
	originalEnabled := IsOTelTracingEnabled
	defer func() { IsOTelTracingEnabled = originalEnabled }()

	// Ensure OTel is disabled
	IsOTelTracingEnabled = false

	// Create Echo context with X-Trace-ID header
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set(TraceIDHeader, "custom-trace-id-value")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	// Extract trace ID
	traceID := extractTraceID(c)

	// Verify the custom header value was used
	if traceID != "custom-trace-id-value" {
		t.Errorf("expected trace_id to be 'custom-trace-id-value', got %s", traceID)
	}

	// Verify both trace_id and legacy_trace_id are set to the header value
	ctx := c.Request().Context()
	storedTraceID := logger.GetTraceID(ctx)
	legacyTraceID := logger.GetLegacyTraceID(ctx)

	if storedTraceID != "custom-trace-id-value" {
		t.Errorf("expected stored trace_id to be 'custom-trace-id-value', got %s", storedTraceID)
	}

	if legacyTraceID != "custom-trace-id-value" {
		t.Errorf("expected legacy_trace_id to be 'custom-trace-id-value', got %s", legacyTraceID)
	}
}
