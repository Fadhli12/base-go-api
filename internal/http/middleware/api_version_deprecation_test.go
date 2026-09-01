package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func TestDeprecationHeaders_AllHeadersSet(t *testing.T) {
	// Test case 1: All headers present when all config fields are set.
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	deprecatedAt := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	sunsetDate := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	migrationURL := "https://docs.example.com/api/v2-migration"

	mw := DeprecationHeaders(DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: deprecatedAt,
		SunsetDate:   sunsetDate,
		MigrationURL: migrationURL,
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)

	// Deprecation header uses @<unix_timestamp>
	assert.Equal(t, fmt.Sprintf("@%d", deprecatedAt.Unix()), rec.Header().Get("Deprecation"))

	// Sunset header uses RFC 1123 format
	assert.Equal(t, sunsetDate.Format(time.RFC1123), rec.Header().Get("Sunset"))

	// Link header with rel="deprecation"
	expectedLink := fmt.Sprintf("<%s>; rel=\"deprecation\"", migrationURL)
	assert.Equal(t, expectedLink, rec.Header().Get("Link"))
}

func TestDeprecationHeaders_NoSunsetDate(t *testing.T) {
	// Test case 2: No SunsetDate → only Deprecation and Link headers.
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	deprecatedAt := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

	mw := DeprecationHeaders(DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: deprecatedAt,
		SunsetDate:   time.Time{}, // zero value
		MigrationURL: "https://docs.example.com/api/v2-migration",
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)

	// Deprecation header present
	assert.Equal(t, fmt.Sprintf("@%d", deprecatedAt.Unix()), rec.Header().Get("Deprecation"))

	// Sunset header absent
	assert.Empty(t, rec.Header().Get("Sunset"))

	// Link header present
	assert.Contains(t, rec.Header().Get("Link"), "deprecation")
}

func TestDeprecationHeaders_NoMigrationURL(t *testing.T) {
	// Test case 3: Empty MigrationURL → Deprecation and Sunset headers, no Link header.
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	deprecatedAt := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
	sunsetDate := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)

	mw := DeprecationHeaders(DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: deprecatedAt,
		SunsetDate:   sunsetDate,
		MigrationURL: "",
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)

	// Deprecation header present
	assert.Equal(t, fmt.Sprintf("@%d", deprecatedAt.Unix()), rec.Header().Get("Deprecation"))

	// Sunset header present
	assert.Equal(t, sunsetDate.Format(time.RFC1123), rec.Header().Get("Sunset"))

	// Link header absent
	assert.Empty(t, rec.Header().Get("Link"))
}

func TestDeprecationHeaders_ZeroDeprecatedAt(t *testing.T) {
	// Test case 5: DeprecatedAt is zero → Deprecation header set to "true".
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	mw := DeprecationHeaders(DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: time.Time{}, // zero value
		MigrationURL: "https://docs.example.com/api/v2-migration",
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)

	// Deprecation header falls back to "true" per RFC 8594 Section 2
	assert.Equal(t, "true", rec.Header().Get("Deprecation"))

	// Link header still present
	assert.Contains(t, rec.Header().Get("Link"), "deprecation")
}

func TestDeprecationHeaders_SunsetRFC1123Format(t *testing.T) {
	// Test case 6: SunsetDate formatting uses RFC 1123 format.
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	sunsetDate := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)

	mw := DeprecationHeaders(DeprecationConfig{
		Version:    "v1",
		SunsetDate: sunsetDate,
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)

	// Verify Sunset header uses RFC 1123 format
	sunsetHeader := rec.Header().Get("Sunset")
	assert.NotEmpty(t, sunsetHeader)

	// RFC 1123 format should start with day-of-week abbreviation
	// e.g., "Thu, 31 Dec 2026 23:59:59 GMT"
	assert.True(t, strings.HasPrefix(sunsetHeader, "Mon") ||
		strings.HasPrefix(sunsetHeader, "Tue") ||
		strings.HasPrefix(sunsetHeader, "Wed") ||
		strings.HasPrefix(sunsetHeader, "Thu") ||
		strings.HasPrefix(sunsetHeader, "Fri") ||
		strings.HasPrefix(sunsetHeader, "Sat") ||
		strings.HasPrefix(sunsetHeader, "Sun"),
		"Sunset header should be in RFC 1123 format, got: %s", sunsetHeader)

	// Verify the date round-trips correctly via RFC 1123 parsing
	parsed, parseErr := time.Parse(time.RFC1123, sunsetHeader)
	assert.NoError(t, parseErr, "Sunset header should be parseable as RFC 1123")
	assert.True(t, parsed.Equal(sunsetDate), "Parsed date should equal original sunset date")
}

func TestDeprecationHeaders_HeadersSetBeforeHandler(t *testing.T) {
	// Verify headers are set BEFORE calling next handler (so they appear on error responses too).
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	deprecatedAt := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

	mw := DeprecationHeaders(DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: deprecatedAt,
	})

	handler := mw(func(c echo.Context) error {
		// Handler should see deprecation headers already set
		assert.NotEmpty(t, c.Response().Header().Get("Deprecation"))
		return c.String(http.StatusOK, "OK")
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)
	assert.NotEmpty(t, rec.Header().Get("Deprecation"))
}

func TestDeprecationHeaders_DeprecationUnixTimestamp(t *testing.T) {
	// Verify Deprecation header uses correct Unix timestamp format.
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	deprecatedAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	mw := DeprecationHeaders(DeprecationConfig{
		Version:      "v1",
		DeprecatedAt: deprecatedAt,
	})

	handler := mw(func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)

	// Deprecation header should be @<unix_timestamp>
	deprecationHeader := rec.Header().Get("Deprecation")
	assert.True(t, strings.HasPrefix(deprecationHeader, "@"), "Deprecation header should start with @")
	assert.Equal(t, "@1735689600", deprecationHeader, "Deprecation header should be @<unix_timestamp>")
}
