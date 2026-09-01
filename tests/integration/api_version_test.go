//go:build integration
// +build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/http/middleware"
	apphttp "github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/tests/integration/helpers"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// =============================================================================
// TEST: Version Header on v1 Routes
// =============================================================================

// TestAPIVersioning_V1VersionHeader verifies that requests to v1 endpoints
// receive the X-API-Version: v1 response header when version headers are enabled.
func TestAPIVersioning_V1VersionHeader(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	server := helpers.NewTestServer(t, suite)

	t.Run("v1 auth/login includes X-API-Version header", func(t *testing.T) {
		// POST to auth/login with empty body → will fail validation but middleware still runs
		rec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/auth/login", map[string]interface{}{}, "")

		// Even a failed login should have the X-API-Version header because
		// the APIVersion middleware runs before the handler.
		assert.Equal(t, "v1", rec.Header().Get("X-API-Version"),
			"v1 routes should include X-API-Version: v1 header")
	})
}

// =============================================================================
// TEST: v2 Healthz Endpoint
// =============================================================================

// TestAPIVersioning_V2Healthz verifies that /api/v2/healthz returns
// X-API-Version: v2 header and body contains "api_version": "v2".
func TestAPIVersioning_V2Healthz(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	server := helpers.NewTestServer(t, suite)

	t.Run("v2 healthz returns X-API-Version v2 header", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v2/healthz", nil, "")

		assert.Equal(t, http.StatusOK, rec.Code, "v2 healthz should return 200")
		assert.Equal(t, "v2", rec.Header().Get("X-API-Version"),
			"v2 routes should include X-API-Version: v2 header")
	})

	t.Run("v2 healthz response body contains api_version", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v2/healthz", nil, "")

		var response map[string]string
		err := json.Unmarshal(rec.Body.Bytes(), &response)
		require.NoError(t, err, "response should be valid JSON")
		assert.Equal(t, "v2", response["api_version"], "response body should contain api_version: v2")
		assert.Equal(t, "ok", response["status"], "response body should contain status: ok")
	})
}

// =============================================================================
// TEST: Deprecation Headers (RFC 8594)
// =============================================================================

// TestAPIVersioning_DeprecationHeaders verifies that when v1 is configured as deprecated
// with a sunset date and migration URL, responses include the Deprecation, Sunset, and Link headers.
func TestAPIVersioning_DeprecationHeaders(t *testing.T) {
	// Build a standalone Echo server with deprecation middleware configured.
	// This avoids modifying the global test server config.
	e := echo.New()
	e.HideBanner = true

	sunsetDate := time.Date(2027, 12, 31, 23, 59, 59, 0, time.UTC)
	deprecatedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	v1 := e.Group("/api/v1")
	v1.Use(middleware.APIVersion(middleware.APIVersionConfig{
		Version:             "v1",
		EnableVersionHeader: true,
	}))
	v1.Use(middleware.DeprecationHeaders(middleware.DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: deprecatedAt,
		SunsetDate:   sunsetDate,
		MigrationURL: "https://docs.example.com/api/v2-migration",
	}))

	v1.GET("/test", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	t.Run("deprecated v1 includes Deprecation header with unix timestamp", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code, "should return 200")
		deprecation := rec.Header().Get("Deprecation")
		assert.NotEmpty(t, deprecation, "Deprecation header should be set")
		assert.Contains(t, deprecation, "@", "Deprecation header should use @unix_timestamp format per RFC 8594")
	})

	t.Run("deprecated v1 includes Sunset header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		sunset := rec.Header().Get("Sunset")
		assert.NotEmpty(t, sunset, "Sunset header should be set")
		assert.Contains(t, sunset, "2027", "Sunset header should contain the configured sunset year")
	})

	t.Run("deprecated v1 includes Link header with migration URL", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		link := rec.Header().Get("Link")
		assert.NotEmpty(t, link, "Link header should be set")
		assert.Contains(t, link, "deprecation", "Link header should contain rel=deprecation")
		assert.Contains(t, link, "https://docs.example.com/api/v2-migration",
			"Link header should contain the migration URL")
	})
}

// =============================================================================
// TEST: Sunset Enforcement (410 Gone)
// =============================================================================

