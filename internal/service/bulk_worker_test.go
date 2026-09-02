package service

import (
	"context"
	"log/slog"
	"testing"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gorm.io/datatypes"
)

type MockBulkOpRepo struct {
	mock.Mock
}

func (m *MockBulkOpRepo) Create(ctx context.Context, op *domain.BulkOperation) error {
	args := m.Called(ctx, op)
	return args.Error(0)
}

func (m *MockBulkOpRepo) FindByID(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) (*domain.BulkOperation, error) {
	args := m.Called(ctx, id, orgID)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.BulkOperation), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockBulkOpRepo) List(ctx context.Context, params repository.ListBulkOperationsParams) ([]*domain.BulkOperation, int64, error) {
	args := m.Called(ctx, params)
	return args.Get(0).([]*domain.BulkOperation), int64(args.Int(1)), args.Error(2)
}

func (m *MockBulkOpRepo) UpdateProgress(ctx context.Context, id uuid.UUID, processed, failed int, errs datatypes.JSON) error {
	args := m.Called(ctx, id, processed, failed, errs)
	return args.Error(0)
}

func (m *MockBulkOpRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockBulkOpRepo) SoftDelete(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) error {
	args := m.Called(ctx, id, orgID)
	return args.Error(0)
}

func TestBulkWorker_Handle(t *testing.T) {
	ctx := context.Background()
	repo := new(MockBulkOpRepo)
	registry := NewBulkRegistry()
	logger := slog.Default()

	handler := NewBulkJobHandler(repo, registry, logger, 100)

	// dummy handler
	mockH := &MockBulkHandler{}
	registry.Register("mock_resource", mockH)

	opID := uuid.New()
	op := &domain.BulkOperation{
		ID:           opID,
		ResourceType: "mock_resource",
		Action:       "create",
		Status:       domain.BulkStatusPending,
	}

	repo.On("UpdateStatus", ctx, opID, domain.BulkStatusProcessing).Return(nil).Once()
	repo.On("FindByID", ctx, opID, (*uuid.UUID)(nil)).Return(op, nil).Times(2)
	repo.On("UpdateProgress", ctx, opID, 1, 0, mock.Anything).Return(nil).Once()
	repo.On("UpdateStatus", ctx, opID, domain.BulkStatusCompleted).Return(nil).Once()

	payload := map[string]interface{}{
		"operation_id": opID.String(),
		"items": []interface{}{
			map[string]interface{}{"field": "val"},
		},
	}

	_, err := handler.Handle(ctx, "bulk_processing", payload)
	assert.NoError(t, err)

	repo.AssertExpectations(t)
}
