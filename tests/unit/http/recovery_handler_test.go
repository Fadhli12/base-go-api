package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/example/go-api-base/internal/auth"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/handler"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type mockRecoverableRepo struct {
	mock.Mock
}

func (m *mockRecoverableRepo) ListDeleted(ctx context.Context, limit int, offset int) (interface{}, int64, error) {
	args := m.Called(ctx, limit, offset)
	if args.Get(0) != nil {
		return args.Get(0), args.Get(1).(int64), args.Error(2)
	}
	return nil, args.Get(1).(int64), args.Error(2)
}

func (m *mockRecoverableRepo) RestoreDeleted(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

type mockAuditLogRepo struct {
	mock.Mock
}

func (m *mockAuditLogRepo) Create(ctx context.Context, log *domain.AuditLog) error {
	args := m.Called(ctx, log)
	return args.Error(0)
}
func (m *mockAuditLogRepo) FindByActorID(ctx context.Context, actorID uuid.UUID, limit, offset int) ([]domain.AuditLog, error) {
	return nil, nil
}
func (m *mockAuditLogRepo) FindByResource(ctx context.Context, resource, resourceID string, limit, offset int) ([]domain.AuditLog, error) {
	return nil, nil
}
func (m *mockAuditLogRepo) FindAll(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	return nil, nil
}

func TestRecoveryHandler_ListDeleted(t *testing.T) {
	e := echo.New()
	registry := repository.NewRecoveryRegistry()
	mockRepo := new(mockRecoverableRepo)
	registry.Register("user", mockRepo)

	recoverySvc := service.NewRecoveryService(registry, nil)
	h := handler.NewRecoveryHandler(recoverySvc, nil)

	t.Run("success", func(t *testing.T) {
		mockRepo.On("ListDeleted", mock.Anything, 20, 0).Return([]string{"user1", "user2"}, int64(2), nil).Once()

		req := httptest.NewRequest(http.MethodGet, "/api/v1/recovery/user", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("resource_type")
		c.SetParamValues("user")

		err := h.ListDeleted(c)
		require.NoError(t, err)
		t.Logf("Response body: %s", rec.Body.String())
		assert.Equal(t, http.StatusOK, rec.Code)
		
		var envelope struct {
			Data handler.ListDeletedResponse `json:"data"`
		}
		err = json.Unmarshal(rec.Body.Bytes(), &envelope)
		require.NoError(t, err)
		assert.Equal(t, int64(2), envelope.Data.Total)
		mockRepo.AssertExpectations(t)
	})

	t.Run("not found resource type", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/recovery/invoicex", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("resource_type")
		c.SetParamValues("invoicex")

		err := h.ListDeleted(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestRecoveryHandler_RestoreDeleted(t *testing.T) {
	e := echo.New()
	registry := repository.NewRecoveryRegistry()
	mockRepo := new(mockRecoverableRepo)
	registry.Register("user", mockRepo)

	// Minimal audit service to prevent nil pointer panics
	mockAuditRepo := new(mockAuditLogRepo)
	mockAuditRepo.On("Create", mock.Anything, mock.Anything).Return(nil)
	auditSvc := service.NewAuditService(mockAuditRepo, service.AuditServiceConfig{BufferSize: 10})
	
	recoverySvc := service.NewRecoveryService(registry, auditSvc)
	h := handler.NewRecoveryHandler(recoverySvc, nil)

	t.Run("success", func(t *testing.T) {
		id := uuid.New()
		actorID := uuid.New()
		
		mockRepo.On("RestoreDeleted", mock.Anything, id).Return(nil).Once()

		req := httptest.NewRequest(http.MethodPost, "/api/v1/recovery/user/"+id.String()+"/restore", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("resource_type", "id")
		c.SetParamValues("user", id.String())
		c.Set("user", &auth.Claims{UserID: actorID.String()})

		err := h.RestoreDeleted(c)
		require.NoError(t, err)
		t.Logf("Response body: %s", rec.Body.String())
		assert.Equal(t, http.StatusOK, rec.Code)
		mockRepo.AssertExpectations(t)
	})
	
	t.Run("invalid UUID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/recovery/user/not-a-uuid/restore", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("resource_type", "id")
		c.SetParamValues("user", "not-a-uuid")
		c.Set("user", &auth.Claims{UserID: uuid.New().String()})

		err := h.RestoreDeleted(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}
