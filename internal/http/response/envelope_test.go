package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func TestMeta_APIVersionField(t *testing.T) {
	t.Run("APIVersion is included when set", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("api_version", "v2")

		meta := &Meta{
			RequestID:  "req-123",
			Timestamp:  "2026-05-19T10:00:00Z",
			APIVersion: "v2",
		}

		data, err := json.Marshal(meta)
		assert.NoError(t, err)
		assert.Contains(t, string(data), `"api_version":"v2"`)
	})

	t.Run("APIVersion is omitted when empty (omitempty)", func(t *testing.T) {
		meta := &Meta{
			RequestID: "req-123",
			Timestamp: "2026-05-19T10:00:00Z",
		}

		data, err := json.Marshal(meta)
		assert.NoError(t, err)
		assert.NotContains(t, string(data), "api_version")
	})
}

func TestSuccessWithContext_PopulatesAPIVersion(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("api_version", "v1")

	envelope := SuccessWithContext(c, map[string]string{"name": "test"})

	assert.Equal(t, "v1", envelope.Meta.APIVersion)
	assert.Equal(t, "v1", GetAPIVersionFromContext(c))
}

func TestErrorWithContext_PopulatesAPIVersion(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("api_version", "v2")

	envelope := ErrorWithContext(c, "NOT_FOUND", "resource not found")

	assert.Equal(t, "v2", envelope.Meta.APIVersion)
	assert.Equal(t, "NOT_FOUND", envelope.Error.Code)
}

func TestErrorWithContextAndDetails_PopulatesAPIVersion(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v2/resources", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("api_version", "v2")

	envelope := ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", "field required")

	assert.Equal(t, "v2", envelope.Meta.APIVersion)
	assert.Equal(t, "VALIDATION_ERROR", envelope.Error.Code)
	assert.Equal(t, "field required", envelope.Error.Details)
}

func TestGetAPIVersionFromContext_Default(t *testing.T) {
	t.Run("returns v1 when no version in context", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		version := GetAPIVersionFromContext(c)
		assert.Equal(t, "v1", version)
	})

	t.Run("returns version when set in context", func(t *testing.T) {
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("api_version", "v2")

		version := GetAPIVersionFromContext(c)
		assert.Equal(t, "v2", version)
	})
}

func TestSuccess_NoAPIVersion(t *testing.T) {
	t.Run("Success without context has empty APIVersion", func(t *testing.T) {
		envelope := Success(map[string]string{"name": "test"})
		// When using Success() (without context), APIVersion is empty string
		// and omitempty ensures it's not in JSON output
		assert.Empty(t, envelope.Meta.APIVersion)
	})
}
