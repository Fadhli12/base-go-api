package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/auth"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/handler"
	"github.com/example/go-api-base/internal/http/request"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// mockScheduledTaskService implements service.ScheduledTaskService for unit testing
type mockScheduledTaskService struct {
	mock.Mock
}

func (m *mockScheduledTaskService) Create(ctx context.Context, task *domain.ScheduledTask) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *mockScheduledTaskService) GetByID(ctx context.Context, id uuid.UUID) (*domain.ScheduledTask, error) {
	args := m.Called(ctx, id)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.ScheduledTask), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *mockScheduledTaskService) FindAllPaginated(ctx context.Context, orgID *uuid.UUID, page, pageSize int) ([]domain.ScheduledTask, int64, error) {
	args := m.Called(ctx, orgID, page, pageSize)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.ScheduledTask), args.Get(1).(int64), args.Error(2)
	}
	return nil, args.Get(1).(int64), args.Error(2)
}

func (m *mockScheduledTaskService) Update(ctx context.Context, task *domain.ScheduledTask) error {
	args := m.Called(ctx, task)
	return args.Error(0)
}

func (m *mockScheduledTaskService) SoftDelete(ctx context.Context, id uuid.UUID, deletedBy uuid.UUID) error {
	args := m.Called(ctx, id, deletedBy)
	return args.Error(0)
}

func (m *mockScheduledTaskService) Trigger(ctx context.Context, id uuid.UUID, triggeredBy uuid.UUID, eventBus *domain.EventBus) error {
	args := m.Called(ctx, id, triggeredBy, eventBus)
	return args.Error(0)
}

// ======================================================================
// DTO Validation Tests
// ======================================================================

func TestCreateScheduledTaskRequest_Validation(t *testing.T) {
	t.Run("valid request passes", func(t *testing.T) {
		isActive := true
		req := request.CreateScheduledTaskRequest{
			Name:           "Daily Cleanup",
			Description:    "Cleans old logs",
			TaskType:       "system_cleanup",
			CronExpression: "0 0 * * *",
			Timezone:       "UTC",
			Payload:        json.RawMessage(`{"days": 30}`),
			IsActive:       &isActive,
		}
		err := req.Validate()
		assert.NoError(t, err)
	})

	t.Run("missing required name fails", func(t *testing.T) {
		req := request.CreateScheduledTaskRequest{
			TaskType:       "system_cleanup",
			CronExpression: "0 0 * * *",
		}
		err := req.Validate()
		assert.Error(t, err)
	})

	t.Run("missing required task_type fails", func(t *testing.T) {
		req := request.CreateScheduledTaskRequest{
			Name:           "Daily Cleanup",
			CronExpression: "0 0 * * *",
		}
		err := req.Validate()
		assert.Error(t, err)
	})

	t.Run("missing required cron_expression fails", func(t *testing.T) {
		req := request.CreateScheduledTaskRequest{
			Name:     "Daily Cleanup",
			TaskType: "system_cleanup",
		}
		err := req.Validate()
		assert.Error(t, err)
	})
}

func TestUpdateScheduledTaskRequest_Validation(t *testing.T) {
	t.Run("valid empty update passes", func(t *testing.T) {
		req := request.UpdateScheduledTaskRequest{}
		err := req.Validate()
		assert.NoError(t, err)
	})

	t.Run("valid populated update passes", func(t *testing.T) {
		name := "Updated Name"
		cronExpr := "0 12 * * *"
		req := request.UpdateScheduledTaskRequest{
			Name:           &name,
			CronExpression: &cronExpr,
		}
		err := req.Validate()
		assert.NoError(t, err)
	})
}

func TestListScheduledTasksQuery_Validation(t *testing.T) {
	t.Run("defaults applied when zero values", func(t *testing.T) {
		q := request.ListScheduledTasksQuery{
			Page:     0,
			PageSize: 0,
		}
		err := q.Validate()
		assert.NoError(t, err)
		assert.Equal(t, 1, q.Page)
		assert.Equal(t, 20, q.PageSize)
	})

	t.Run("valid values preserved", func(t *testing.T) {
		q := request.ListScheduledTasksQuery{
			Page:     2,
			PageSize: 50,
		}
		err := q.Validate()
		assert.NoError(t, err)
		assert.Equal(t, 2, q.Page)
		assert.Equal(t, 50, q.PageSize)
	})

	t.Run("page size exceeding max fails", func(t *testing.T) {
		q := request.ListScheduledTasksQuery{
			Page:     1,
			PageSize: 101,
		}
		err := q.Validate()
		assert.Error(t, err)
	})
}

