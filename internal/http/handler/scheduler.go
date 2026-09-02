package handler

import (
	"errors"
	"math"
	"net/http"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/request"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// ScheduledTaskHandler handles scheduled tasks endpoints
type ScheduledTaskHandler struct {
	schedulerService service.ScheduledTaskService
	eventBus         *domain.EventBus
	enforcer         *permission.Enforcer
}

// NewScheduledTaskHandler creates a new ScheduledTaskHandler instance
func NewScheduledTaskHandler(schedulerService service.ScheduledTaskService, eventBus *domain.EventBus, enforcer *permission.Enforcer) *ScheduledTaskHandler {
	return &ScheduledTaskHandler{
		schedulerService: schedulerService,
		eventBus:         eventBus,
		enforcer:         enforcer,
	}
}

// SetEventBus sets the event bus reference
func (h *ScheduledTaskHandler) SetEventBus(eb *domain.EventBus) {
	h.eventBus = eb
}

// RegisterRoutes registers scheduled task routes on the given Echo group
func (h *ScheduledTaskHandler) RegisterRoutes(api *echo.Group, jwtSecret string) {
	g := api.Group("/scheduled-tasks")
	g.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))
	g.Use(middleware.ExtractOrganizationID())

	// view routes
	viewGroup := g.Group("")
	viewGroup.Use(middleware.RequirePermission(h.enforcer, "scheduler", "view"))
	viewGroup.GET("", h.GetAll)
	viewGroup.GET("/:id", h.GetByID)

	// manage routes
	manageGroup := g.Group("")
	manageGroup.Use(middleware.RequirePermission(h.enforcer, "scheduler", "manage"))
	manageGroup.POST("", h.Create)
	manageGroup.PUT("/:id", h.Update)
	manageGroup.DELETE("/:id", h.SoftDelete)

	// trigger routes
	triggerGroup := g.Group("")
	triggerGroup.Use(middleware.RequirePermission(h.enforcer, "scheduler", "trigger"))
	triggerGroup.POST("/:id/trigger", h.Trigger)
}

