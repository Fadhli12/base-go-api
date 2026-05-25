package unit

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// ======================================================================
// Mock implementations
// ======================================================================

// MockExportJobRepository implements repository.ExportJobRepository
type MockExportJobRepository struct {
	mock.Mock
}

func (m *MockExportJobRepository) Create(ctx context.Context, job *domain.ExportJob) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *MockExportJobRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.ExportJob, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.ExportJob), args.Error(1)
}

func (m *MockExportJobRepository) FindByStatus(ctx context.Context, status string, page, pageSize int) ([]*domain.ExportJob, int64, error) {
	args := m.Called(ctx, status, page, pageSize)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*domain.ExportJob), args.Get(1).(int64), args.Error(2)
}

func (m *MockExportJobRepository) FindByOrgID(ctx context.Context, orgID uuid.UUID, page, pageSize int) ([]*domain.ExportJob, int64, error) {
	args := m.Called(ctx, orgID, page, pageSize)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*domain.ExportJob), args.Get(1).(int64), args.Error(2)
}

func (m *MockExportJobRepository) FindByCreatedBy(ctx context.Context, userID uuid.UUID, page, pageSize int) ([]*domain.ExportJob, int64, error) {
	args := m.Called(ctx, userID, page, pageSize)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*domain.ExportJob), args.Get(1).(int64), args.Error(2)
}

func (m *MockExportJobRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status string, errorMessage *string) error {
	args := m.Called(ctx, id, status, errorMessage)
	return args.Error(0)
}

func (m *MockExportJobRepository) ClaimJob(ctx context.Context, id uuid.UUID, fromStatus, toStatus string) (bool, error) {
	args := m.Called(ctx, id, fromStatus, toStatus)
	return args.Bool(0), args.Error(1)
}

func (m *MockExportJobRepository) UpdateFilePath(ctx context.Context, id uuid.UUID, filePath string, recordCount int, hmacSignature string) error {
	args := m.Called(ctx, id, filePath, recordCount, hmacSignature)
	return args.Error(0)
}

func (m *MockExportJobRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockExportJobRepository) List(ctx context.Context, orgID *uuid.UUID, page, pageSize int) ([]*domain.ExportJob, int64, error) {
	args := m.Called(ctx, orgID, page, pageSize)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*domain.ExportJob), args.Get(1).(int64), args.Error(2)
}

func (m *MockExportJobRepository) FindExpired(ctx context.Context) ([]*domain.ExportJob, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.ExportJob), args.Error(1)
}

func (m *MockExportJobRepository) ClearFileRefs(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// MockGDPRDataExportRepository implements repository.GDPRDataExportRepository
type MockGDPRDataExportRepository struct {
	mock.Mock
}

func (m *MockGDPRDataExportRepository) HasActiveExport(ctx context.Context, userID uuid.UUID) (bool, error) {
	args := m.Called(ctx, userID)
	return args.Bool(0), args.Error(1)
}

func (m *MockGDPRDataExportRepository) CountByCreatedBy(ctx context.Context, userID uuid.UUID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockGDPRDataExportRepository) FindStuckProcessing(ctx context.Context, stuckTimeout time.Duration) ([]*domain.ExportJob, error) {
	args := m.Called(ctx, stuckTimeout)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.ExportJob), args.Error(1)
}

func (m *MockGDPRDataExportRepository) FindExpiredExports(ctx context.Context, before time.Time) ([]*domain.ExportJob, error) {
	args := m.Called(ctx, before)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.ExportJob), args.Error(1)
}

