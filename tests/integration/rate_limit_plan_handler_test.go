//go:build integration
// +build integration

package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/go-api-base/tests/integration/helpers"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rateLimitPlanTestCleanup holds the IDs of rate limit plans created during tests
// so they can be cleaned up if needed (though SetupTest truncates all tables).

// createRateLimitPlanWithPerms creates a user with rate_limit_plan:view and rate_limit_plan:manage permissions.
func createRateLimitPlanUser(t *testing.T, suite *TestSuite, server *helpers.Server) string {
	t.Helper()
	token, _ := helpers.CreateUserWithPermissions(t, suite, server.Enforcer(), []string{
		"rate_limit_plan:view",
		"rate_limit_plan:manage",
	})
	return token
}

// createRateLimitPlanViewOnlyUser creates a user with only rate_limit_plan:view permission.
func createRateLimitPlanViewOnlyUser(t *testing.T, suite *TestSuite, server *helpers.Server) string {
	t.Helper()
	token, _ := helpers.CreateUserWithPermissions(t, suite, server.Enforcer(), []string{
		"rate_limit_plan:view",
	})
	return token
}

// createRateLimitPlan creates a rate limit plan via the API and returns the response data.
func createRateLimitPlan(t *testing.T, server *helpers.Server, token string, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	return helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/rate-limit-plans", body, token)
}

// TestRateLimitPlanHandler_Create tests POST /api/v1/rate-limit-plans.
func TestRateLimitPlanHandler_Create(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("create plan successfully", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		body := map[string]interface{}{
			"name":                "starter",
			"requests_per_window": 200,
			"window_seconds":      3600,
			"is_unlimited":        false,
		}

		rec := createRateLimitPlan(t, server, token, body)
		assert.Equal(t, http.StatusCreated, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		assert.Equal(t, "starter", data["name"])
		assert.Equal(t, float64(200), data["requests_per_window"])
		assert.Equal(t, float64(3600), data["window_seconds"])
		assert.False(t, data["is_system"].(bool))
		assert.False(t, data["is_unlimited"].(bool))
		assert.NotEmpty(t, data["id"])
	})

	t.Run("create unlimited plan", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		body := map[string]interface{}{
			"name":                "enterprise-custom",
			"requests_per_window": 0,
			"window_seconds":      0,
			"is_unlimited":        true,
		}

		rec := createRateLimitPlan(t, server, token, body)
		assert.Equal(t, http.StatusCreated, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		data := env.Data.(map[string]interface{})
		assert.Equal(t, "enterprise-custom", data["name"])
		assert.True(t, data["is_unlimited"].(bool))
	})

	t.Run("create plan with duplicate name returns 409", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		uniqueBody := map[string]interface{}{
			"name":                "test-dup-plan",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}
		rec1 := createRateLimitPlan(t, server, token, uniqueBody)
		assert.Equal(t, http.StatusCreated, rec1.Code)

		// Second create with same name should fail
		rec2 := createRateLimitPlan(t, server, token, uniqueBody)
		assert.Equal(t, http.StatusConflict, rec2.Code)

		env := helpers.ParseEnvelope(t, rec2)
		require.NotNil(t, env.Error)
		assert.Equal(t, "CONFLICT", env.Error.Code)
	})

	t.Run("create plan with invalid name returns error", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		body := map[string]interface{}{
			"name":                "Invalid Name!",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}

		rec := createRateLimitPlan(t, server, token, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Error)
		assert.Equal(t, "VALIDATION_ERROR", env.Error.Code)
	})

	t.Run("create plan without permission returns 403", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		// Create user with only view permission
		token := createRateLimitPlanViewOnlyUser(t, suite, server)

		body := map[string]interface{}{
			"name":                "should-fail",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}

		rec := createRateLimitPlan(t, server, token, body)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("create plan without auth returns 401", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)

		body := map[string]interface{}{
			"name":                "no-auth",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}

		rec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/rate-limit-plans", body, "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("create unlimited plan with non-zero limits returns validation error", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		body := map[string]interface{}{
			"name":                "inconsistent-unlimited",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        true,
		}

		rec := createRateLimitPlan(t, server, token, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Error)
		assert.Equal(t, "VALIDATION_ERROR", env.Error.Code)
	})
}

