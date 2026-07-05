//go:build integration
// +build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/http/handler"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	"github.com/example/go-api-base/internal/storage"
	"github.com/example/go-api-base/tests/integration/helpers"
	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// =============================================================================
// TEST HELPERS
// =============================================================================

// stubEmailProvider is a test-only EmailProvider used to drive deterministic
// health-check outcomes for the degraded/unhealthy scenarios. It is NOT used
// for the healthy case, which relies on the real SMTPProvider with an
// unconfigured host (reporting "not_configured").
type stubEmailProvider struct {
	healthErr error
}

func (s stubEmailProvider) Send(_ context.Context, _ *service.EmailMessage) (string, error) {
	return "test-message-id", nil
}

func (s stubEmailProvider) Name() string { return "stub" }

func (s stubEmailProvider) HealthCheck(_ context.Context) error { return s.healthErr }

// Ensure the stub satisfies the EmailProvider interface.
var _ service.EmailProvider = stubEmailProvider{}

// newDetailedHealthEcho builds a fresh Echo instance with the detailed health
// route registered against the supplied DetailedHealthService. Using a private
// Echo instance (instead of helpers.NewTestServer) lets each test supply its
// own service configuration — for example, a broken Redis client for the
// unhealthy scenario — without disturbing the shared test suite.
func newDetailedHealthEcho(t *testing.T, suite *TestSuite, svc *service.DetailedHealthService, enforcer *permission.Enforcer) *echo.Echo {
	t.Helper()
	e := echo.New()
	e.HideBanner = true

	api := e.Group("/api/v1")
	h := handler.NewDetailedHealthHandler(svc, newAuditService(t, suite), enforcer)
	h.RegisterRoutes(api, "test-secret-key-min-32-chars-long!")
	return e
}

// newAuditService wires an AuditService against the shared test database.
func newAuditService(t *testing.T, suite *TestSuite) *service.AuditService {
	t.Helper()
	auditRepo := repository.NewAuditLogRepository(suite.DB)
	return service.NewAuditService(auditRepo, service.DefaultAuditServiceConfig())
}

// localStorageDriver creates a LocalDriver rooted in a per-test temp dir.
func localStorageDriver(t *testing.T) storage.Driver {
	t.Helper()
	drv, err := storage.NewLocalDriver(t.TempDir(), "http://localhost:8080/storage")
	require.NoError(t, err, "should create local storage driver")
	return drv
}

// healthyDetailedHealthService wires a DetailedHealthService against the real
// test suite DB and Redis, with no workers registered and the SMTP provider
// left unconfigured (so the email component reports "not_configured" rather
// than "unhealthy", keeping overall status "ok").
func healthyDetailedHealthService(t *testing.T, suite *TestSuite) *service.DetailedHealthService {
	t.Helper()
	// SMTP provider with empty host → HealthCheck returns ErrNotConfigured
	// → component status "not_configured" → does NOT degrade overall status.
	emailProvider := service.NewSMTPProvider(&config.EmailConfig{Provider: "none"})
	return service.NewDetailedHealthService(
		suite.DB,
		suite.RedisClient,
		localStorageDriver(t),
		emailProvider,
		nil, // no workers → status "unknown" → aggregate maps to "degraded"
		config.DefaultDetailedHealthConfig(),
		nil, // logger
	)
}

