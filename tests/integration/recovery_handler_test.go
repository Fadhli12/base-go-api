//go:build integration
// +build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/handler"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	"github.com/example/go-api-base/tests/integration/helpers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRecoveryHandler tests the soft delete recovery endpoints.
func TestRecoveryHandler(t *testing.T) {
	suite := NewTestSuite(t)
	defer suite.Cleanup()
	suite.RunMigrations(t)
	suite.SetupTest(t)

	recoveryRegistry := repository.NewRecoveryRegistry()
	recoveryRegistry.Register("user", repository.NewUserRepository(suite.GetDB()))
	// Using nil auditService, which should work unless RestoreDeleted does LogActionSync. Wait, 
	// RestoreDeleted does: s.auditService.LogAction(...) which needs actual object. Let's make an audit service.
	auditCfg := service.AuditServiceConfig{BufferSize: 10}
	auditRepo := repository.NewAuditLogRepository(suite.GetDB())
	auditSvc := service.NewAuditService(auditRepo, auditCfg)
	
	recoverySvc := service.NewRecoveryService(recoveryRegistry, auditSvc)

	server := helpers.NewTestServer(t, suite)
	cfg := helpers.DefaultTestConfig()
	recoveryHandler := handler.NewRecoveryHandler(recoverySvc, server.Enforcer())
	recoveryHandler.RegisterRoutes(server.Echo().Group("/api/v1"), cfg.JWT.Secret)
	
	// Create admin capable of recovery
	token, cleanupAdmin := helpers.CreateUserWithPermissions(t, suite, server.Enforcer(), []string{
		"recovery:manage",
		"recovery:view",
		"users:manage", // Need to delete user
	})
	defer cleanupAdmin()

	// 1. Create a user to delete
	user := domain.User{
		Email:        "recoverme@example.com",
		PasswordHash: "Password123!", // normally hashed, but it doesn't matter for DB direct insert
	}
	err := suite.DB.Create(&user).Error
	require.NoError(t, err)

	// 2. Soft delete the user
	rec := helpers.MakeRequest(t, server, http.MethodDelete, "/api/v1/users/"+user.ID.String(), nil, token)
	assert.Equal(t, http.StatusOK, rec.Code, "delete user should return 200")

	// 3. List deleted users via recovery endpoint
	rec = helpers.MakeRequest(t, server, http.MethodGet, "/api/v1/recovery/user", nil, token)
	assert.Equal(t, http.StatusOK, rec.Code, "list recovery should return 200")

	var listResp struct {
		Data handler.ListDeletedResponse `json:"data"`
	}
	err = json.Unmarshal(rec.Body.Bytes(), &listResp)
	require.NoError(t, err)

	found := false
	itemsBytes, _ := json.Marshal(listResp.Data.Items)
	var users []domain.User
	json.Unmarshal(itemsBytes, &users)
	for _, u := range users {
		if u.ID == user.ID {
			found = true
			break
		}
	}
	assert.True(t, found, "Deleted user should appear in recovery list")

	// 4. Restore the user
	rec = helpers.MakeRequest(t, server, http.MethodPost, "/api/v1/recovery/user/"+user.ID.String()+"/restore", nil, token)
	assert.Equal(t, http.StatusOK, rec.Code, "restore should return 200")

	// 5. Ensure the user is no longer deleted (can be fetched)
	// We might not have permission if the admin was only given users:manage? 
	// Wait, users:view wasn't given. Let's just check DB instead to avoid permission matrix issues if not full admin
	var restoredUser domain.User
	err = suite.DB.First(&restoredUser, "id = ?", user.ID).Error
	require.NoError(t, err)
	assert.False(t, restoredUser.DeletedAt.Valid, "User should have soft delete flag removed")
}