func (m *MockGDPRDataExportRepository) UpdateProcessingStartedAt(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockGDPRDataExportRepository) ResetStuckJob(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

// MockAuditLogRepository implements repository.AuditLogRepository
type mockGDPRAudiLogRepository struct {
	mock.Mock
}

func (m *mockGDPRAudiLogRepository) Create(ctx context.Context, auditLog *domain.AuditLog) error {
	args := m.Called(ctx, auditLog)
	return args.Error(0)
}

func (m *mockGDPRAudiLogRepository) FindByActorID(ctx context.Context, actorID uuid.UUID, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, actorID, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

func (m *mockGDPRAudiLogRepository) FindByResource(ctx context.Context, resource, resourceID string, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, resource, resourceID, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

func (m *mockGDPRAudiLogRepository) FindAll(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

// ======================================================================
// Helpers
// ======================================================================

func newTestGDPRConfig() config.GDPRDataExportConfig {
	return config.GDPRDataExportConfig{
		FileTTL:         7 * 24 * time.Hour,
		MaxFileSize:     104857600,
		StuckTimeout:    5 * time.Minute,
		ReaperInterval:  60 * time.Second,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
}

func newTestExportJob(status string) *domain.ExportJob {
	userID := uuid.New()
	now := time.Now().UTC()
	expiresAt := now.Add(7 * 24 * time.Hour)
	return &domain.ExportJob{
		ID:            uuid.New(),
		Status:        status,
		EntityTypes:   domain.GDPRExportEntityTypes,
		Format:        "gdpr_json",
		CreatedBy:     userID,
		FileExpiresAt: &expiresAt,
		Sync:          false,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func newTestGDPRService(
	exportJobRepo *MockExportJobRepository,
	gdprRepo *MockGDPRDataExportRepository,
	auditSvc *service.AuditService,
	cfg *config.GDPRDataExportConfig,
) *service.GDPRDataExportService {
	if cfg == nil {
		c := newTestGDPRConfig()
		cfg = &c
	}
	return service.NewGDPRDataExportService(exportJobRepo, gdprRepo, auditSvc, slog.Default(), *cfg)
}

func newTestAuditServiceForGDPR() *service.AuditService {
	repo := new(mockGDPRAudiLogRepository)
	repo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)
	return service.NewAuditService(repo, service.DefaultAuditServiceConfig())
}

// ======================================================================
// RequestExport tests
// ======================================================================

func TestGDPRRequestExport_Success(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	orgID := uuid.New()

	gdprRepo.On("HasActiveExport", mock.Anything, userID).Return(false, nil)
	exportJobRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.ExportJob")).Return(nil)

	job, err := svc.RequestExport(context.Background(), userID, &orgID)

	require.NoError(t, err)
	require.NotNil(t, job)
	assert.Equal(t, domain.ExportQueued, job.Status)
	assert.Equal(t, "gdpr_json", job.Format)
	assert.Equal(t, userID, job.CreatedBy)
	assert.Equal(t, orgID, *job.OrgID)
	assert.False(t, job.Sync)
	assert.NotNil(t, job.FileExpiresAt)
	exportJobRepo.AssertCalled(t, "Create", mock.Anything, mock.AnythingOfType("*domain.ExportJob"))
}

func TestGDPRRequestExport_Success_NoOrgID(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()

	gdprRepo.On("HasActiveExport", mock.Anything, userID).Return(false, nil)
	exportJobRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.ExportJob")).Return(nil)

	job, err := svc.RequestExport(context.Background(), userID, nil)

	require.NoError(t, err)
	require.NotNil(t, job)
	assert.Nil(t, job.OrgID)
}

func TestGDPRRequestExport_Conflict(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()

	gdprRepo.On("HasActiveExport", mock.Anything, userID).Return(true, nil)

	job, err := svc.RequestExport(context.Background(), userID, nil)

	assert.Nil(t, job)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, "CONFLICT", appErr.Code)
	assert.Equal(t, 409, appErr.HTTPStatus)
}

func TestGDPRRequestExport_HasActiveExportError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()

	gdprRepo.On("HasActiveExport", mock.Anything, userID).Return(false, errors.New("db error"))

	job, err := svc.RequestExport(context.Background(), userID, nil)

	assert.Nil(t, job)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

func TestGDPRRequestExport_CreateError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()

	gdprRepo.On("HasActiveExport", mock.Anything, userID).Return(false, nil)
	exportJobRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.ExportJob")).Return(errors.New("db error"))

	job, err := svc.RequestExport(context.Background(), userID, nil)

	assert.Nil(t, job)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

// ======================================================================
// GetExport tests
// ======================================================================

func TestGDPRGetExport_Success(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportCompleted)
	job.ID = exportID
	job.CreatedBy = userID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.GetExport(context.Background(), userID, exportID)

	require.NoError(t, err)
	assert.Equal(t, exportID, result.ID)
	assert.Equal(t, userID, result.CreatedBy)
}

func TestGDPRGetExport_NotFound(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(nil, errors.New("not found"))

	result, err := svc.GetExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRExportNotFound))
}

func TestGDPRGetExport_Forbidden(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	otherUserID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportCompleted)
	job.ID = exportID
	job.CreatedBy = otherUserID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.GetExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRForbidden))
}