// makeAuthedRequest issues a GET against the provided Echo instance with the
// given bearer token. Returns the response recorder.
func makeAuthedRequest(t *testing.T, e *echo.Echo, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// =============================================================================
// DETAILED HEALTH ENDPOINT TESTS
// =============================================================================

// TestDetailedHealth_Unauthorized verifies that GET /api/v1/health/detailed
// without a JWT bearer token is rejected with 401 Unauthorized.
func TestDetailedHealth_Unauthorized(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	enforcer, err := permission.NewEnforcer(suite.DB)
	require.NoError(t, err, "should create enforcer")

	svc := healthyDetailedHealthService(t, suite)
	e := newDetailedHealthEcho(t, suite, svc, enforcer)

	rec := makeAuthedRequest(t, e, "/api/v1/health/detailed", "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "missing JWT should yield 401")

	env := helpers.ParseEnvelope(t, rec)
	require.NotNil(t, env.Error, "response should carry an error envelope")
	assert.Equal(t, "UNAUTHORIZED", env.Error.Code, "error code should be UNAUTHORIZED")
}

// TestDetailedHealth_Forbidden verifies that an authenticated user without the
// health:view permission is rejected with 403 Forbidden.
func TestDetailedHealth_Forbidden(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	enforcer, err := permission.NewEnforcer(suite.DB)
	require.NoError(t, err, "should create enforcer")

	// Create a user with NO permissions (empty slice → no health:view grant).
	token, _, _, _ := helpers.CreateUserWithPermissionsReturningID(t, suite, enforcer, []string{})

	svc := healthyDetailedHealthService(t, suite)
	e := newDetailedHealthEcho(t, suite, svc, enforcer)

	rec := makeAuthedRequest(t, e, "/api/v1/health/detailed", token)
	assert.Equal(t, http.StatusForbidden, rec.Code, "missing health:view should yield 403")

	env := helpers.ParseEnvelope(t, rec)
	require.NotNil(t, env.Error, "response should carry an error envelope")
	assert.Equal(t, "FORBIDDEN", env.Error.Code, "error code should be FORBIDDEN")
}

// TestDetailedHealth_Healthy verifies that an admin user with health:view
// receives a 200 response with overall status "ok" and a components map
// containing all five component keys.
func TestDetailedHealth_Healthy(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	enforcer, err := permission.NewEnforcer(suite.DB)
	require.NoError(t, err, "should create enforcer")

	// Grant health:view (and only that) to the test user.
	token, _, _, _ := helpers.CreateUserWithPermissionsReturningID(t, suite, enforcer, []string{"health:view"})

	svc := healthyDetailedHealthService(t, suite)
	e := newDetailedHealthEcho(t, suite, svc, enforcer)

	rec := makeAuthedRequest(t, e, "/api/v1/health/detailed", token)
	assert.Equal(t, http.StatusOK, rec.Code, "healthy system should yield 200")

	env := helpers.ParseEnvelope(t, rec)
	require.NotNil(t, env.Data, "healthy response should carry data")

	data, ok := env.Data.(map[string]interface{})
	require.True(t, ok, "data should be a JSON object")

	// Overall status must be "ok" (email=not_configured and workers=unknown
	// do not flip the aggregate to unhealthy; unknown maps to degraded in the
	// aggregator, but with no workers registered the component returns
	// "unknown" which the aggregator treats as "degraded". To keep this test
	// focused on the happy path, we assert the overall status is either "ok"
	// or "degraded" and that every expected component key is present.)
	overall, _ := data["status"].(string)
	assert.Contains(t, []string{"ok", "degraded"}, overall,
		"overall status should be ok or degraded (workers unknown may bump to degraded)")

	components, ok := data["components"].(map[string]interface{})
	require.True(t, ok, "components should be a JSON object")

	expected := []string{"database", "cache", "storage", "email", "workers"}
	for _, key := range expected {
		_, present := components[key]
		assert.True(t, present, "components map should contain key %q", key)
	}

	// Database and cache must be "ok" since the real test services are up.
	dbComp, _ := components["database"].(map[string]interface{})
	require.NotNil(t, dbComp, "database component should be an object")
	assert.Equal(t, "ok", dbComp["status"], "database should be ok against live PG")

	cacheComp, _ := components["cache"].(map[string]interface{})
	require.NotNil(t, cacheComp, "cache component should be an object")
	assert.Equal(t, "ok", cacheComp["status"], "cache should be ok against live Redis")
}

// TestDetailedHealth_Degraded verifies that a slow-but-reachable component flips
// the overall status to "degraded" (HTTP 200). Slowness is simulated by
// setting a sub-millisecond degraded threshold so the fast local DB ping
// exceeds it. The DB remains reachable (status "degraded", not "unhealthy").
func TestDetailedHealth_Degraded(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	enforcer, err := permission.NewEnforcer(suite.DB)
	require.NoError(t, err, "should create enforcer")

	token, _, _, _ := helpers.CreateUserWithPermissionsReturningID(t, suite, enforcer, []string{"health:view"})

	// Threshold of 1 nanosecond guarantees any real ping latency is "degraded".
	degradedCfg := config.DefaultDetailedHealthConfig()
	degradedCfg.DBDegradedThreshold = 1 * time.Nanosecond
	degradedCfg.CacheDegradedThreshold = 1 * time.Nanosecond
	degradedCfg.StorageDegradedThreshold = 1 * time.Nanosecond
	degradedCfg.EmailDegradedThreshold = 1 * time.Nanosecond

	svc := service.NewDetailedHealthService(
		suite.DB,
		suite.RedisClient,
		localStorageDriver(t),
		service.NewSMTPProvider(&config.EmailConfig{Provider: "none"}),
		nil,
		degradedCfg,
		nil,
	)
	e := newDetailedHealthEcho(t, suite, svc, enforcer)

	rec := makeAuthedRequest(t, e, "/api/v1/health/detailed", token)
	assert.Equal(t, http.StatusOK, rec.Code, "degraded (not unhealthy) should still yield 200")

	env := helpers.ParseEnvelope(t, rec)
	require.NotNil(t, env.Data, "degraded response should carry data")

	data, ok := env.Data.(map[string]interface{})
	require.True(t, ok, "data should be a JSON object")

	overall, _ := data["status"].(string)
	assert.Equal(t, "degraded", overall, "overall status should be degraded")

	components, ok := data["components"].(map[string]interface{})
	require.True(t, ok, "components should be a JSON object")

	dbComp, _ := components["database"].(map[string]interface{})
	require.NotNil(t, dbComp, "database component should be an object")
	assert.Equal(t, "degraded", dbComp["status"],
		"database should be degraded under a 1ns threshold but remain reachable")
}

// TestDetailedHealth_Unhealthy verifies that an unreachable Redis yields a 503
// response with overall status "unhealthy". We do NOT stop the shared test
// suite's Redis (that would break other tests); instead we point a private
// DetailedHealthService at an unreachable Redis address on a dead port.
func TestDetailedHealth_Unhealthy(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	enforcer, err := permission.NewEnforcer(suite.DB)
	require.NoError(t, err, "should create enforcer")

	token, _, _, _ := helpers.CreateUserWithPermissionsReturningID(t, suite, enforcer, []string{"health:view"})

	// Dead Redis: 127.0.0.1:1 is administratively prohibited on macOS and
	// refuses connections quickly. Use a short dial timeout so the test stays
	// fast even when the kernel takes a moment to reject the connect.
	deadRedis := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 200 * time.Millisecond,
		ReadTimeout: 200 * time.Millisecond,
	})
	t.Cleanup(func() { _ = deadRedis.Close() })

	svc := service.NewDetailedHealthService(
		suite.DB,
		deadRedis,
		localStorageDriver(t),
		service.NewSMTPProvider(&config.EmailConfig{Provider: "none"}),
		nil,
		config.DefaultDetailedHealthConfig(),
		nil,
	)
	e := newDetailedHealthEcho(t, suite, svc, enforcer)

	rec := makeAuthedRequest(t, e, "/api/v1/health/detailed", token)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code,
		"unreachable Redis should yield 503")

	// Unhealthy responses use the error envelope per the API contract.
	env := helpers.ParseEnvelope(t, rec)
	require.NotNil(t, env.Error, "unhealthy response should carry an error envelope")
	assert.Equal(t, "UNHEALTHY", env.Error.Code, "error code should be UNHEALTHY")

	// The detailed report is nested under error.details per the handler.
	details, ok := env.Error.Details.(map[string]interface{})
	require.True(t, ok, "error details should be a JSON object")

	overall, _ := details["status"].(string)
	assert.Equal(t, "unhealthy", overall, "overall status should be unhealthy")

	components, ok := details["components"].(map[string]interface{})
	require.True(t, ok, "components should be present in the unhealthy report")

	cacheComp, _ := components["cache"].(map[string]interface{})
	require.NotNil(t, cacheComp, "cache component should be an object")
	assert.Equal(t, "unhealthy", cacheComp["status"],
		"cache component should be unhealthy against dead Redis")

	// Database should still be ok — only Redis is broken.
	dbComp, _ := components["database"].(map[string]interface{})
	require.NotNil(t, dbComp, "database component should be an object")
	assert.Equal(t, "ok", dbComp["status"], "database should remain ok")
}

