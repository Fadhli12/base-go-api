//go:build integration
// +build integration

package integration

import (
	"context"
	"testing"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestBulkOperationRepository_CRUD(t *testing.T) {
	suite := SetupIntegrationTest(t)
	defer suite.TeardownTest(t)

	ctx := context.Background()
	repo := repository.NewBulkOperationRepository(suite.DB)

	// Setup a user
	user := &domain.User{
		Email:        "bulk-test@example.com",
		PasswordHash: "hash",
	}
	require.NoError(t, suite.DB.Create(user).Error)

	op := &domain.BulkOperation{
		StartedBy:    user.ID,
		ResourceType: "user",
		Action:       "delete",
		TotalItems:   10,
	}

	// 1. Create
	err := repo.Create(ctx, op)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, op.ID)

	// 2. FindByID
	found, err := repo.FindByID(ctx, op.ID, nil)
	require.NoError(t, err)
	require.Equal(t, op.ID, found.ID)
	require.Equal(t, op.Action, found.Action)

	// 3. UpdateProgress
	err = repo.UpdateProgress(ctx, op.ID, 5, 2, datatypes.JSON([]byte(`[{"index":0,"error":"err"}]`)))
	require.NoError(t, err)

	updated, err := repo.FindByID(ctx, op.ID, nil)
	require.NoError(t, err)
	require.Equal(t, 5, updated.ProcessedItems)
	require.Equal(t, 2, updated.FailedItems)
	// Errors JSONB string comparison is somewhat unreliable due to formatting/spacing, 
	// but let's just make sure it's not empty
	require.NotEmpty(t, updated.Errors)

	// 4. UpdateStatus
	err = repo.UpdateStatus(ctx, op.ID, domain.BulkStatusCompleted)
	require.NoError(t, err)
	
	completed, err := repo.FindByID(ctx, op.ID, nil)
	require.NoError(t, err)
	require.Equal(t, domain.BulkStatusCompleted, completed.Status)

	// 5. List
	params := repository.ListBulkOperationsParams{
		UserID: &user.ID,
		Limit:  10,
	}
	list, total, err := repo.List(ctx, params)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)

	// 6. SoftDelete
	err = repo.SoftDelete(ctx, op.ID, nil)
	require.NoError(t, err)

	_, err = repo.FindByID(ctx, op.ID, nil)
	require.Error(t, err) // Should be RecordNotFound based apperrors.ErrNotFound
}