func TestTriggerScheduledTaskRequest_Validation(t *testing.T) {
	req := request.TriggerScheduledTaskRequest{}
	err := req.Validate()
	assert.NoError(t, err)
}

func TestScheduledTaskResponse_ToResponse(t *testing.T) {
	now := time.Now().UTC()
	taskID := uuid.New()
	orgID := uuid.New()
	userID := uuid.New()

	task := &domain.ScheduledTask{
		ID:             taskID,
		OrganizationID: &orgID,
		Name:           "Backup DB",
		Description:    "Full daily backup",
		TaskType:       "db_backup",
		CronExpression: "0 2 * * *",
		Timezone:       "America/New_York",
		Payload:        json.RawMessage(`{"bucket": "db-backups"}`),
		IsActive:       true,
		LastRunAt:      &now,
		NextRunAt:      &now,
		LastStatus:     "success",
		LastError:      "",
		CreatedBy:      userID,
		UpdatedBy:      userID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	resp := task.ToResponse()
	assert.Equal(t, taskID.String(), resp.ID)
	require.NotNil(t, resp.OrganizationID)
	assert.Equal(t, orgID.String(), *resp.OrganizationID)
	assert.Equal(t, "Backup DB", resp.Name)
	assert.Equal(t, "Full daily backup", resp.Description)
	assert.Equal(t, "db_backup", resp.TaskType)
	assert.Equal(t, "0 2 * * *", resp.CronExpression)
	assert.Equal(t, "America/New_York", resp.Timezone)
	assert.True(t, resp.IsActive)
	assert.Equal(t, userID.String(), resp.CreatedBy)
	assert.Equal(t, userID.String(), resp.UpdatedBy)

	// Global task without OrgID
	globalTask := &domain.ScheduledTask{
		ID:        taskID,
		Name:      "Global Task",
		CreatedBy: userID,
		UpdatedBy: userID,
	}
	globalResp := globalTask.ToResponse()
	assert.Nil(t, globalResp.OrganizationID)
}

// ======================================================================
// Handler Endpoint Tests
// ======================================================================

func TestScheduledTaskHandler_Create(t *testing.T) {
	e := echo.New()

	t.Run("success create with full fields", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		userID := uuid.New()
		orgID := uuid.New()

		mockSvc.On("Create", mock.Anything, mock.MatchedBy(func(task *domain.ScheduledTask) bool {
			return task.Name == "Daily Report" &&
				task.TaskType == "email_report" &&
				task.CronExpression == "0 8 * * *" &&
				task.Timezone == "UTC" &&
				task.CreatedBy == userID &&
				task.OrganizationID != nil && *task.OrganizationID == orgID
		})).Return(nil)

		isActive := true
		body := map[string]interface{}{
			"name":            "Daily Report",
			"description":     "Send daily sales report",
			"task_type":       "email_report",
			"cron_expression": "0 8 * * *",
			"timezone":        "UTC",
			"payload":         map[string]interface{}{"template": "sales_daily"},
			"is_active":       isActive,
		}
		bodyBytes, err := json.Marshal(body)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks", bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user", &auth.Claims{UserID: userID.String()})
		c.Set("organization_id", orgID)

		err = h.Create(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("success create with default timezone", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		userID := uuid.New()

		mockSvc.On("Create", mock.Anything, mock.MatchedBy(func(task *domain.ScheduledTask) bool {
			return task.Timezone == "UTC" && task.OrganizationID == nil
		})).Return(nil)

		body := map[string]interface{}{
			"name":            "Hourly Sync",
			"task_type":       "data_sync",
			"cron_expression": "0 * * * *",
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks", bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Create(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("invalid request body returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks", bytes.NewReader([]byte("invalid json")))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := h.Create(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("validation error returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		body := map[string]interface{}{
			"description": "Missing required fields",
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks", bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := h.Create(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		body := map[string]interface{}{
			"name":            "Task",
			"task_type":       "test",
			"cron_expression": "0 0 * * *",
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks", bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		// No user in context

		err := h.Create(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("service conflict error returns AppError status", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		userID := uuid.New()
		mockSvc.On("Create", mock.Anything, mock.Anything).Return(apperrors.NewAppError("CONFLICT", "Task with this name already exists", http.StatusConflict))

		body := map[string]interface{}{
			"name":            "Existing Task",
			"task_type":       "test",
			"cron_expression": "0 0 * * *",
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks", bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Create(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("service generic error returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		userID := uuid.New()
		mockSvc.On("Create", mock.Anything, mock.Anything).Return(errors.New("invalid cron format"))

		body := map[string]interface{}{
			"name":            "Bad Cron Task",
			"task_type":       "test",
			"cron_expression": "invalid-cron",
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks", bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Create(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestScheduledTaskHandler_GetAll(t *testing.T) {
	e := echo.New()

	t.Run("success retrieve list with pagination", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		tasks := []domain.ScheduledTask{
			{ID: uuid.New(), Name: "Task 1", TaskType: "sync", CronExpression: "0 0 * * *", CreatedBy: uuid.New(), UpdatedBy: uuid.New()},
			{ID: uuid.New(), Name: "Task 2", TaskType: "backup", CronExpression: "0 1 * * *", CreatedBy: uuid.New(), UpdatedBy: uuid.New()},
		}
		mockSvc.On("FindAllPaginated", mock.Anything, (*uuid.UUID)(nil), 1, 20).Return(tasks, int64(2), nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks?page=1&page_size=20", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := h.GetAll(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp map[string]interface{}
		err = json.Unmarshal(rec.Body.Bytes(), &resp)
		require.NoError(t, err)
		data := resp["data"].(map[string]interface{})
		items := data["items"].([]interface{})
		assert.Len(t, items, 2)
		assert.Equal(t, float64(2), data["total"])
		assert.Equal(t, float64(1), data["page"])
		assert.Equal(t, float64(20), data["page_size"])
		assert.Equal(t, float64(1), data["total_pages"])
	})

	t.Run("success retrieve list with organization context", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		orgID := uuid.New()
		tasks := []domain.ScheduledTask{
			{ID: uuid.New(), OrganizationID: &orgID, Name: "Org Task", TaskType: "sync", CronExpression: "0 0 * * *", CreatedBy: uuid.New(), UpdatedBy: uuid.New()},
		}
		mockSvc.On("FindAllPaginated", mock.Anything, &orgID, 1, 20).Return(tasks, int64(1), nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("organization_id", orgID)

		err := h.GetAll(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		mockSvc.On("FindAllPaginated", mock.Anything, (*uuid.UUID)(nil), 1, 20).Return(nil, int64(0), errors.New("db failure"))

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := h.GetAll(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("invalid query params validation returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks?page_size=500", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := h.GetAll(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestScheduledTaskHandler_GetByID(t *testing.T) {
	e := echo.New()

	t.Run("success get task by ID", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		task := &domain.ScheduledTask{
			ID:             taskID,
			Name:           "Backup Task",
			TaskType:       "backup",
			CronExpression: "0 0 * * *",
			Timezone:       "UTC",
			CreatedBy:      uuid.New(),
			UpdatedBy:      uuid.New(),
		}
		mockSvc.On("GetByID", mock.Anything, taskID).Return(task, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks/"+taskID.String(), nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())

		err := h.GetByID(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("invalid UUID param returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks/not-a-uuid", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("not-a-uuid")

		err := h.GetByID(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("task not found returns 404", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		mockSvc.On("GetByID", mock.Anything, taskID).Return(nil, apperrors.ErrNotFound)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks/"+taskID.String(), nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())

		err := h.GetByID(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("service internal error returns 500", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		mockSvc.On("GetByID", mock.Anything, taskID).Return(nil, errors.New("db error"))

		req := httptest.NewRequest(http.MethodGet, "/api/v1/scheduled-tasks/"+taskID.String(), nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())

		err := h.GetByID(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestScheduledTaskHandler_Update(t *testing.T) {
	e := echo.New()

	t.Run("success update task", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		userID := uuid.New()
		taskID := uuid.New()

		existing := &domain.ScheduledTask{
			ID:             taskID,
			Name:           "Original Name",
			TaskType:       "sync",
			CronExpression: "0 0 * * *",
			Timezone:       "UTC",
			CreatedBy:      userID,
			UpdatedBy:      userID,
		}

		mockSvc.On("GetByID", mock.Anything, taskID).Return(existing, nil)
		mockSvc.On("Update", mock.Anything, mock.MatchedBy(func(task *domain.ScheduledTask) bool {
			return task.ID == taskID && task.Name == "Updated Name" && task.UpdatedBy == userID
		})).Return(nil)

		newName := "Updated Name"
		newCron := "0 12 * * *"
		body := map[string]interface{}{
			"name":            newName,
			"cron_expression": newCron,
		}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPut, "/api/v1/scheduled-tasks/"+taskID.String(), bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Update(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("invalid UUID param returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		req := httptest.NewRequest(http.MethodPut, "/api/v1/scheduled-tasks/not-a-uuid", bytes.NewReader([]byte("{}")))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("not-a-uuid")

		err := h.Update(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("invalid JSON body returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		req := httptest.NewRequest(http.MethodPut, "/api/v1/scheduled-tasks/"+taskID.String(), bytes.NewReader([]byte("not json")))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())

		err := h.Update(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		req := httptest.NewRequest(http.MethodPut, "/api/v1/scheduled-tasks/"+taskID.String(), bytes.NewReader([]byte("{}")))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())

		err := h.Update(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("task not found returns 404", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		userID := uuid.New()
		mockSvc.On("GetByID", mock.Anything, taskID).Return(nil, apperrors.ErrNotFound)

		req := httptest.NewRequest(http.MethodPut, "/api/v1/scheduled-tasks/"+taskID.String(), bytes.NewReader([]byte("{}")))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Update(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("service update fails with error returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		userID := uuid.New()

		existing := &domain.ScheduledTask{
			ID: taskID,
		}
		mockSvc.On("GetByID", mock.Anything, taskID).Return(existing, nil)
		mockSvc.On("Update", mock.Anything, mock.Anything).Return(errors.New("invalid cron schedule"))

		name := "New Name"
		body := map[string]interface{}{"name": name}
		bodyBytes, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPut, "/api/v1/scheduled-tasks/"+taskID.String(), bytes.NewReader(bodyBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Update(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestScheduledTaskHandler_SoftDelete(t *testing.T) {
	e := echo.New()

	t.Run("success soft delete", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		userID := uuid.New()

		mockSvc.On("SoftDelete", mock.Anything, taskID, userID).Return(nil)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/scheduled-tasks/"+taskID.String(), nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.SoftDelete(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("invalid UUID param returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/scheduled-tasks/bad-uuid", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("bad-uuid")

		err := h.SoftDelete(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/scheduled-tasks/"+taskID.String(), nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())

		err := h.SoftDelete(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("not found returns 404", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		userID := uuid.New()
		mockSvc.On("SoftDelete", mock.Anything, taskID, userID).Return(apperrors.ErrNotFound)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/scheduled-tasks/"+taskID.String(), nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.SoftDelete(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("service internal error returns 500", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		userID := uuid.New()
		mockSvc.On("SoftDelete", mock.Anything, taskID, userID).Return(errors.New("db error"))

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/scheduled-tasks/"+taskID.String(), nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.SoftDelete(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestScheduledTaskHandler_Trigger(t *testing.T) {
	e := echo.New()

	t.Run("success trigger returns 202", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		eventBus := domain.NewEventBus(10)
		h := handler.NewScheduledTaskHandler(mockSvc, eventBus, nil)

		taskID := uuid.New()
		userID := uuid.New()

		mockSvc.On("Trigger", mock.Anything, taskID, userID, eventBus).Return(nil)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks/"+taskID.String()+"/trigger", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Trigger(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusAccepted, rec.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("invalid UUID param returns 400", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks/invalid-id/trigger", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues("invalid-id")

		err := h.Trigger(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks/"+taskID.String()+"/trigger", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())

		err := h.Trigger(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("not found returns 404", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		userID := uuid.New()
		mockSvc.On("Trigger", mock.Anything, taskID, userID, (*domain.EventBus)(nil)).Return(apperrors.ErrNotFound)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks/"+taskID.String()+"/trigger", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Trigger(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("service internal error returns 500", func(t *testing.T) {
		mockSvc := new(mockScheduledTaskService)
		h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

		taskID := uuid.New()
		userID := uuid.New()
		mockSvc.On("Trigger", mock.Anything, taskID, userID, (*domain.EventBus)(nil)).Return(errors.New("trigger failed"))

		req := httptest.NewRequest(http.MethodPost, "/api/v1/scheduled-tasks/"+taskID.String()+"/trigger", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(taskID.String())
		c.Set("user", &auth.Claims{UserID: userID.String()})

		err := h.Trigger(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestScheduledTaskHandler_SetEventBus(t *testing.T) {
	mockSvc := new(mockScheduledTaskService)
	h := handler.NewScheduledTaskHandler(mockSvc, nil, nil)

	eventBus := domain.NewEventBus(10)
	h.SetEventBus(eventBus)
	// Verified without error
}