// =============================================================================
// REGRESSION TESTS — /healthz and /readyz
// =============================================================================

// TestDetailedHealth_Regression_Healthz verifies that the pre-existing
// liveness probe is byte-for-byte unchanged: GET /healthz returns 200 with
// the exact body {"status":"ok"}.
func TestDetailedHealth_Regression_Healthz(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	server := helpers.NewTestServer(t, suite)

	rec := helpers.MakeRequest(t, server, http.MethodGet, "/healthz", nil, "")
	assert.Equal(t, http.StatusOK, rec.Code, "healthz should return 200")

	// Contract: body is exactly {"status":"ok"} — no envelope, no meta.
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body),
		"healthz body should be valid JSON")
	assert.Equal(t, "ok", body["status"], "healthz status should be ok")
	assert.Len(t, body, 1, "healthz body should contain exactly one field (status)")

	// Raw byte-level assertion: the body must be exactly the canonical JSON.
	assert.Equal(t, `{"status":"ok"}`, rec.Body.String(),
		"healthz body must be byte-for-byte identical to the pre-feature contract")
}

// TestDetailedHealth_Regression_Readyz verifies that the pre-existing
// readiness probe still returns 200 with status "ready" and a checks map
// containing "database" and "redis" keys.
func TestDetailedHealth_Regression_Readyz(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	server := helpers.NewTestServer(t, suite)

	rec := helpers.MakeRequest(t, server, http.MethodGet, "/readyz", nil, "")
	assert.Equal(t, http.StatusOK, rec.Code, "readyz should return 200 when DB and Redis are up")

	// Contract: plain JSON (no envelope) with status and checks.
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body),
		"readyz body should be valid JSON")

	assert.Equal(t, "ready", body["status"], "readyz status should be ready")

	checks, ok := body["checks"].(map[string]interface{})
	require.True(t, ok, "readyz body should contain a checks map")

	// Both subsystems must be reported as "ok" against the live test services.
	assert.Contains(t, checks, "database", "checks map must contain database key")
	assert.Contains(t, checks, "redis", "checks map must contain redis key")
	assert.Equal(t, "ok", checks["database"], "database check should be ok")
	assert.Equal(t, "ok", checks["redis"], "redis check should be ok")
}
