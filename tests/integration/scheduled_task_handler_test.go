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

// createSchedulerAdminUser creates a test user with view, manage, and trigger permissions.
func createSchedulerAdminUser(t *testing.T, suite *TestSuite, server *helpers.Server) (string, uuid.UUID) {
	t.Helper()
	token, userID, _, _ := helpers.CreateUserWithPermissionsReturningID(t, suite, server.Enforcer(), []string{
		"scheduler:view",
		"scheduler:manage",
		"scheduler:trigger",
	})
	return token, userID
}

// createSchedulerViewOnlyUser creates a test user with only scheduler:view permission.
func createSchedulerViewOnlyUser(t *testing.T, suite *TestSuite, server *helpers.Server) string {
	t.Helper()
	token, _ := helpers.CreateUserWithPermissions(t, suite, server.Enforcer(), []string{
		"scheduler:view",
	})
	return token
}

// createSchedulerTriggerOnlyUser creates a test user with only scheduler:trigger permission.
func createSchedulerTriggerOnlyUser(t *testing.T, suite *TestSuite, server *helpers.Server) string {
	t.Helper()
	token, _ := helpers.CreateUserWithPermissions(t, suite, server.Enforcer(), []string{
		"scheduler:trigger",
	})
	return token
}

// createScheduledTaskHelper sends a POST request to create a scheduled task.
func createScheduledTaskHelper(t *testing.T, server *helpers.Server, token string, body map[string]interface{}, orgID *uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	if orgID != nil {
		headers := map[string]string{
			"X-Organization-ID": orgID.String(),
		}
		return helpers.MakeRequestWithHeaders(t, server, http.MethodPost, "/api/v1/scheduled-tasks", body, token, headers)
	}
	return helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/scheduled-tasks", body, token)
}

// ======================================================================
// Integration Tests for Scheduled Tasks Handler
// ======================================================================

func TestScheduledTaskHandler_Create(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("create global task successfully", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		body := map[string]interface{}{
			"name":            "Global Daily Backup",
			"description":     "Runs daily DB backup",
			"task_type":       "db_backup",
			"cron_expression": "0 2 * * *",
			"timezone":        "UTC",
			"payload":         map[string]interface{}{"storage": "s3"},
			"is_active":       true,
		}

		rec := createScheduledTaskHelper(t, server, token, body, nil)
		assert.Equal(t, http.StatusCreated, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		assert.NotEmpty(t, data["id"])
		assert.Equal(t, "Global Daily Backup", data["name"])
		assert.Equal(t, "Runs daily DB backup", data["description"])
		assert.Equal(t, "db_backup", data["task_type"])
		assert.Equal(t, "0 2 * * *", data["cron_expression"])
		assert.Equal(t, "UTC", data["timezone"])
		assert.True(t, data["is_active"].(bool))
		assert.NotEmpty(t, data["next_run_at"])
		assert.Nil(t, data["organization_id"])
	})

	t.Run("create org-scoped task successfully", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, userID := createSchedulerAdminUser(t, suite, server)
		orgID := helpers.CreateTestOrganization(t, suite, userID)

		body := map[string]interface{}{
			"name":            "Org Invoice Digest",
			"description":     "Weekly invoice digest",
			"task_type":       "invoice_digest",
			"cron_expression": "0 9 * * 1",
			"timezone":        "America/Chicago",
		}

		rec := createScheduledTaskHelper(t, server, token, body, &orgID)
		assert.Equal(t, http.StatusCreated, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		assert.NotEmpty(t, data["id"])
		assert.Equal(t, "Org Invoice Digest", data["name"])
		assert.Equal(t, orgID.String(), data["organization_id"])
	})

	t.Run("create task duplicate name in global returns 409 conflict", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		body := map[string]interface{}{
			"name":            "Unique Task Name",
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
		}

		rec1 := createScheduledTaskHelper(t, server, token, body, nil)
		assert.Equal(t, http.StatusCreated, rec1.Code)

		rec2 := createScheduledTaskHelper(t, server, token, body, nil)
		assert.Equal(t, http.StatusConflict, rec2.Code)
		env := helpers.ParseEnvelope(t, rec2)
		require.NotNil(t, env.Error)
		assert.Equal(t, "CONFLICT", env.Error.Code)
	})

	t.Run("create task duplicate name in same org returns 409 conflict", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, userID := createSchedulerAdminUser(t, suite, server)
		orgID := helpers.CreateTestOrganization(t, suite, userID)

		body := map[string]interface{}{
			"name":            "Org Specific Task",
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
		}

		rec1 := createScheduledTaskHelper(t, server, token, body, &orgID)
		assert.Equal(t, http.StatusCreated, rec1.Code)

		rec2 := createScheduledTaskHelper(t, server, token, body, &orgID)
		assert.Equal(t, http.StatusConflict, rec2.Code)
	})

	t.Run("create task same name in different orgs succeeds", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, userID := createSchedulerAdminUser(t, suite, server)
		orgID1 := helpers.CreateTestOrganization(t, suite, userID)
		orgID2 := helpers.CreateTestOrganization(t, suite, userID)

		body := map[string]interface{}{
			"name":            "Shared Name Different Orgs",
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
		}

		rec1 := createScheduledTaskHelper(t, server, token, body, &orgID1)
		assert.Equal(t, http.StatusCreated, rec1.Code)

		rec2 := createScheduledTaskHelper(t, server, token, body, &orgID2)
		assert.Equal(t, http.StatusCreated, rec2.Code)
	})

	t.Run("validation failure on missing name returns 400", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		body := map[string]interface{}{
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
		}

		rec := createScheduledTaskHelper(t, server, token, body, nil)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Error)
		assert.Equal(t, "VALIDATION_ERROR", env.Error.Code)
	})

	t.Run("validation failure on invalid cron expression returns 400", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		body := map[string]interface{}{
			"name":            "Invalid Cron Task",
			"task_type":       "sync",
			"cron_expression": "not-a-valid-cron",
		}

		rec := createScheduledTaskHelper(t, server, token, body, nil)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("create task without auth returns 401", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)

		body := map[string]interface{}{
			"name":            "Unauth Task",
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
		}

		rec := createScheduledTaskHelper(t, server, "", body, nil)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("create task without manage permission returns 403", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createSchedulerViewOnlyUser(t, suite, server)

		body := map[string]interface{}{
			"name":            "Forbidden Task",
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
		}

		rec := createScheduledTaskHelper(t, server, token, body, nil)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})
}

