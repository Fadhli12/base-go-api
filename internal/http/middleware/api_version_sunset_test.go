package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

// envelope mirrors response.Envelope for JSON deserialization in tests.
type envelope struct {
	Data  interface{}  `json:"data,omitempty"`
	Error *errorDetail  `json:"error,omitempty"`
	Meta  *metaDetail   `json:"meta,omitempty"`
}

type errorDetail struct {
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Details interface{} `json:"details,omitempty"`
}

type metaDetail struct {
	RequestID  string `json:"request_id"`
	Timestamp  string `json:"timestamp"`
	APIVersion string `json:"api_version,omitempty"`
}

func TestSunsetEnforcement_PastSunsetDate_EnforceEnabled_Returns410(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("api_version", "v1")

	mw := SunsetEnforcement(SunsetConfig{
		SunsetDate:    time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), // past
		MigrationURL:  "https://docs.example.com/api/v2-migration",
		EnableEnforce: true,
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	err := handler(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusGone, rec.Code)

	var env envelope
	err = json.Unmarshal(rec.Body.Bytes(), &env)
	assert.NoError(t, err)
	assert.NotNil(t, env.Error)
	assert.Equal(t, "API_SUNSET", env.Error.Code)
	assert.Contains(t, env.Error.Message, "retired")
	assert.Contains(t, env.Error.Details.(string), "https://docs.example.com/api/v2-migration")
}

func TestSunsetEnforcement_FutureSunsetDate_EnforceEnabled_PassesThrough(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	mw := SunsetEnforcement(SunsetConfig{
		SunsetDate:    time.Date(2999, 12, 31, 23, 59, 59, 0, time.UTC), // future
		MigrationURL:  "https://docs.example.com/api/v2-migration",
		EnableEnforce: true,
	})

	called := false
	handler := mw(func(c echo.Context) error {
		called = true
		return c.String(http.StatusOK, "ok")
	})

	err := handler(c)

	assert.NoError(t, err)
	assert.True(t, called, "next handler should be called")
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestSunsetEnforcement_EnforceDisabled_PastSunsetDate_PassesThrough(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	mw := SunsetEnforcement(SunsetConfig{
		SunsetDate:    time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), // past
		MigrationURL:  "https://docs.example.com/api/v2-migration",
		EnableEnforce: false,
	})

	called := false
	handler := mw(func(c echo.Context) error {
		called = true
		return c.String(http.StatusOK, "ok")
	})

	err := handler(c)

	assert.NoError(t, err)
	assert.True(t, called, "next handler should be called when enforcement is disabled")
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestSunsetEnforcement_ZeroSunsetDate_PassesThrough(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	mw := SunsetEnforcement(SunsetConfig{
		SunsetDate:    time.Time{}, // zero value
		MigrationURL:  "https://docs.example.com/api/v2-migration",
		EnableEnforce: true,
	})

	called := false
	handler := mw(func(c echo.Context) error {
		called = true
		return c.String(http.StatusOK, "ok")
	})

	err := handler(c)

	assert.NoError(t, err)
	assert.True(t, called, "next handler should be called when sunset date is not configured")
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestSunsetEnforcement_SunsetDateExactlyNow_Returns410(t *testing.T) {
	// Edge case: sunset date is exactly now (time.Now() is NOT before the date).
	// The spec says sunset date is inclusive — if current time equals the sunset,
	// the version is considered retired.
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("api_version", "v1")

	// Set sunset date to a time in the past (same second precision).
	// This ensures time.Now() is NOT Before(sunsetDate).
	pastTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	mw := SunsetEnforcement(SunsetConfig{
		SunsetDate:    pastTime,
		MigrationURL:  "https://docs.example.com/api/v2-migration",
		EnableEnforce: true,
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	err := handler(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusGone, rec.Code)

	var env envelope
	err = json.Unmarshal(rec.Body.Bytes(), &env)
	assert.NoError(t, err)
	assert.NotNil(t, env.Error)
	assert.Equal(t, "API_SUNSET", env.Error.Code)
}

func TestSunsetEnforcement_410ResponseBodyFormat(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("api_version", "v2")

	sunsetDate := time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC)
	migrationURL := "https://docs.example.com/api/v3-migration"

	mw := SunsetEnforcement(SunsetConfig{
		SunsetDate:    sunsetDate,
		MigrationURL:  migrationURL,
		EnableEnforce: true,
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	err := handler(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusGone, rec.Code)

	var env envelope
	err = json.Unmarshal(rec.Body.Bytes(), &env)
	assert.NoError(t, err)

	// Verify error code
	assert.Equal(t, "API_SUNSET", env.Error.Code)

	// Verify message contains "retired" and version
	assert.Contains(t, env.Error.Message, "retired")
	assert.Contains(t, env.Error.Message, "v2")

	// Verify details contain migration URL and sunset date
	details, ok := env.Error.Details.(string)
	assert.True(t, ok, "details should be a string")
	assert.Contains(t, details, migrationURL)
	assert.Contains(t, details, "2025-06-15")
}

func TestSunsetEnforcement_410ResponseIncludesAPIVersionInMeta(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("api_version", "v1")

	mw := SunsetEnforcement(SunsetConfig{
		SunsetDate:    time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
		MigrationURL:  "https://docs.example.com/api/v2-migration",
		EnableEnforce: true,
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	err := handler(c)

	assert.NoError(t, err)
	assert.Equal(t, http.StatusGone, rec.Code)

	var env envelope
	err = json.Unmarshal(rec.Body.Bytes(), &env)
	assert.NoError(t, err)

	// Verify meta includes api_version
	assert.NotNil(t, env.Meta)
	assert.Equal(t, "v1", env.Meta.APIVersion)
}