package handler

import (
	"net/http"

	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/request"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

type RecoveryHandler struct {
	recoveryService *service.RecoveryService
	enforcer        *permission.Enforcer
}

func NewRecoveryHandler(recoveryService *service.RecoveryService, enforcer *permission.Enforcer) *RecoveryHandler {
	return &RecoveryHandler{
		recoveryService: recoveryService,
		enforcer:        enforcer,
	}
}

// RegisterRoutes registers recovery routes on the given Echo group
func (h *RecoveryHandler) RegisterRoutes(api *echo.Group, jwtSecret string) {
	g := api.Group("/recovery")
	g.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))

	// GET /api/v1/recovery/:resource_type (needs view)
	listGroup := g.Group("")
	listGroup.Use(middleware.RequirePermission(h.enforcer, "recovery", "view"))
	listGroup.GET("/:resource_type", h.ListDeleted)

	// POST /api/v1/recovery/:resource_type/:id/restore (needs manage)
	restoreGroup := g.Group("")
	restoreGroup.Use(middleware.RequirePermission(h.enforcer, "recovery", "manage"))
	restoreGroup.POST("/:resource_type/:id/restore", h.RestoreDeleted)
}

// ListDeletedResponse is a generic paginated response
type ListDeletedResponse struct {
	Items  interface{} `json:"items"`
	Total  int64       `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
}

func (h *RecoveryHandler) ListDeleted(c echo.Context) error {
	var req request.ListDeletedRequest
	if err := c.Bind(&req); err != nil {
		req.Limit = 20
		req.Offset = 0
	}
	req.ResourceType = c.Param("resource_type")
	req.SetDefaults()

	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	items, total, err := h.recoveryService.ListDeleted(c.Request().Context(), req.ResourceType, req.Limit, req.Offset)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list deleted resources"))
	}

	resp := ListDeletedResponse{
		Items:  items,
		Total:  total,
		Limit:  req.Limit,
		Offset: req.Offset,
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, resp))
}

func (h *RecoveryHandler) RestoreDeleted(c echo.Context) error {
	actorID, err := middleware.GetUserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	var req request.RestoreDeletedRequest
	req.ResourceType = c.Param("resource_type")
	req.ID = c.Param("id")

	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	id, err := uuid.Parse(req.ID)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid resource ID"))
	}

	err = h.recoveryService.RestoreDeleted(c.Request().Context(), req.ResourceType, id, actorID)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to restore resource"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]string{
		"message": "Resource restored successfully",
		"id":      req.ID,
	}))
}
