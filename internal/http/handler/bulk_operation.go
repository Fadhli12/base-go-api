package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/request"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// BulkOperationHandler handles bulk operation endpoints
type BulkOperationHandler struct {
	service  *service.BulkOperationService
	enforcer *permission.Enforcer
}

// NewBulkOperationHandler creates a new BulkOperationHandler instance
func NewBulkOperationHandler(service *service.BulkOperationService, enforcer *permission.Enforcer) *BulkOperationHandler {
	return &BulkOperationHandler{
		service:  service,
		enforcer: enforcer,
	}
}

// RegisterRoutes registers bulk operation routes on the given Echo group
func (h *BulkOperationHandler) RegisterRoutes(api *echo.Group, jwtSecret string) {
	g := api.Group("/bulk")
	g.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     jwtSecret,
		ContextKey: "user",
	}))

	// POST /bulk/:resource_type (needs bulk:create)
	createGroup := g.Group("")
	createGroup.Use(middleware.RequirePermission(h.enforcer, "bulk", "create"))
	createGroup.POST("/:resource_type", h.Submit)

	// GET /bulk and GET /bulk/:id (needs bulk:view)
	viewGroup := g.Group("")
	viewGroup.Use(middleware.RequirePermission(h.enforcer, "bulk", "view"))
	viewGroup.GET("", h.List)
	viewGroup.GET("/:id", h.Get)

	// POST /bulk/:id/cancel (needs bulk:cancel)
	cancelGroup := g.Group("")
	cancelGroup.Use(middleware.RequirePermission(h.enforcer, "bulk", "cancel"))
	cancelGroup.POST("/:id/cancel", h.Cancel)
}

// Submit handles submitting a new bulk operation
//
//	@Summary		Submit bulk operation
//	@Description	Submit a batch of items to be processed asynchronously for a resource type
//	@Tags			bulk
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			resource_type	path		string						true	"Resource Type"
//	@Param			request			body		request.SubmitBulkRequest	true	"Bulk operation details"
//	@Success		202				{object}	response.Envelope{data=domain.BulkOperationResponse}
//	@Failure		400				{object}	response.Envelope	"Invalid request"
//	@Failure		401				{object}	response.Envelope	"Unauthorized"
//	@Failure		403				{object}	response.Envelope	"Access denied"
//	@Failure		500				{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/bulk/{resource_type} [post]
func (h *BulkOperationHandler) Submit(c echo.Context) error {
	ctx := c.Request().Context()
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Unauthorized"))
	}

	var orgID *uuid.UUID
	if oid, ok := middleware.GetOrganizationID(c); ok && oid != uuid.Nil {
		orgID = &oid
	}

	resourceType := c.Param("resource_type")
	if resourceType == "" {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Resource type is required"))
	}

	var req request.SubmitBulkRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid request body"))
	}

	if err := req.Validate(); err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	createReq := &domain.BulkOperationCreateRequest{
		ResourceType: resourceType,
		Action:       req.Action,
		Payload:      req.Payload,
	}

	resp, err := h.service.Submit(ctx, userID, orgID, createReq)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to submit bulk operation"))
	}

	return c.JSON(http.StatusAccepted, response.SuccessWithContext(c, resp))
}

// List handles listing bulk operations
//
//	@Summary		List bulk operations
//	@Description	Retrieve a paginated list of bulk operations
//	@Tags			bulk
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			status	query		string	false	"Filter by status (pending, processing, completed, failed, cancelled)"
//	@Param			limit	query		int		false	"Items per page (default: 20, max: 100)"
//	@Param			offset	query		int		false	"Offset for pagination (default: 0)"
//	@Success		200		{object}	response.Envelope{data=map[string]interface{}}
//	@Failure		401		{object}	response.Envelope	"Unauthorized"
//	@Failure		500		{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/bulk [get]
func (h *BulkOperationHandler) List(c echo.Context) error {
	ctx := c.Request().Context()
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Unauthorized"))
	}

	var orgID *uuid.UUID
	if oid, ok := middleware.GetOrganizationID(c); ok && oid != uuid.Nil {
		orgID = &oid
	}

	limit := 20
	if limitStr := c.QueryParam("limit"); limitStr != "" {
		if parsed, err := strconv.Atoi(limitStr); err == nil && parsed > 0 {
			limit = min(parsed, 100)
		}
	}

	offset := 0
	if offsetStr := c.QueryParam("offset"); offsetStr != "" {
		if parsed, err := strconv.Atoi(offsetStr); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	status := c.QueryParam("status")

	params := repository.ListBulkOperationsParams{
		OrganizationID: orgID,
		Status:         status,
		Limit:          limit,
		Offset:         offset,
	}
	if orgID == nil {
		params.UserID = &userID
	}

	items, total, err := h.service.List(ctx, params)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list bulk operations"))
	}

	resp := map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, resp))
}

// Get handles retrieving a single bulk operation by ID
//
//	@Summary		Get bulk operation by ID
//	@Description	Retrieve details of a single bulk operation by ID
//	@Tags			bulk
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Bulk Operation ID"
//	@Success		200	{object}	response.Envelope{data=domain.BulkOperationResponse}
//	@Failure		400	{object}	response.Envelope	"Invalid ID"
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		404	{object}	response.Envelope	"Bulk operation not found"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/bulk/{id} [get]
func (h *BulkOperationHandler) Get(c echo.Context) error {
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid bulk operation ID"))
	}

	var orgID *uuid.UUID
	if oid, ok := middleware.GetOrganizationID(c); ok && oid != uuid.Nil {
		orgID = &oid
	}

	resp, err := h.service.Get(ctx, id, orgID)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Bulk operation not found"))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve bulk operation"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, resp))
}

// Cancel handles cancelling a pending or processing bulk operation
//
//	@Summary		Cancel bulk operation
//	@Description	Cancel a pending or processing bulk operation by ID
//	@Tags			bulk
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Bulk Operation ID"
//	@Success		200	{object}	response.Envelope{data=map[string]string}
//	@Failure		400	{object}	response.Envelope	"Invalid ID or cannot cancel operation"
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		404	{object}	response.Envelope	"Bulk operation not found"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/bulk/{id}/cancel [post]
func (h *BulkOperationHandler) Cancel(c echo.Context) error {
	ctx := c.Request().Context()
	userID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Unauthorized"))
	}

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid bulk operation ID"))
	}

	var orgID *uuid.UUID
	if oid, ok := middleware.GetOrganizationID(c); ok && oid != uuid.Nil {
		orgID = &oid
	}

	if err := h.service.Cancel(ctx, id, orgID, userID); err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Bulk operation not found"))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to cancel bulk operation"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]string{
		"message": "Bulk operation cancelled successfully",
	}))
}