// ======================================================================
// ListExports tests
// ======================================================================

func TestGDPRListExports_Success(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	job := newTestExportJob(domain.ExportCompleted)
	job.CreatedBy = userID
	jobs := []*domain.ExportJob{job}
	total := int64(1)

	exportJobRepo.On("FindByCreatedBy", mock.Anything, userID, 1, 20).Return(jobs, total, nil)

	results, count, err := svc.ListExports(context.Background(), userID, 1, 20)

	require.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, int64(1), count)
}

func TestGDPRListExports_EmptyList(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()

	exportJobRepo.On("FindByCreatedBy", mock.Anything, userID, mock.AnythingOfType("int"), mock.AnythingOfType("int")).Return([]*domain.ExportJob{}, int64(0), nil)

	results, count, err := svc.ListExports(context.Background(), userID, 1, 20)

	require.NoError(t, err)
	assert.Empty(t, results)
	assert.Equal(t, int64(0), count)
}

func TestGDPRListExports_DefaultPagination(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()

	exportJobRepo.On("FindByCreatedBy", mock.Anything, userID, 20, 20).Return([]*domain.ExportJob{}, int64(0), nil)

	results, _, err := svc.ListExports(context.Background(), userID, 0, 0)

	require.NoError(t, err)
	assert.Empty(t, results)
	exportJobRepo.AssertCalled(t, "FindByCreatedBy", mock.Anything, userID, 20, 20)
}

func TestGDPRListExports_RepoError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()

	exportJobRepo.On("FindByCreatedBy", mock.Anything, userID, mock.AnythingOfType("int"), mock.AnythingOfType("int")).Return(nil, int64(0), errors.New("db error"))

	results, count, err := svc.ListExports(context.Background(), userID, 1, 20)

	assert.Nil(t, results)
	assert.Equal(t, int64(0), count)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

// ======================================================================
// DownloadExport tests
// ======================================================================

func TestGDPRDownloadExport_Success(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportCompleted)
	job.ID = exportID
	job.CreatedBy = userID
	filePath := "/exports/gdpr-export.json"
	job.FilePath = &filePath

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.DownloadExport(context.Background(), userID, exportID)

	require.NoError(t, err)
	assert.Equal(t, exportID, result.ID)
	assert.Equal(t, domain.ExportCompleted, result.Status)
}

func TestGDPRDownloadExport_NotReady(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportQueued)
	job.ID = exportID
	job.CreatedBy = userID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.DownloadExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRExportNotReady))
}

func TestGDPRDownloadExport_Expired(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportCompleted)
	job.ID = exportID
	job.CreatedBy = userID
	// Set expiry in the past
	expiredAt := time.Now().Add(-24 * time.Hour)
	job.FileExpiresAt = &expiredAt

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.DownloadExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRExportExpired))
}

func TestGDPRDownloadExport_Forbidden(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	otherUserID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportCompleted)
	job.ID = exportID
	job.CreatedBy = otherUserID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.DownloadExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRForbidden))
}

