package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func TestAPIVersion_SetsContextValue(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	mw := APIVersion(APIVersionConfig{
		Version:             "v1",
		EnableVersionHeader: false,
	})

	called := false
	handler := mw(func(c echo.Context) error {
		called = true
		val := c.Get("api_version")
		assert.Equal(t, "v1", val)
		return nil
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)
	assert.True(t, called)
}

func TestAPIVersion_SetsResponseHeaderWhenEnabled(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	mw := APIVersion(APIVersionConfig{
		Version:             "v2",
		EnableVersionHeader: true,
	})

	handler := mw(func(c echo.Context) error {
		return nil
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)
	assert.Equal(t, "v2", rec.Header().Get("X-API-Version"))
}

func TestAPIVersion_DoesNotSetResponseHeaderWhenDisabled(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	mw := APIVersion(APIVersionConfig{
		Version:             "v1",
		EnableVersionHeader: false,
	})

	handler := mw(func(c echo.Context) error {
		return nil
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)
	assert.Empty(t, rec.Header().Get("X-API-Version"))
}

func TestGetAPIVersion_ReturnsVersionFromContext(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	c.Set("api_version", "v2")

	result := GetAPIVersion(c)
	assert.Equal(t, "v2", result)
}

func TestGetAPIVersion_ReturnsDefaultWhenNotSet(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	result := GetAPIVersion(c)
	assert.Equal(t, "v1", result)
}

func TestGetAPIVersion_ReturnsDefaultWhenEmpty(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	c.Set("api_version", "")

	result := GetAPIVersion(c)
	assert.Equal(t, "v1", result)
}

func TestAPIVersion_WorksWithV1(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	mw := APIVersion(APIVersionConfig{
		Version:             "v1",
		EnableVersionHeader: true,
	})

	handler := mw(func(c echo.Context) error {
		return nil
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)
	assert.Equal(t, "v1", c.Get("api_version"))
	assert.Equal(t, "v1", rec.Header().Get("X-API-Version"))
}

func TestAPIVersion_WorksWithV2(t *testing.T) {
	e := echo.New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	mw := APIVersion(APIVersionConfig{
		Version:             "v2",
		EnableVersionHeader: true,
	})

	handler := mw(func(c echo.Context) error {
		return nil
	})

	c := e.NewContext(req, rec)
	err := handler(c)

	assert.NoError(t, err)
	assert.Equal(t, "v2", c.Get("api_version"))
	assert.Equal(t, "v2", rec.Header().Get("X-API-Version"))
}