// TestRateLimitPlanHandler_List tests GET /api/v1/rate-limit-plans.
func TestRateLimitPlanHandler_List(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("list plans includes system plans", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanViewOnlyUser(t, suite, server)

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans?page=1&page_size=20", nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		plans := data["data"].([]interface{})
		// Should include the 3 seeded system plans (free, pro, enterprise)
		assert.GreaterOrEqual(t, len(plans), 3, "should have at least 3 system plans")
	})

	t.Run("list with pagination", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		// Create additional plans
		for i := 0; i < 5; i++ {
			body := map[string]interface{}{
				"name":                fmt.Sprintf("test-plan-%d", i),
				"requests_per_window": 100 * (i + 1),
				"window_seconds":      60,
				"is_unlimited":        false,
			}
			rec := createRateLimitPlan(t, server, token, body)
			require.Equal(t, http.StatusCreated, rec.Code)
		}

		// List all
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans?page=1&page_size=100", nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)
		env := helpers.ParseEnvelope(t, rec)
		data := env.Data.(map[string]interface{})
		total := data["total"].(float64)
		assert.GreaterOrEqual(t, total, float64(8)) // 3 system + 5 custom

		// List first page with small page size
		rec2 := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans?page=1&page_size=2", nil, token)
		assert.Equal(t, http.StatusOK, rec2.Code)
		env2 := helpers.ParseEnvelope(t, rec2)
		data2 := env2.Data.(map[string]interface{})
		plans2 := data2["data"].([]interface{})
		assert.LessOrEqual(t, len(plans2), 2)
	})
}