func TestGDPRDownloadExport_NotFound(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(nil, errors.New("not found"))

	result, err := svc.DownloadExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRExportNotFound))
}

// ======================================================================
// CancelExport tests
// ======================================================================

func TestGDPRCancelExport_Queued(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportQueued)
	job.ID = exportID
	job.CreatedBy = userID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil).Once()
	exportJobRepo.On("UpdateStatus", mock.Anything, exportID, domain.ExportCancelled, (*string)(nil)).Return(nil)
	// After UpdateStatus, FindByID is called again to return the updated job
	cancelledJob := newTestExportJob(domain.ExportCancelled)
	cancelledJob.ID = exportID
	cancelledJob.CreatedBy = userID
	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(cancelledJob, nil).Once()

	result, err := svc.CancelExport(context.Background(), userID, exportID)

	require.NoError(t, err)
	assert.Equal(t, domain.ExportCancelled, result.Status)
	exportJobRepo.AssertCalled(t, "UpdateStatus", mock.Anything, exportID, domain.ExportCancelled, (*string)(nil))
}

func TestGDPRCancelExport_Processing(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportProcessing)
	job.ID = exportID
	job.CreatedBy = userID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil).Once()
	exportJobRepo.On("UpdateStatus", mock.Anything, exportID, domain.ExportCancelled, (*string)(nil)).Return(nil)
	cancelledJob := newTestExportJob(domain.ExportCancelled)
	cancelledJob.ID = exportID
	cancelledJob.CreatedBy = userID
	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(cancelledJob, nil).Once()

	result, err := svc.CancelExport(context.Background(), userID, exportID)

	require.NoError(t, err)
	assert.Equal(t, domain.ExportCancelled, result.Status)
}

func TestGDPRCancelExport_NotCancellable_Completed(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportCompleted)
	job.ID = exportID
	job.CreatedBy = userID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.CancelExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRExportNotCancellable))
}

func TestGDPRCancelExport_NotCancellable_Failed(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportFailed)
	job.ID = exportID
	job.CreatedBy = userID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.CancelExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRExportNotCancellable))
}

func TestGDPRCancelExport_NotFound(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(nil, errors.New("not found"))

	result, err := svc.CancelExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRExportNotFound))
}

func TestGDPRCancelExport_Forbidden(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	otherUserID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportQueued)
	job.ID = exportID
	job.CreatedBy = otherUserID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)

	result, err := svc.CancelExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, errors.Is(err, service.ErrGDPRForbidden))
}

func TestGDPRCancelExport_UpdateStatusError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	userID := uuid.New()
	exportID := uuid.New()
	job := newTestExportJob(domain.ExportQueued)
	job.ID = exportID
	job.CreatedBy = userID

	exportJobRepo.On("FindByID", mock.Anything, exportID).Return(job, nil)
	exportJobRepo.On("UpdateStatus", mock.Anything, exportID, domain.ExportCancelled, (*string)(nil)).Return(errors.New("db error"))

	result, err := svc.CancelExport(context.Background(), userID, exportID)

	assert.Nil(t, result)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

// ======================================================================
// ListAllExports tests
// ======================================================================

func TestGDPRListAllExports_Success(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	job := newTestExportJob(domain.ExportCompleted)
	jobs := []*domain.ExportJob{job}
	total := int64(1)

	exportJobRepo.On("List", mock.Anything, (*uuid.UUID)(nil), 1, 20).Return(jobs, total, nil)

	results, count, err := svc.ListAllExports(context.Background(), 1, 20)

	require.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, int64(1), count)
}

func TestGDPRListAllExports_DefaultPagination(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	exportJobRepo.On("List", mock.Anything, (*uuid.UUID)(nil), 20, 20).Return([]*domain.ExportJob{}, int64(0), nil)

	results, _, err := svc.ListAllExports(context.Background(), 0, 0)

	require.NoError(t, err)
	assert.Empty(t, results)
	exportJobRepo.AssertCalled(t, "List", mock.Anything, (*uuid.UUID)(nil), 20, 20)
}