// TestAPIVersioning_SunsetEnforcement verifies that when sunset enforcement is enabled
// with a past date, v1 requests return 410 Gone with an API_SUNSET error code.
func TestAPIVersioning_SunsetEnforcement(t *testing.T) {
	// Build a standalone Echo server with sunset enforcement configured.
	pastDate := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	e := echo.New()
	e.HideBanner = true

	v1 := e.Group("/api/v1")
	v1.Use(middleware.APIVersion(middleware.APIVersionConfig{
		Version:             "v1",
		EnableVersionHeader: true,
	}))
	v1.Use(middleware.DeprecationHeaders(middleware.DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: pastDate,
		SunsetDate:   pastDate,
		MigrationURL: "https://docs.example.com/api/v2-migration",
	}))
	v1.Use(middleware.SunsetEnforcement(middleware.SunsetConfig{
		SunsetDate:    pastDate,
		MigrationURL:  "https://docs.example.com/api/v2-migration",
		EnableEnforce: true,
	}))

	v1.GET("/test", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "should not reach"})
	})

	t.Run("past sunset date returns 410 Gone", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusGone, rec.Code, "should return 410 Gone for sunset-enforced v1")
	})

	t.Run("410 response includes API_SUNSET error code", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		var env apphttp.Envelope
		err := json.Unmarshal(rec.Body.Bytes(), &env)
		require.NoError(t, err, "response should be valid JSON envelope")
		require.NotNil(t, env.Error, "response should have error field")
		assert.Equal(t, "API_SUNSET", env.Error.Code, "error code should be API_SUNSET")
		assert.Contains(t, env.Error.Message, "retired",
			"error message should mention that the API version is retired")
	})

	t.Run("410 response includes deprecation headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		// Even with 410, deprecation headers should still be present
		assert.NotEmpty(t, rec.Header().Get("Deprecation"),
			"Deprecation header should be set even with 410 response")
		assert.NotEmpty(t, rec.Header().Get("Sunset"),
			"Sunset header should be set even with 410 response")
	})
}

// =============================================================================
// TEST: CORS Expose-Headers
// =============================================================================

// TestAPIVersioning_CORSExposeHeaders verifies that CORS preflight responses
// include Access-Control-Expose-Headers with X-API-Version, Deprecation, Sunset, Link.
func TestAPIVersioning_CORSExposeHeaders(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	server := helpers.NewTestServer(t, suite)

	t.Run("CORS preflight exposes versioning headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
		req.Header.Set("Origin", "http://localhost:3000")
		req.Header.Set("Access-Control-Request-Method", "GET")
		rec := httptest.NewRecorder()
		server.Echo().ServeHTTP(rec, req)

		exposeHeaders := rec.Header().Get("Access-Control-Expose-Headers")
		assert.NotEmpty(t, exposeHeaders, "Access-Control-Expose-Headers should be set")
		assert.Contains(t, exposeHeaders, "X-API-Version",
			"CORS should expose X-API-Version")
		assert.Contains(t, exposeHeaders, "Deprecation",
			"CORS should expose Deprecation")
		assert.Contains(t, exposeHeaders, "Sunset",
			"CORS should expose Sunset")
		assert.Contains(t, exposeHeaders, "Link",
			"CORS should expose Link")
	})
}

// =============================================================================
// TEST: No Deprecation Headers by Default
// =============================================================================

// TestAPIVersioning_NoDeprecationByDefault verifies that without deprecation
// configuration, v1 responses have NO Deprecation or Sunset headers.
func TestAPIVersioning_NoDeprecationByDefault(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	// Use the default test server which has NO deprecated versions configured.
	server := helpers.NewTestServer(t, suite)

	t.Run("no Deprecation header by default", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/auth/login",
			map[string]interface{}{}, "")

		assert.Empty(t, rec.Header().Get("Deprecation"),
			"Deprecation header should NOT be set without deprecation config")
	})

	t.Run("no Sunset header by default", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/auth/login",
			map[string]interface{}{}, "")

		assert.Empty(t, rec.Header().Get("Sunset"),
			"Sunset header should NOT be set without deprecation config")
	})

	t.Run("no Link deprecation header by default", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/auth/login",
			map[string]interface{}{}, "")

		link := rec.Header().Get("Link")
		assert.NotContains(t, link, "deprecation",
			"Link header should NOT contain rel=deprecation without deprecation config")
	})

	t.Run("X-API-Version header is still set", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/auth/login",
			map[string]interface{}{}, "")

		assert.Equal(t, "v1", rec.Header().Get("X-API-Version"),
			"X-API-Version should still be v1 even without deprecation config")
	})
}
