package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/auth"
	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/handler"
	"github.com/example/go-api-base/internal/http/request"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"log/slog"
)

type mockBulkRepo struct {
	mock.Mock
}

func (m *mockBulkRepo) Create(ctx context.Context, op *domain.BulkOperation) error {
	args := m.Called(ctx, op)
	return args.Error(0)
}

func (m *mockBulkRepo) FindByID(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) (*domain.BulkOperation, error) {
	args := m.Called(ctx, id, orgID)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.BulkOperation), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockBulkRepo) List(ctx context.Context, params repository.ListBulkOperationsParams) ([]*domain.BulkOperation, int64, error) {
	args := m.Called(ctx, params)
	if args.Get(0) != nil {
		return args.Get(0).([]*domain.BulkOperation), args.Get(1).(int64), args.Error(2)
	}
	return nil, args.Get(1).(int64), args.Error(2)
}

func (m *mockBulkRepo) UpdateProgress(ctx context.Context, id uuid.UUID, processed, failed int, errors datatypes.JSON) error {
	args := m.Called(ctx, id, processed, failed, errors)
	return args.Error(0)
}

func (m *mockBulkRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *mockBulkRepo) SoftDelete(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) error {
	args := m.Called(ctx, id, orgID)
	return args.Error(0)
}

type mockJobRepo struct {
	mock.Mock
}

func (m *mockJobRepo) Submit(ctx context.Context, job *domain.Job) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *mockJobRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	args := m.Called(ctx, id)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Job), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockJobRepo) Update(ctx context.Context, job *domain.Job) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *mockJobRepo) ListByUser(ctx context.Context, userID uuid.UUID, status domain.JobStatus, limit, offset int) ([]*domain.Job, int, error) {
	args := m.Called(ctx, userID, status, limit, offset)
	return args.Get(0).([]*domain.Job), args.Int(1), args.Error(2)
}

func (m *mockJobRepo) Enqueue(ctx context.Context, jobID uuid.UUID, nextRetryAt time.Time) error {
	args := m.Called(ctx, jobID, nextRetryAt)
	return args.Error(0)
}

func (m *mockJobRepo) Dequeue(ctx context.Context, timeout time.Duration) (*domain.Job, error) {
	args := m.Called(ctx, timeout)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Job), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockJobRepo) SetProcessing(ctx context.Context, jobID uuid.UUID) (*domain.Job, error) {
	args := m.Called(ctx, jobID)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Job), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockJobRepo) SetCompleted(ctx context.Context, jobID uuid.UUID, result []byte) error {
	args := m.Called(ctx, jobID, result)
	return args.Error(0)
}

func (m *mockJobRepo) SetFailed(ctx context.Context, jobID uuid.UUID, lastError string, nextRetryAt *time.Time) error {
	args := m.Called(ctx, jobID, lastError, nextRetryAt)
	return args.Error(0)
}