func TestGDPRListAllExports_RepoError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	exportJobRepo.On("List", mock.Anything, (*uuid.UUID)(nil), mock.AnythingOfType("int"), mock.AnythingOfType("int")).Return(nil, int64(0), errors.New("db error"))

	results, count, err := svc.ListAllExports(context.Background(), 1, 20)

	assert.Nil(t, results)
	assert.Equal(t, int64(0), count)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

// ======================================================================
// TriggerCleanup tests
// ======================================================================

func TestGDPRTriggerCleanup_Success(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	expiredJob := newTestExportJob(domain.ExportCompleted)
	expiredJobs := []*domain.ExportJob{expiredJob}

	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return(expiredJobs, nil)
	exportJobRepo.On("ClearFileRefs", mock.Anything, expiredJob.ID).Return(nil)
	exportJobRepo.On("SoftDelete", mock.Anything, expiredJob.ID).Return(nil)

	err := svc.TriggerCleanup(context.Background())

	require.NoError(t, err)
	exportJobRepo.AssertCalled(t, "ClearFileRefs", mock.Anything, expiredJob.ID)
	exportJobRepo.AssertCalled(t, "SoftDelete", mock.Anything, expiredJob.ID)
}

func TestGDPRTriggerCleanup_NoExpired(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return([]*domain.ExportJob{}, nil)

	err := svc.TriggerCleanup(context.Background())

	require.NoError(t, err)
	exportJobRepo.AssertNotCalled(t, "ClearFileRefs")
	exportJobRepo.AssertNotCalled(t, "SoftDelete")
}

func TestGDPRTriggerCleanup_ClearFileRefsError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	expiredJob := newTestExportJob(domain.ExportCompleted)
	expiredJobs := []*domain.ExportJob{expiredJob}

	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return(expiredJobs, nil)
	// ClearFileRefs fails, but SoftDelete should still be attempted (continue on error)
	exportJobRepo.On("ClearFileRefs", mock.Anything, expiredJob.ID).Return(errors.New("storage error"))
	exportJobRepo.On("SoftDelete", mock.Anything, expiredJob.ID).Return(nil)

	err := svc.TriggerCleanup(context.Background())

	require.NoError(t, err) // TriggerCleanup continues on individual errors
	exportJobRepo.AssertCalled(t, "SoftDelete", mock.Anything, expiredJob.ID)
}

func TestGDPRTriggerCleanup_SoftDeleteError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	expiredJob := newTestExportJob(domain.ExportCompleted)
	expiredJobs := []*domain.ExportJob{expiredJob}

	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return(expiredJobs, nil)
	exportJobRepo.On("ClearFileRefs", mock.Anything, expiredJob.ID).Return(nil)
	// SoftDelete fails but TriggerCleanup continues
	exportJobRepo.On("SoftDelete", mock.Anything, expiredJob.ID).Return(errors.New("db error"))

	err := svc.TriggerCleanup(context.Background())

	require.NoError(t, err) // TriggerCleanup continues on individual errors
}

func TestGDPRTriggerCleanup_FindExpiredError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return(nil, errors.New("db error"))

	err := svc.TriggerCleanup(context.Background())

	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

// ======================================================================
// StartReaper tests
// ======================================================================

