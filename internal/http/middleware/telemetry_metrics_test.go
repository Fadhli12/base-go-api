package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/telemetry"
)

// initTestMeterProvider creates a real MeterProvider with a Prometheus
// exporter so the instruments are concrete and observable via the exposition
// format. Returns a cleanup function that shuts the provider down.
func initTestMeterProvider(t *testing.T) (*telemetry.HTTPMetricsRecorder, func()) {
	t.Helper()
	cfg := config.OTelConfig{
		ServiceName:    "test-service",
		ServiceVersion: "1.0.0",
	}
	mp, err := telemetry.InitMeterProvider(cfg)
	if err != nil {
		t.Fatalf("failed to init meter provider: %v", err)
	}

	recorder, err := telemetry.RegisterHTTPMetrics()
	if err != nil {
		t.Fatalf("failed to register HTTP metrics: %v", err)
	}

	cleanup := func() {
		telemetry.ShutdownMeterProvider(mp, 0)
	}
	return recorder, cleanup
}

func TestOTelHTTPMetricsMiddleware_NilRecorder_PassesThrough(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	nextCalled := false
	next := func(c echo.Context) error {
		nextCalled = true
		return c.String(http.StatusOK, "ok")
	}

	mw := OTelHTTPMetricsMiddleware(nil)
	handler := mw(next)

	if err := handler(c); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !nextCalled {
		t.Error("expected next handler to be called with nil recorder")
	}
}

func TestOTelHTTPMetricsMiddleware_RecordsRequest(t *testing.T) {
	recorder, cleanup := initTestMeterProvider(t)
	defer cleanup()

	e := echo.New()
	e.GET("/api/v1/items", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"hello": "world"})
	})

	// Wrap the route with the metrics middleware.
	e.Use(OTelHTTPMetricsMiddleware(recorder))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/items", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	// Read the Prometheus exposition and verify the metric series exist.
	metricsReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsRec := httptest.NewRecorder()
	telemetry.PrometheusHandler().ServeHTTP(metricsRec, metricsReq)

	body := metricsRec.Body.String()
	if !strings.Contains(body, "http_server_request_duration") {
		t.Errorf("expected http_server_request_duration in metrics output, got:\n%s", body)
	}
	if !strings.Contains(body, "http_server_request_count") {
		t.Errorf("expected http_server_request_count in metrics output, got:\n%s", body)
	}
	if !strings.Contains(body, "http_server_response_size") {
		t.Errorf("expected http_server_response_size in metrics output, got:\n%s", body)
	}
	if !strings.Contains(body, `http_route="/api/v1/items"`) {
		t.Errorf("expected http_route attribute in metrics output, got:\n%s", body)
	}
}

func TestOTelHTTPMetricsMiddleware_SkipsHealthEndpoints(t *testing.T) {
	recorder, cleanup := initTestMeterProvider(t)
	defer cleanup()

	e := echo.New()
	e.GET("/healthz", func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})
	e.Use(OTelHTTPMetricsMiddleware(recorder))

	// /healthz path: matched route is "/healthz" so the skipper should fire.
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	metricsReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsRec := httptest.NewRecorder()
	telemetry.PrometheusHandler().ServeHTTP(metricsRec, metricsReq)

	body := metricsRec.Body.String()
	// Health endpoint should not appear in the route attribute.
	if strings.Contains(body, `http_route="/healthz"`) {
		t.Errorf("healthz route should be skipped, but found in metrics:\n%s", body)
	}
}

func TestOTelHTTPMetricsMiddleware_NilInstruments_PassesThrough(t *testing.T) {
	// Recorder with nil instruments (simulates disabled state).
	recorder := &telemetry.HTTPMetricsRecorder{}

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	nextCalled := false
	next := func(c echo.Context) error {
		nextCalled = true
		return c.String(http.StatusOK, "ok")
	}

	mw := OTelHTTPMetricsMiddleware(recorder)
	handler := mw(next)

	if err := handler(c); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !nextCalled {
		t.Error("expected next handler to be called with nil-instrument recorder")
	}
}
