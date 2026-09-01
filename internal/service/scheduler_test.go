package service

import (
	"context"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type mockScheduledTaskRepo struct {
	mock.Mock
}

func (m *mockScheduledTaskRepo) Create(ctx context.Context, task *domain.ScheduledTask) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *mockScheduledTaskRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.ScheduledTask, error) {
	args := m.Called(ctx, id)
	if t := args.Get(0); t != nil {
		return t.(*domain.ScheduledTask), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockScheduledTaskRepo) ListDeleted(ctx context.Context, limit, offset int) (interface{}, int64, error) {
	args := m.Called(ctx, limit, offset)
	return args.Get(0), args.Get(1).(int64), args.Error(2)
}

func (m *mockScheduledTaskRepo) RestoreDeleted(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockScheduledTaskRepo) FindAllPaginated(ctx context.Context, orgID *uuid.UUID, page, pageSize int) ([]domain.ScheduledTask, int64, error) {
	args := m.Called(ctx, orgID, page, pageSize)
	return args.Get(0).([]domain.ScheduledTask), args.Get(1).(int64), args.Error(2)
}

func (m *mockScheduledTaskRepo) Update(ctx context.Context, task *domain.ScheduledTask) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *mockScheduledTaskRepo) SoftDelete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockScheduledTaskRepo) FindDueTasks(ctx context.Context, limit time.Time) ([]domain.ScheduledTask, error) {
	args := m.Called(ctx, limit)
	return args.Get(0).([]domain.ScheduledTask), args.Error(1)
}

type mockAuditRepo struct {
	mock.Mock
}
func (m *mockAuditRepo) Create(ctx context.Context, entry *domain.AuditLog) error {
	return nil
}
func (m *mockAuditRepo) FindByActorID(ctx context.Context, actorID uuid.UUID, limit, offset int) ([]domain.AuditLog, error) {
	return nil, nil
}
func (m *mockAuditRepo) FindByResource(ctx context.Context, resource, resourceID string, limit, offset int) ([]domain.AuditLog, error) {
	return nil, nil
}
func (m *mockAuditRepo) FindAll(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	return nil, nil
}

func TestScheduledTaskService_Create(t *testing.T) {
	auditRepo := new(mockAuditRepo)
	auditService := NewAuditService(auditRepo, DefaultAuditServiceConfig())
	defer auditService.Shutdown()

	repo := new(mockScheduledTaskRepo)
	svc := NewScheduledTaskService(repo, auditService)

	task := &domain.ScheduledTask{
		ID:             uuid.New(),
		Name:           "Test Task",
		Timezone:       "UTC",
		CronExpression: "CRON_TZ=UTC 0 12 * * *",
		CreatedBy:      uuid.New(),
	}

	repo.On("Create", mock.Anything, task).Return(nil)

	err := svc.Create(context.Background(), task)
	assert.NoError(t, err)

	repo.AssertCalled(t, "Create", mock.Anything, task)
	
	// NextRunAt should be set properly
	assert.NotNil(t, task.NextRunAt)
	assert.True(t, task.NextRunAt.After(time.Now()))
}

func TestScheduledTaskService_Update(t *testing.T) {
	auditRepo := new(mockAuditRepo)
	auditService := NewAuditService(auditRepo, DefaultAuditServiceConfig())
	defer auditService.Shutdown()

	repo := new(mockScheduledTaskRepo)
	svc := NewScheduledTaskService(repo, auditService)

	taskID := uuid.New()
	existingTask := &domain.ScheduledTask{
		ID:             taskID,
		Name:           "Original",
		CronExpression: "CRON_TZ=UTC 0 0 * * *",
	}

	updatedTask := &domain.ScheduledTask{
		ID:             taskID,
		Name:           "NewName",
		CronExpression: "CRON_TZ=UTC 0 12 * * *",
		Timezone:       "UTC",
		UpdatedBy:      uuid.New(),
	}

	repo.On("FindByID", mock.Anything, taskID).Return(existingTask, nil)
	repo.On("Update", mock.Anything, updatedTask).Return(nil)

	err := svc.Update(context.Background(), updatedTask)
	assert.NoError(t, err)

	assert.NotNil(t, updatedTask.NextRunAt)
	assert.True(t, updatedTask.NextRunAt.After(time.Now()))
}