// Create handles creating a new scheduled task
//
//	@Summary		Create a new scheduled task
//	@Description	Create a new scheduled task with cron expression
//	@Tags			scheduled-tasks
//	@Accept			json
//	@Produce		json
//	@Param			request	body		request.CreateScheduledTaskRequest	true	"Scheduled task details"
//	@Success		201		{object}	response.Envelope{data=domain.ScheduledTaskResponse}
//	@Failure		400		{object}	response.Envelope	"Invalid request"
//	@Failure		500		{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/scheduled-tasks [post]
func (h *ScheduledTaskHandler) Create(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	var req request.CreateScheduledTaskRequest
	if err := c.Bind(&req); err != nil {
		log.Error(ctx, "failed to bind request", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid request body"))
	}

	if err := req.Validate(); err != nil {
		log.Warn(ctx, "validation failed", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Unauthorized"))
	}

	var orgID *uuid.UUID
	if oid, ok := middleware.GetOrganizationID(c); ok && oid != uuid.Nil {
		orgID = &oid
	}

	tz := req.Timezone
	if tz == "" {
		tz = "UTC"
	}

	task := &domain.ScheduledTask{
		OrganizationID: orgID,
		Name:           req.Name,
		Description:    req.Description,
		TaskType:       req.TaskType,
		CronExpression: req.CronExpression,
		Timezone:       tz,
		Payload:        req.Payload,
		IsActive:       true,
		CreatedBy:      userID,
		UpdatedBy:      userID,
	}

	if req.IsActive != nil {
		task.IsActive = *req.IsActive
	}

	if err := h.schedulerService.Create(ctx, task); err != nil {
		log.Error(ctx, "failed to create scheduled task", logger.Err(err))
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	return c.JSON(http.StatusCreated, response.SuccessWithContext(c, task.ToResponse()))
}

// GetAll handles listing scheduled tasks
//
//	@Summary		Get all scheduled tasks
//	@Description	Retrieve a paginated list of scheduled tasks
//	@Tags			scheduled-tasks
//	@Accept			json
//	@Produce		json
//	@Param			page		query		int	false	"Page number (default: 1)"
//	@Param			page_size	query		int	false	"Items per page (default: 20, max: 100)"
//	@Success		200			{object}	response.Envelope{data=domain.ListScheduledTasksResponse}
//	@Failure		400			{object}	response.Envelope	"Invalid query params"
//	@Failure		500			{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/scheduled-tasks [get]
func (h *ScheduledTaskHandler) GetAll(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	var query request.ListScheduledTasksQuery
	if err := c.Bind(&query); err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid query parameters"))
	}

	if err := query.Validate(); err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	var orgID *uuid.UUID
	if oid, ok := middleware.GetOrganizationID(c); ok && oid != uuid.Nil {
		orgID = &oid
	}

	tasks, total, err := h.schedulerService.FindAllPaginated(ctx, orgID, query.Page, query.PageSize)
	if err != nil {
		log.Error(ctx, "failed to retrieve scheduled tasks", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve scheduled tasks"))
	}

	items := make([]domain.ScheduledTaskResponse, len(tasks))
	for i, t := range tasks {
		items[i] = t.ToResponse()
	}

	totalPages := int(math.Ceil(float64(total) / float64(query.PageSize)))
	resp := domain.ListScheduledTasksResponse{
		Items:      items,
		Total:      total,
		Page:       query.Page,
		PageSize:   query.PageSize,
		TotalPages: totalPages,
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, resp))
}

// GetByID handles retrieving a single scheduled task by ID
//
//	@Summary		Get scheduled task by ID
//	@Description	Retrieve details of a single scheduled task by ID
//	@Tags			scheduled-tasks
//	@Accept			json
//	@Produce		json
//	@Param			id	path		string	true	"Scheduled Task ID"
//	@Success		200	{object}	response.Envelope{data=domain.ScheduledTaskResponse}
//	@Failure		400	{object}	response.Envelope	"Invalid ID"
//	@Failure		404	{object}	response.Envelope	"Scheduled task not found"
//	@Router			/api/v1/scheduled-tasks/{id} [get]
func (h *ScheduledTaskHandler) GetByID(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid task ID"))
	}

	task, err := h.schedulerService.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Scheduled task not found"))
		}
		log.Error(ctx, "failed to retrieve scheduled task", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve scheduled task"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, task.ToResponse()))
}

// Update handles updating a scheduled task
//
//	@Summary		Update a scheduled task
//	@Description	Update a scheduled task by ID
//	@Tags			scheduled-tasks
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string								true	"Scheduled Task ID"
//	@Param			request	body		request.UpdateScheduledTaskRequest	true	"Scheduled task details"
//	@Success		200		{object}	response.Envelope{data=domain.ScheduledTaskResponse}
//	@Failure		400		{object}	response.Envelope	"Invalid request"
//	@Failure		404		{object}	response.Envelope	"Scheduled task not found"
//	@Router			/api/v1/scheduled-tasks/{id} [put]
func (h *ScheduledTaskHandler) Update(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid task ID"))
	}

	var req request.UpdateScheduledTaskRequest
	if err := c.Bind(&req); err != nil {
		log.Error(ctx, "failed to bind request", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid request body"))
	}

	if err := req.Validate(); err != nil {
		log.Warn(ctx, "validation failed", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Unauthorized"))
	}

	existing, err := h.schedulerService.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Scheduled task not found"))
		}
		log.Error(ctx, "failed to retrieve scheduled task", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve scheduled task"))
	}

	if req.Name != nil {
		existing.Name = *req.Name
	}
	if req.Description != nil {
		existing.Description = *req.Description
	}
	if req.TaskType != nil {
		existing.TaskType = *req.TaskType
	}
	if req.CronExpression != nil {
		existing.CronExpression = *req.CronExpression
	}
	if req.Timezone != nil {
		existing.Timezone = *req.Timezone
	}
	if req.Payload != nil {
		existing.Payload = req.Payload
	}
	if req.IsActive != nil {
		existing.IsActive = *req.IsActive
	}
	existing.UpdatedBy = userID

	if err := h.schedulerService.Update(ctx, existing); err != nil {
		log.Error(ctx, "failed to update scheduled task", logger.Err(err))
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Scheduled task not found"))
		}
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, existing.ToResponse()))
}

// SoftDelete handles deleting a scheduled task
//
//	@Summary		Delete a scheduled task
//	@Description	Soft delete a scheduled task by ID
//	@Tags			scheduled-tasks
//	@Accept			json
//	@Produce		json
//	@Param			id	path		string	true	"Scheduled Task ID"
//	@Success		200	{object}	response.Envelope{data=map[string]string}
//	@Failure		400	{object}	response.Envelope	"Invalid ID"
//	@Failure		404	{object}	response.Envelope	"Scheduled task not found"
//	@Router			/api/v1/scheduled-tasks/{id} [delete]
func (h *ScheduledTaskHandler) SoftDelete(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid task ID"))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Unauthorized"))
	}

	if err := h.schedulerService.SoftDelete(ctx, id, userID); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Scheduled task not found"))
		}
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "failed to delete scheduled task", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to delete scheduled task"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]string{"message": "Scheduled task deleted successfully"}))
}

// Trigger handles manually executing a scheduled task
//
//	@Summary		Manually trigger a scheduled task
//	@Description	Asynchronously trigger a scheduled task immediately
//	@Tags			scheduled-tasks
//	@Accept			json
//	@Produce		json
//	@Param			id	path		string	true	"Scheduled Task ID"
//	@Success		202	{object}	response.Envelope{data=map[string]string}
//	@Failure		400	{object}	response.Envelope	"Invalid ID"
//	@Failure		404	{object}	response.Envelope	"Scheduled task not found"
//	@Router			/api/v1/scheduled-tasks/{id}/trigger [post]
func (h *ScheduledTaskHandler) Trigger(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid task ID"))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Unauthorized"))
	}

	if err := h.schedulerService.Trigger(ctx, id, userID, h.eventBus); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Scheduled task not found"))
		}
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "failed to trigger scheduled task", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to trigger scheduled task"))
	}

	return c.JSON(http.StatusAccepted, response.SuccessWithContext(c, map[string]string{"message": "Scheduled task execution triggered"}))
}
