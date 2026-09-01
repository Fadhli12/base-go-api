package handler

import (
	"net/http"

	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/service"
	"github.com/labstack/echo/v4"
)

type DetailedHealthHandler struct {
	service      *service.DetailedHealthService
	auditService *service.AuditService
	enforcer     *permission.Enforcer
}

func NewDetailedHealthHandler(
	svc *service.DetailedHealthService,
	auditService *service.AuditService,
	enforcer *permission.Enforcer,
) *DetailedHealthHandler {
	return &DetailedHealthHandler{
		service:      svc,
		auditService: auditService,
		enforcer:     enforcer,
	}
}

func (h *DetailedHealthHandler) Detailed(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	report, err := h.service.Check(ctx)
	if err != nil {
		log.Error(ctx, "detailed health check failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Health check failed"))
	}

	userID, _ := middleware.GetUserID(c)
	_ = h.auditService.LogAction(
		ctx,
		userID,
		"view",
		"health",
		"system",
		nil,
		map[string]string{"status": string(report.Status)},
		c.RealIP(),
		c.Request().UserAgent(),
	)

	if report.Status == service.StatusUnhealthy {
		return c.JSON(http.StatusServiceUnavailable, response.ErrorWithContextAndDetails(
			c, "UNHEALTHY", "One or more components are unhealthy", report,
		))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, report))
}

func (h *DetailedHealthHandler) RegisterRoutes(api *echo.Group, jwtSecret string) {
	health := api.Group("/health")
	health.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))
	health.Use(middleware.RequirePermission(h.enforcer, "health", "view"))
	health.GET("/detailed", h.Detailed)
}