func TestGDPRStartReaper_StuckResetAndCleanup(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := config.GDPRDataExportConfig{
		FileTTL:         7 * 24 * time.Hour,
		MaxFileSize:     104857600,
		StuckTimeout:    100 * time.Millisecond, // Very short for test
		ReaperInterval:  100 * time.Millisecond, // Very short for test
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	stuckJob := newTestExportJob(domain.ExportProcessing)
	stuckJob.ID = uuid.New()
	stuckJobs := []*domain.ExportJob{stuckJob}

	expiredJob := newTestExportJob(domain.ExportCompleted)
	expiredJobs := []*domain.ExportJob{expiredJob}

	// Mock for recoverStuckExports
	gdprRepo.On("FindStuckProcessing", mock.Anything, mock.AnythingOfType("time.Duration")).Return(stuckJobs, nil)
	gdprRepo.On("ResetStuckJob", mock.Anything, stuckJob.ID).Return(nil)

	// Mock for cleanupExpiredExports -> TriggerCleanup
	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return(expiredJobs, nil).Once()
	exportJobRepo.On("ClearFileRefs", mock.Anything, expiredJob.ID).Return(nil).Once()
	exportJobRepo.On("SoftDelete", mock.Anything, expiredJob.ID).Return(nil).Once()

	// Mock subsequent cleanup calls (empty)
	emptyExpired := []*domain.ExportJob{}
	emptyStuck := []*domain.ExportJob{}
	gdprRepo.On("FindStuckProcessing", mock.Anything, mock.AnythingOfType("time.Duration")).Return(emptyStuck, nil)
	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return(emptyExpired, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	svc.StartReaper(ctx)

	// Wait for reaper to process at least once
	time.Sleep(300 * time.Millisecond)

	// Verify stuck recovery was called
	gdprRepo.AssertCalled(t, "FindStuckProcessing", mock.Anything, mock.AnythingOfType("time.Duration"))
	gdprRepo.AssertCalled(t, "ResetStuckJob", mock.Anything, stuckJob.ID)

	// Wait for context cancellation to complete
	cancel()
}

func TestGDPRStartReaper_FindStuckProcessingError(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := config.GDPRDataExportConfig{
		FileTTL:         7 * 24 * time.Hour,
		MaxFileSize:     104857600,
		StuckTimeout:    100 * time.Millisecond,
		ReaperInterval:  100 * time.Millisecond,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	// FindStuckProcessing returns error - reaper should log and continue
	gdprRepo.On("FindStuckProcessing", mock.Anything, mock.AnythingOfType("time.Duration")).Return(nil, errors.New("db error"))
	gdprRepo.On("FindExpiredExports", mock.Anything, mock.AnythingOfType("time.Time")).Return([]*domain.ExportJob{}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	svc.StartReaper(ctx)

	time.Sleep(200 * time.Millisecond)

	// Verify the error case was called (reaper continues despite error)
	gdprRepo.AssertCalled(t, "FindStuckProcessing", mock.Anything, mock.AnythingOfType("time.Duration"))
	cancel()
}

// ======================================================================
// RequestExport with EventBus tests
// ======================================================================

func TestGDPRRequestExport_PublishesEvent(t *testing.T) {
	exportJobRepo := new(MockExportJobRepository)
	gdprRepo := new(MockGDPRDataExportRepository)
	auditSvc := newTestAuditServiceForGDPR()
	cfg := newTestGDPRConfig()

	svc := newTestGDPRService(exportJobRepo, gdprRepo, auditSvc, &cfg)

	eventBus := domain.NewEventBus(16)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, eventBus.Start(ctx))
	svc.SetEventBus(eventBus)

	eventCh := make(chan domain.WebhookEvent, 1)
	eventBus.Subscribe(func(event domain.WebhookEvent) {
		select {
		case eventCh <- event:
		default:
		}
	})

	userID := uuid.New()
	orgID := uuid.New()

	gdprRepo.On("HasActiveExport", mock.Anything, userID).Return(false, nil)
	exportJobRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.ExportJob")).Return(nil)

	job, err := svc.RequestExport(context.Background(), userID, &orgID)

	require.NoError(t, err)
	require.NotNil(t, job)

	select {
	case event := <-eventCh:
		assert.Equal(t, domain.EventDataExportRequested, event.Type)
		payload, ok := event.Payload.(*domain.DataExportEvent)
		require.True(t, ok, "payload should be DataExportEvent")
		assert.Equal(t, userID, payload.UserID)
		assert.Equal(t, orgID, *payload.OrgID)
	case <-time.After(2 * time.Second):
		t.Fatal("expected event to be published but timed out")
	}
}