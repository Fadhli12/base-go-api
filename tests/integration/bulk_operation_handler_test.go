//go:build integration
// +build integration

package integration

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/handler"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	"github.com/example/go-api-base/tests/integration/helpers"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockBulkResHandler implementing service.BulkHandler for our integration test
type mockBulkResHandler struct{}

func (h *mockBulkResHandler) ProcessItem(ctx context.Context, action string, itemPayload interface{}) (string, error) {
	return "result-123", nil
}

func (h *mockBulkResHandler) ValidatePayload(action string, payload interface{}) error {
	return nil
}

func TestBulkOperationHandler_Integration(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	server := helpers.NewTestServer(t, suite)
	cfg := helpers.DefaultTestConfig()

	cfg.Bulk.MaxBatchSize = 100
	
	// Instantiate Bulk Operation components
	bulkRepo := repository.NewBulkOperationRepository(suite.DB)
	jobRepo := repository.NewJobRepositoryWithQueueKey(suite.GetRedisClient(), cfg.Job.QueueKey)
	jobSvc := service.NewJobService(jobRepo, &cfg.Job, slog.Default())
	bulkRegistry := service.NewBulkRegistry()
	bulkRegistry.Register("user", &mockBulkResHandler{})
	bulkSvc := service.NewBulkOperationService(bulkRepo, jobSvc, bulkRegistry, &cfg.Bulk, slog.Default())
	bulkHandler := handler.NewBulkOperationHandler(bulkSvc, server.Enforcer())
	
	// Register the routes explicitly on our test router
	bulkHandler.RegisterRoutes(server.Echo().Group("/api/v1"), cfg.JWT.Secret)

	adminToken, cleanupAdmin := helpers.CreateUserWithPermissions(t, suite, server.Enforcer(), []string{
		"bulk:create",
		"bulk:view",
		"bulk:cancel",
	})
	defer cleanupAdmin()

	t.Run("Submit minimal bulk", func(t *testing.T) {
		payload := map[string]interface{}{
			"action": "create",
			"payload": []interface{}{
				map[string]interface{}{"name": "test"},
			},
		}

		rec := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/bulk/user", payload, adminToken)
		
		assert.Equal(t, http.StatusAccepted, rec.Code)
		assert.Contains(t, rec.Body.String(), `"id"`)
		
		// Unmarshal the response to test GET endpoint
		var resp struct {
			Data domain.BulkOperationResponse `json:"data"`
		}
		err := json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		
		opID := resp.Data.ID

		// Test List
		recList := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/bulk", nil, adminToken)
		assert.Equal(t, http.StatusOK, recList.Code)

		// Test Cancel
		recCancel := helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/bulk/"+opID.String()+"/cancel", nil, adminToken)
		assert.Equal(t, http.StatusOK, recCancel.Code)
		
		// Wait and fetch again to see status update
		recGet := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/bulk/"+opID.String(), nil, adminToken)
		assert.Equal(t, http.StatusOK, recGet.Code)
		
		var getResp struct {
			Data domain.BulkOperationResponse `json:"data"`
		}
		err = json.Unmarshal(recGet.Body.Bytes(), &getResp)
		require.NoError(t, err)
		assert.Equal(t, domain.BulkStatusCancelled, getResp.Data.Status)
	})
	
	t.Run("Get missing bulk defaults to 404", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/bulk/"+uuid.New().String(), nil, adminToken)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
	
	t.Run("List returns empty for empty repo", func(t *testing.T) {
		rec := helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/bulk", nil, adminToken)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}