// TestRateLimitPlanHandler_GetByID tests GET /api/v1/rate-limit-plans/:id.
func TestRateLimitPlanHandler_GetByID(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("get plan by ID", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanViewOnlyUser(t, suite, server)

		// Get the seeded "free" plan by its known UUID
		freePlanID := "a0000000-0000-0000-0000-000000000001"
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans/"+freePlanID, nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		assert.Equal(t, "free", data["name"])
		assert.Equal(t, float64(100), data["requests_per_window"])
		assert.Equal(t, float64(60), data["window_seconds"])
		assert.True(t, data["is_system"].(bool))
		assert.False(t, data["is_unlimited"].(bool))
	})

	t.Run("get plan with invalid ID returns 400", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanViewOnlyUser(t, suite, server)

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans/not-a-uuid", nil, token)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("get non-existent plan returns 404", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanViewOnlyUser(t, suite, server)

		nonExistentID := uuid.New().String()
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans/"+nonExistentID, nil, token)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

// TestRateLimitPlanHandler_Update tests PUT /api/v1/rate-limit-plans/:id.
func TestRateLimitPlanHandler_Update(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("update plan successfully", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		// Create a plan first
		createBody := map[string]interface{}{
			"name":                "updatable-plan",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}
		createRec := createRateLimitPlan(t, server, token, createBody)
		require.Equal(t, http.StatusCreated, createRec.Code)
		createEnv := helpers.ParseEnvelope(t, createRec)
		createData := createEnv.Data.(map[string]interface{})
		planID := createData["id"].(string)

		// Update it
		updateBody := map[string]interface{}{
			"name":                "updated-plan",
			"requests_per_window": 200,
			"window_seconds":      120,
		}
		updateRec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/rate-limit-plans/"+planID, updateBody, token)
		assert.Equal(t, http.StatusOK, updateRec.Code)

		updateEnv := helpers.ParseEnvelope(t, updateRec)
		updateData := updateEnv.Data.(map[string]interface{})
		assert.Equal(t, "updated-plan", updateData["name"])
		assert.Equal(t, float64(200), updateData["requests_per_window"])
		assert.Equal(t, float64(120), updateData["window_seconds"])
	})

	t.Run("update plan to unlimited", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		// Create a limited plan
		createBody := map[string]interface{}{
			"name":                "limited-to-unlimited",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}
		createRec := createRateLimitPlan(t, server, token, createBody)
		require.Equal(t, http.StatusCreated, createRec.Code)
		createEnv := helpers.ParseEnvelope(t, createRec)
		createData := createEnv.Data.(map[string]interface{})
		planID := createData["id"].(string)

		// Update to unlimited
		isUnlimited := true
		updateBody := map[string]interface{}{
			"is_unlimited": isUnlimited,
		}
		updateRec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/rate-limit-plans/"+planID, updateBody, token)
		assert.Equal(t, http.StatusOK, updateRec.Code)

		updateEnv := helpers.ParseEnvelope(t, updateRec)
		updateData := updateEnv.Data.(map[string]interface{})
		assert.True(t, updateData["is_unlimited"].(bool))
		assert.Equal(t, float64(0), updateData["requests_per_window"])
		assert.Equal(t, float64(0), updateData["window_seconds"])
	})

	t.Run("update plan with duplicate name returns 409", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		// Create two plans
		body1 := map[string]interface{}{
			"name":                "plan-a",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}
		createRec1 := createRateLimitPlan(t, server, token, body1)
		require.Equal(t, http.StatusCreated, createRec1.Code)

		body2 := map[string]interface{}{
			"name":                "plan-b",
			"requests_per_window": 200,
			"window_seconds":      120,
			"is_unlimited":        false,
		}
		createRec2 := createRateLimitPlan(t, server, token, body2)
		require.Equal(t, http.StatusCreated, createRec2.Code)
		createEnv2 := helpers.ParseEnvelope(t, createRec2)
		createData2 := createEnv2.Data.(map[string]interface{})
		planID2 := createData2["id"].(string)

		// Try to update plan-b's name to plan-a's name
		updateBody := map[string]interface{}{
			"name": "plan-a",
		}
		updateRec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/rate-limit-plans/"+planID2, updateBody, token)
		assert.Equal(t, http.StatusConflict, updateRec.Code)

		env := helpers.ParseEnvelope(t, updateRec)
		require.NotNil(t, env.Error)
		assert.Equal(t, "CONFLICT", env.Error.Code)
	})

	t.Run("update system plan returns forbidden or succeeds", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		// Try to update the "free" system plan (seeded with is_system=true)
		freePlanID := "a0000000-0000-0000-0000-000000000001"
		updateBody := map[string]interface{}{
			"requests_per_window": 999,
		}
		rec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/rate-limit-plans/"+freePlanID, updateBody, token)
		// System plans can be updated (only deletion is protected), so this should succeed
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("update non-existent plan returns 404", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		nonExistentID := uuid.New().String()
		updateBody := map[string]interface{}{
			"name": "does-not-exist",
		}
		rec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/rate-limit-plans/"+nonExistentID, updateBody, token)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

// TestRateLimitPlanHandler_SoftDelete tests DELETE /api/v1/rate-limit-plans/:id.
func TestRateLimitPlanHandler_SoftDelete(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("soft delete custom plan", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		// Create a plan first
		createBody := map[string]interface{}{
			"name":                "deletable-plan",
			"requests_per_window": 100,
			"window_seconds":      60,
			"is_unlimited":        false,
		}
		createRec := createRateLimitPlan(t, server, token, createBody)
		require.Equal(t, http.StatusCreated, createRec.Code)
		createEnv := helpers.ParseEnvelope(t, createRec)
		createData := createEnv.Data.(map[string]interface{})
		planID := createData["id"].(string)

		// Delete it
		deleteRec := helpers.MakeRequest(t, server, http.MethodDelete, "/api/v1/rate-limit-plans/"+planID, nil, token)
		assert.Equal(t, http.StatusOK, deleteRec.Code)

		// Verify it's gone from list
		listRec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans?page=1&page_size=100", nil, token)
		assert.Equal(t, http.StatusOK, listRec.Code)
		listEnv := helpers.ParseEnvelope(t, listRec)
		listData := listEnv.Data.(map[string]interface{})
		plans := listData["data"].([]interface{})
		for _, p := range plans {
			plan := p.(map[string]interface{})
			assert.NotEqual(t, planID, plan["id"], "deleted plan should not appear in list")
		}
	})

	t.Run("cannot delete system plan returns 403", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		// Try to delete the "free" system plan (seeded with is_system=true)
		freePlanID := "a0000000-0000-0000-0000-000000000001"
		rec := helpers.MakeRequest(t, server, http.MethodDelete, "/api/v1/rate-limit-plans/"+freePlanID, nil, token)
		assert.Equal(t, http.StatusForbidden, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Error)
		assert.Equal(t, "FORBIDDEN", env.Error.Code)
	})

	t.Run("delete non-existent plan returns 404", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanUser(t, suite, server)

		nonExistentID := uuid.New().String()
		rec := helpers.MakeRequest(t, server, http.MethodDelete, "/api/v1/rate-limit-plans/"+nonExistentID, nil, token)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

// TestRateLimitPlanHandler_Usage tests GET /api/v1/rate-limit/usage.
func TestRateLimitPlanHandler_Usage(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("usage endpoint returns plan info", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		// Create a normal user (not necessarily with rate_limit_plan permissions)
		token, _ := helpers.CreateUserWithPermissions(t, suite, server.Enforcer(), []string{
			"rate_limit_plan:view",
		})

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit/usage", nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		// Should return usage data with plan info
		plan, ok := data["plan"].(map[string]interface{})
		require.True(t, ok, "response should contain plan info")
		assert.NotEmpty(t, plan["name"])
	})

	t.Run("usage endpoint requires authentication", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit/usage", nil, "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

// TestRateLimitPlanHandler_SeededPlans tests that seeded system plans are accessible.
func TestRateLimitPlanHandler_SeededPlans(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("can list seeded system plans", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanViewOnlyUser(t, suite, server)

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans?page=1&page_size=100", nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		data := env.Data.(map[string]interface{})
		plans := data["data"].([]interface{})
		assert.GreaterOrEqual(t, len(plans), 3, "should have at least 3 seeded system plans")

		// Find plans by name and verify properties
		planNames := make(map[string]bool)
		for _, p := range plans {
			plan := p.(map[string]interface{})
			name := plan["name"].(string)
			planNames[name] = true
			if name == "free" {
				assert.True(t, plan["is_system"].(bool), "free plan should be system")
				assert.Equal(t, float64(100), plan["requests_per_window"])
				assert.Equal(t, float64(60), plan["window_seconds"])
			}
			if name == "pro" {
				assert.True(t, plan["is_system"].(bool), "pro plan should be system")
				assert.Equal(t, float64(1000), plan["requests_per_window"])
				assert.Equal(t, float64(3600), plan["window_seconds"])
			}
			if name == "enterprise" {
				assert.True(t, plan["is_system"].(bool), "enterprise plan should be system")
				assert.True(t, plan["is_unlimited"].(bool), "enterprise plan should be unlimited")
			}
		}
		assert.True(t, planNames["free"], "free plan should exist")
		assert.True(t, planNames["pro"], "pro plan should exist")
		assert.True(t, planNames["enterprise"], "enterprise plan should exist")
	})

	t.Run("can get specific seeded plan by ID", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createRateLimitPlanViewOnlyUser(t, suite, server)

		// Test free plan
		freeRec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans/a0000000-0000-0000-0000-000000000001", nil, token)
		assert.Equal(t, http.StatusOK, freeRec.Code)
		freeEnv := helpers.ParseEnvelope(t, freeRec)
		freeData := freeEnv.Data.(map[string]interface{})
		assert.Equal(t, "free", freeData["name"])

		// Test pro plan
		proRec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans/a0000000-0000-0000-0000-000000000002", nil, token)
		assert.Equal(t, http.StatusOK, proRec.Code)
		proEnv := helpers.ParseEnvelope(t, proRec)
		proData := proEnv.Data.(map[string]interface{})
		assert.Equal(t, "pro", proData["name"])

		// Test enterprise plan
		entRec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/rate-limit-plans/a0000000-0000-0000-0000-000000000003", nil, token)
		assert.Equal(t, http.StatusOK, entRec.Code)
		entEnv := helpers.ParseEnvelope(t, entRec)
		entData := entEnv.Data.(map[string]interface{})
		assert.Equal(t, "enterprise", entData["name"])
		assert.True(t, entData["is_unlimited"].(bool))
	})
}