func (m *mockJobRepo) GetStuckJobs(ctx context.Context, threshold time.Duration) ([]*domain.Job, error) {
	args := m.Called(ctx, threshold)
	if args.Get(0) != nil {
		return args.Get(0).([]*domain.Job), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockJobRepo) CountPending(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockJobRepo) ResetStuckJob(ctx context.Context, job *domain.Job, nextRetryAt time.Time) error {
	args := m.Called(ctx, job, nextRetryAt)
	return args.Error(0)
}

func (m *mockJobRepo) Delete(ctx context.Context, jobID uuid.UUID) error {
	args := m.Called(ctx, jobID)
	return args.Error(0)
}

type mockResourceHandler struct{}

func (h *mockResourceHandler) ProcessItem(ctx context.Context, action string, itemPayload interface{}) (string, error) {
	return "target-123", nil
}

func (h *mockResourceHandler) ValidatePayload(action string, payload interface{}) error {
	return nil
}

func TestSubmitBulkRequest_Validation(t *testing.T) {
	req := request.SubmitBulkRequest{
		Action:  "",
		Payload: nil,
	}
	err := req.Validate()
	assert.Error(t, err)

	req.Action = "create"
	req.Payload = []interface{}{map[string]interface{}{"name": "test"}}
	err = req.Validate()
	assert.NoError(t, err)
}

func TestBulkOperationHandler_Submit(t *testing.T) {
	e := echo.New()
	mockRepo := new(mockBulkRepo)
	mockJRepo := new(mockJobRepo)
	registry := service.NewBulkRegistry()
	registry.Register("user", &mockResourceHandler{})

	jobSvc := service.NewJobService(mockJRepo, &config.JobConfig{MaxRetries: 3}, slog.Default())
	bulkSvc := service.NewBulkOperationService(mockRepo, jobSvc, registry, &config.BulkConfig{MaxBatchSize: 100}, slog.Default())
	h := handler.NewBulkOperationHandler(bulkSvc, nil)

	mockRepo.On("Create", mock.Anything, mock.Anything).Return(nil)
	mockJRepo.On("Submit", mock.Anything, mock.Anything).Return(nil)

	userID := uuid.New()
	body := map[string]interface{}{
		"action": "create",
		"payload": []interface{}{
			map[string]interface{}{"name": "alice"},
		},
	}
	bodyBytes, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/user", bytes.NewReader(bodyBytes))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("resource_type")
	c.SetParamValues("user")
	c.Set("user", &auth.Claims{UserID: userID.String()})

	err = h.Submit(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, rec.Code)
}

func TestBulkOperationHandler_Get(t *testing.T) {
	e := echo.New()
	mockRepo := new(mockBulkRepo)
	mockJRepo := new(mockJobRepo)
	registry := service.NewBulkRegistry()

	jobSvc := service.NewJobService(mockJRepo, &config.JobConfig{MaxRetries: 3}, slog.Default())
	bulkSvc := service.NewBulkOperationService(mockRepo, jobSvc, registry, &config.BulkConfig{MaxBatchSize: 100}, slog.Default())
	h := handler.NewBulkOperationHandler(bulkSvc, nil)

	opID := uuid.New()
	mockRepo.On("FindByID", mock.Anything, opID, (*uuid.UUID)(nil)).Return(&domain.BulkOperation{
		ID:           opID,
		ResourceType: "user",
		Action:       "delete",
		Status:       domain.BulkStatusCompleted,
		TotalItems:   5,
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/"+opID.String(), nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(opID.String())

	err := h.Get(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestBulkOperationHandler_Cancel(t *testing.T) {
	e := echo.New()
	mockRepo := new(mockBulkRepo)
	mockJRepo := new(mockJobRepo)
	registry := service.NewBulkRegistry()

	jobSvc := service.NewJobService(mockJRepo, &config.JobConfig{MaxRetries: 3}, slog.Default())
	bulkSvc := service.NewBulkOperationService(mockRepo, jobSvc, registry, &config.BulkConfig{MaxBatchSize: 100}, slog.Default())
	h := handler.NewBulkOperationHandler(bulkSvc, nil)

	userID := uuid.New()
	opID := uuid.New()
	mockRepo.On("FindByID", mock.Anything, opID, (*uuid.UUID)(nil)).Return(&domain.BulkOperation{
		ID:           opID,
		ResourceType: "user",
		Action:       "delete",
		Status:       domain.BulkStatusProcessing,
		TotalItems:   5,
	}, nil)
	mockRepo.On("UpdateStatus", mock.Anything, opID, domain.BulkStatusCancelled).Return(nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/"+opID.String()+"/cancel", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(opID.String())
	c.Set("user", &auth.Claims{UserID: userID.String()})

	err := h.Cancel(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestBulkOperationHandler_CancelTerminalState(t *testing.T) {
	e := echo.New()
	mockRepo := new(mockBulkRepo)
	mockJRepo := new(mockJobRepo)
	registry := service.NewBulkRegistry()

	jobSvc := service.NewJobService(mockJRepo, &config.JobConfig{MaxRetries: 3}, slog.Default())
	bulkSvc := service.NewBulkOperationService(mockRepo, jobSvc, registry, &config.BulkConfig{MaxBatchSize: 100}, slog.Default())
	h := handler.NewBulkOperationHandler(bulkSvc, nil)

	userID := uuid.New()
	opID := uuid.New()
	mockRepo.On("FindByID", mock.Anything, opID, (*uuid.UUID)(nil)).Return(&domain.BulkOperation{
		ID:           opID,
		ResourceType: "user",
		Action:       "delete",
		Status:       domain.BulkStatusCompleted,
		TotalItems:   5,
	}, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/bulk/"+opID.String()+"/cancel", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(opID.String())
	c.Set("user", &auth.Claims{UserID: userID.String()})

	err := h.Cancel(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestBulkOperationHandler_List(t *testing.T) {
	e := echo.New()
	mockRepo := new(mockBulkRepo)
	mockJRepo := new(mockJobRepo)
	registry := service.NewBulkRegistry()

	jobSvc := service.NewJobService(mockJRepo, &config.JobConfig{MaxRetries: 3}, slog.Default())
	bulkSvc := service.NewBulkOperationService(mockRepo, jobSvc, registry, &config.BulkConfig{MaxBatchSize: 100}, slog.Default())
	h := handler.NewBulkOperationHandler(bulkSvc, nil)

	userID := uuid.New()
	opID := uuid.New()
	mockRepo.On("List", mock.Anything, mock.Anything).Return([]*domain.BulkOperation{
		{
			ID:           opID,
			ResourceType: "user",
			Action:       "delete",
			Status:       domain.BulkStatusCompleted,
			TotalItems:   5,
		},
	}, int64(1), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/bulk?limit=10&offset=0", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set("user", &auth.Claims{UserID: userID.String()})

	err := h.List(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestBulkOperationHandler_Get_NotFound(t *testing.T) {
	e := echo.New()
	mockRepo := new(mockBulkRepo)
	mockJRepo := new(mockJobRepo)
	registry := service.NewBulkRegistry()

	jobSvc := service.NewJobService(mockJRepo, &config.JobConfig{MaxRetries: 3}, slog.Default())
	bulkSvc := service.NewBulkOperationService(mockRepo, jobSvc, registry, &config.BulkConfig{MaxBatchSize: 100}, slog.Default())
	h := handler.NewBulkOperationHandler(bulkSvc, nil)

	opID := uuid.New()
	mockRepo.On("FindByID", mock.Anything, opID, (*uuid.UUID)(nil)).Return(nil, apperrors.ErrNotFound)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/bulk/"+opID.String(), nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(opID.String())

	err := h.Get(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