func TestScheduledTaskHandler_GetAll(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("list global tasks with pagination", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		for i := 0; i < 5; i++ {
			body := map[string]interface{}{
				"name":            fmt.Sprintf("Global Task %d", i),
				"task_type":       "test",
				"cron_expression": "0 0 * * *",
			}
			rec := createScheduledTaskHelper(t, server, token, body, nil)
			require.Equal(t, http.StatusCreated, rec.Code)
		}

		// List page 1, size 2
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks?page=1&page_size=2", nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		items := data["items"].([]interface{})
		assert.Len(t, items, 2)
		assert.Equal(t, float64(5), data["total"])
		assert.Equal(t, float64(1), data["page"])
		assert.Equal(t, float64(2), data["page_size"])
		assert.Equal(t, float64(3), data["total_pages"])
	})

	t.Run("list org tasks filters by organization", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, userID := createSchedulerAdminUser(t, suite, server)
		orgID := helpers.CreateTestOrganization(t, suite, userID)

		// Create 2 global tasks
		for i := 0; i < 2; i++ {
			body := map[string]interface{}{
				"name":            fmt.Sprintf("Global Only %d", i),
				"task_type":       "test",
				"cron_expression": "0 0 * * *",
			}
			rec := createScheduledTaskHelper(t, server, token, body, nil)
			require.Equal(t, http.StatusCreated, rec.Code)
		}

		// Create 3 org tasks
		for i := 0; i < 3; i++ {
			body := map[string]interface{}{
				"name":            fmt.Sprintf("Org Specific %d", i),
				"task_type":       "test",
				"cron_expression": "0 0 * * *",
			}
			rec := createScheduledTaskHelper(t, server, token, body, &orgID)
			require.Equal(t, http.StatusCreated, rec.Code)
		}

		// Query with org context
		headers := map[string]string{"X-Organization-ID": orgID.String()}
		rec := helpers.MakeRequestWithHeaders(t, server, http.MethodGet, "/api/v1/scheduled-tasks?page=1&page_size=10", nil, token, headers)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		data := env.Data.(map[string]interface{})
		items := data["items"].([]interface{})
		assert.Len(t, items, 3)
		assert.Equal(t, float64(3), data["total"])
	})

	t.Run("list tasks view-only user succeeds", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createSchedulerViewOnlyUser(t, suite, server)

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks", nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("list tasks without auth returns 401", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks", nil, "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestScheduledTaskHandler_GetByID(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("get existing task by ID", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		body := map[string]interface{}{
			"name":            "Target Task",
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
		}
		createRec := createScheduledTaskHelper(t, server, token, body, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		createEnv := helpers.ParseEnvelope(t, createRec)
		taskID := createEnv.Data.(map[string]interface{})["id"].(string)

		// Get by ID
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks/"+taskID, nil, token)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		assert.Equal(t, taskID, data["id"])
		assert.Equal(t, "Target Task", data["name"])
	})

	t.Run("get with invalid UUID returns 400", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createSchedulerViewOnlyUser(t, suite, server)

		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks/not-a-valid-uuid", nil, token)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("get non-existent task returns 404", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token := createSchedulerViewOnlyUser(t, suite, server)

		nonExistentID := uuid.New().String()
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks/"+nonExistentID, nil, token)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestScheduledTaskHandler_Update(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("update task details and cron expression", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		body := map[string]interface{}{
			"name":            "Original Task",
			"description":     "Old description",
			"task_type":       "sync",
			"cron_expression": "0 0 * * *",
			"timezone":        "UTC",
		}
		createRec := createScheduledTaskHelper(t, server, token, body, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		createEnv := helpers.ParseEnvelope(t, createRec)
		taskID := createEnv.Data.(map[string]interface{})["id"].(string)

		updateBody := map[string]interface{}{
			"name":            "Updated Task Name",
			"description":     "New description",
			"cron_expression": "0 12 * * *",
			"timezone":        "America/New_York",
			"payload":         map[string]interface{}{"param": 123},
		}

		rec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/scheduled-tasks/"+taskID, updateBody, token)
		assert.Equal(t, http.StatusOK, rec.Code)

		env := helpers.ParseEnvelope(t, rec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		assert.Equal(t, "Updated Task Name", data["name"])
		assert.Equal(t, "New description", data["description"])
		assert.Equal(t, "0 12 * * *", data["cron_expression"])
		assert.Equal(t, "America/New_York", data["timezone"])
		assert.NotEmpty(t, data["next_run_at"])
	})

	t.Run("update task duplicate name returns 409 conflict", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		// Create task 1
		rec1 := createScheduledTaskHelper(t, server, token, map[string]interface{}{
			"name":            "Task One",
			"task_type":       "test",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, rec1.Code)

		// Create task 2
		rec2 := createScheduledTaskHelper(t, server, token, map[string]interface{}{
			"name":            "Task Two",
			"task_type":       "test",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, rec2.Code)
		task2ID := helpers.ParseEnvelope(t, rec2).Data.(map[string]interface{})["id"].(string)

		// Try to update Task Two to have name "Task One"
		updateBody := map[string]interface{}{"name": "Task One"}
		updateRec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/scheduled-tasks/"+task2ID, updateBody, token)
		assert.Equal(t, http.StatusConflict, updateRec.Code)
	})

	t.Run("update non-existent task returns 404", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		nonExistentID := uuid.New().String()
		updateBody := map[string]interface{}{"name": "Whatever"}
		rec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/scheduled-tasks/"+nonExistentID, updateBody, token)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("update without manage permission returns 403", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		adminToken, _ := createSchedulerAdminUser(t, suite, server)
		viewToken := createSchedulerViewOnlyUser(t, suite, server)

		createRec := createScheduledTaskHelper(t, server, adminToken, map[string]interface{}{
			"name":            "Protected Task",
			"task_type":       "test",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		taskID := helpers.ParseEnvelope(t, createRec).Data.(map[string]interface{})["id"].(string)

		updateBody := map[string]interface{}{"name": "Hacked Task"}
		rec := helpers.MakeRequest(t, server, http.MethodPut, "/api/v1/scheduled-tasks/"+taskID, updateBody, viewToken)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})
}

func TestScheduledTaskHandler_SoftDelete(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("soft delete task successfully", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		createRec := createScheduledTaskHelper(t, server, token, map[string]interface{}{
			"name":            "Task To Delete",
			"task_type":       "test",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		taskID := helpers.ParseEnvelope(t, createRec).Data.(map[string]interface{})["id"].(string)

		// Delete task
		delRec := helpers.MakeRequest(t, server, http.MethodDelete, "/api/v1/scheduled-tasks/"+taskID, nil, token)
		assert.Equal(t, http.StatusOK, delRec.Code)

		// Task should not be found by GetByID
		getRec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks/"+taskID, nil, token)
		assert.Equal(t, http.StatusNotFound, getRec.Code)

		// Task should not appear in GetAll
		listRec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/scheduled-tasks", nil, token)
		assert.Equal(t, http.StatusOK, listRec.Code)
		listData := helpers.ParseEnvelope(t, listRec).Data.(map[string]interface{})
		assert.Equal(t, float64(0), listData["total"])
	})

	t.Run("delete non-existent task returns 404", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		nonExistentID := uuid.New().String()
		delRec := helpers.MakeRequest(t, server, http.MethodDelete, "/api/v1/scheduled-tasks/"+nonExistentID, nil, token)
		assert.Equal(t, http.StatusNotFound, delRec.Code)
	})

	t.Run("delete without manage permission returns 403", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		adminToken, _ := createSchedulerAdminUser(t, suite, server)
		viewToken := createSchedulerViewOnlyUser(t, suite, server)

		createRec := createScheduledTaskHelper(t, server, adminToken, map[string]interface{}{
			"name":            "Cannot Delete Me",
			"task_type":       "test",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		taskID := helpers.ParseEnvelope(t, createRec).Data.(map[string]interface{})["id"].(string)

		delRec := helpers.MakeRequest(t, server, http.MethodDelete, "/api/v1/scheduled-tasks/"+taskID, nil, viewToken)
		assert.Equal(t, http.StatusForbidden, delRec.Code)
	})
}

func TestScheduledTaskHandler_Trigger(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)

	t.Run("trigger task successfully returns 202 accepted", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		createRec := createScheduledTaskHelper(t, server, token, map[string]interface{}{
			"name":            "Task To Trigger",
			"task_type":       "data_export",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		taskID := helpers.ParseEnvelope(t, createRec).Data.(map[string]interface{})["id"].(string)

		// Trigger task
		triggerRec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/scheduled-tasks/"+taskID+"/trigger", nil, token)
		assert.Equal(t, http.StatusAccepted, triggerRec.Code)

		env := helpers.ParseEnvelope(t, triggerRec)
		require.NotNil(t, env.Data)
		data := env.Data.(map[string]interface{})
		assert.Equal(t, "Scheduled task execution triggered", data["message"])
	})

	t.Run("trigger with trigger-only permission succeeds", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		adminToken, _ := createSchedulerAdminUser(t, suite, server)
		triggerToken := createSchedulerTriggerOnlyUser(t, suite, server)

		createRec := createScheduledTaskHelper(t, server, adminToken, map[string]interface{}{
			"name":            "Trigger Permission Task",
			"task_type":       "export",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		taskID := helpers.ParseEnvelope(t, createRec).Data.(map[string]interface{})["id"].(string)

		triggerRec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/scheduled-tasks/"+taskID+"/trigger", nil, triggerToken)
		assert.Equal(t, http.StatusAccepted, triggerRec.Code)
	})

	t.Run("trigger non-existent task returns 404", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		token, _ := createSchedulerAdminUser(t, suite, server)

		nonExistentID := uuid.New().String()
		triggerRec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/scheduled-tasks/"+nonExistentID+"/trigger", nil, token)
		assert.Equal(t, http.StatusNotFound, triggerRec.Code)
	})

	t.Run("trigger without trigger permission returns 403", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)
		adminToken, _ := createSchedulerAdminUser(t, suite, server)
		viewToken := createSchedulerViewOnlyUser(t, suite, server)

		createRec := createScheduledTaskHelper(t, server, adminToken, map[string]interface{}{
			"name":            "Trigger Forbidden Task",
			"task_type":       "export",
			"cron_expression": "0 0 * * *",
		}, nil)
		require.Equal(t, http.StatusCreated, createRec.Code)
		taskID := helpers.ParseEnvelope(t, createRec).Data.(map[string]interface{})["id"].(string)

		triggerRec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/scheduled-tasks/"+taskID+"/trigger", nil, viewToken)
		assert.Equal(t, http.StatusForbidden, triggerRec.Code)
	})

	t.Run("trigger without auth returns 401", func(t *testing.T) {
		suite.SetupTest(t)
		server := helpers.NewTestServer(t, suite)

		fakeID := uuid.New().String()
		triggerRec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/scheduled-tasks/"+fakeID+"/trigger", nil, "")
		assert.Equal(t, http.StatusUnauthorized, triggerRec.Code)
	})
}
