package service_test

import (
	"context"
	"testing"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type MockRecoverableRepository struct {
	mock.Mock
}

func (m *MockRecoverableRepository) ListDeleted(ctx context.Context, limit, offset int) (interface{}, int64, error) {
	args := m.Called(ctx, limit, offset)
	return args.Get(0), args.Get(1).(int64), args.Error(2)
}

func (m *MockRecoverableRepository) RestoreDeleted(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

type MockAuditLogRepository struct {
	mock.Mock
}

func (m *MockAuditLogRepository) Create(ctx context.Context, log *domain.AuditLog) error {
	args := m.Called(ctx, log)
	return args.Error(0)
}

func (m *MockAuditLogRepository) FindByActorID(ctx context.Context, actorID uuid.UUID, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, actorID, limit, offset)
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

func (m *MockAuditLogRepository) FindByResource(ctx context.Context, resource, resourceID string, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, resource, resourceID, limit, offset)
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

func (m *MockAuditLogRepository) FindAll(ctx context.Context, limit int, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, limit, offset)
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}


func TestRecoveryService_ListDeleted(t *testing.T) {
	registry := repository.NewRecoveryRegistry()
	mockRepo := new(MockRecoverableRepository)
	registry.Register("user", mockRepo)

	mockAuditRepo := new(MockAuditLogRepository)
	auditSvc := service.NewAuditService(mockAuditRepo, service.DefaultAuditServiceConfig())

	recoverySvc := service.NewRecoveryService(registry, auditSvc)

	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		mockRepo.On("ListDeleted", ctx, 10, 0).Return([]interface{}{"item1"}, int64(1), nil).Once()
		items, count, err := recoverySvc.ListDeleted(ctx, "user", 10, 0)
		assert.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Equal(t, []interface{}{"item1"}, items)
		mockRepo.AssertExpectations(t)
	})

	t.Run("not found resource type", func(t *testing.T) {
		items, count, err := recoverySvc.ListDeleted(ctx, "invalid", 10, 0)
		assert.Error(t, err)
		assert.Equal(t, "resource type not supported for recovery", err.Error())
		assert.Nil(t, items)
		assert.Equal(t, int64(0), count)
	})
}

func TestRecoveryService_RestoreDeleted(t *testing.T) {
	registry := repository.NewRecoveryRegistry()
	mockRepo := new(MockRecoverableRepository)
	registry.Register("user", mockRepo)

	mockAuditRepo := new(MockAuditLogRepository)
	auditSvc := service.NewAuditService(mockAuditRepo, service.DefaultAuditServiceConfig())

	recoverySvc := service.NewRecoveryService(registry, auditSvc)

	ctx := context.Background()
	id := uuid.New()
	actorID := uuid.New()

	t.Run("success", func(t *testing.T) {
		mockRepo.On("RestoreDeleted", ctx, id).Return(nil).Once()
		mockAuditRepo.On("Create", mock.Anything, mock.Anything).Return(nil)

		err := recoverySvc.RestoreDeleted(ctx, "user", id, actorID)
		assert.NoError(t, err)
		mockRepo.AssertExpectations(t)
	})

	t.Run("not found resource type", func(t *testing.T) {
		err := recoverySvc.RestoreDeleted(ctx, "invalid", id, actorID)
		assert.Error(t, err)
		assert.Equal(t, "resource type not supported for recovery", err.Error())
	})
}
