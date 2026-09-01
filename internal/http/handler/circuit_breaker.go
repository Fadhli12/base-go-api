package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/labstack/echo/v4"
)

// CircuitBreakerHandler handles circuit breaker management HTTP endpoints.
type CircuitBreakerHandler struct {
	service      *service.CircuitBreakerService
	auditService *service.AuditService
	enforcer     *permission.Enforcer
}

// NewCircuitBreakerHandler creates a new CircuitBreakerHandler instance.
func NewCircuitBreakerHandler(
	service *service.CircuitBreakerService,
	auditService *service.AuditService,
	enforcer *permission.Enforcer,
) *CircuitBreakerHandler {
	return &CircuitBreakerHandler{
		service:      service,
		auditService: auditService,
		enforcer:     enforcer,
	}
}

// List handles GET /circuit-breakers — list all registered circuit breakers.
func (h *CircuitBreakerHandler) List(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	log.Info(ctx, "listing circuit breakers")

	breakers, err := h.service.ListBreakers(ctx)
	if err != nil {
		log.Error(ctx, "failed to list circuit breakers", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list circuit breakers"))
	}

	// ListBreakers returns []*CircuitBreakerResponse; convert to value slice for the response DTO
	breakerResponses := make([]domain.CircuitBreakerResponse, len(breakers))
	for i, b := range breakers {
		breakerResponses[i] = *b
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, domain.CircuitBreakerListResponse{
		Breakers: breakerResponses,
	}))
}

// GetByID handles GET /circuit-breakers/:name — get a circuit breaker by name.
func (h *CircuitBreakerHandler) GetByID(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	name := c.Param("name")
	if name == "" {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Circuit breaker name is required"))
	}

	log.Info(ctx, "fetching circuit breaker",
		log.String("name", name),
	)

	result, err := h.service.GetBreaker(ctx, name)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Circuit breaker not found"))
		}
		log.Error(ctx, "failed to get circuit breaker",
			log.String("name", name),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve circuit breaker"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, result))
}

// Reset handles POST /circuit-breakers/:name/reset — manually reset a circuit breaker.
func (h *CircuitBreakerHandler) Reset(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	name := c.Param("name")
	if name == "" {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Circuit breaker name is required"))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Warn(ctx, "reset circuit breaker failed - not authenticated")
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	log.Info(ctx, "resetting circuit breaker",
		log.String("name", name),
		log.String("user_id", userID.String()),
	)

	result, err := h.service.ResetBreaker(ctx, name, userID.String())
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(http.StatusNotFound, response.ErrorWithContext(c, "NOT_FOUND", "Circuit breaker not found"))
		}
		log.Error(ctx, "failed to reset circuit breaker",
			log.String("name", name),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to reset circuit breaker"))
	}

	// Audit log
	if h.auditService != nil {
		afterJSON, _ := json.Marshal(result)
		_ = h.auditService.LogAction(ctx, userID, domain.AuditActionUpdate, "circuit_breaker", name, nil, afterJSON, c.RealIP(), c.Request().UserAgent())
	}

	log.Info(ctx, "circuit breaker reset successfully",
		log.String("name", name),
		log.String("previous_state", result.PreviousState),
		log.String("new_state", result.NewState),
	)

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, result))
}

// RegisterRoutes registers all circuit breaker routes on the given Echo group.
func (h *CircuitBreakerHandler) RegisterRoutes(api *echo.Group, jwtSecret string) {
	breakers := api.Group("/circuit-breakers")

	// All circuit breaker routes require JWT authentication
	breakers.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))

	// View operations require circuit_breaker:view permission
	breakers.Use(middleware.RequirePermission(h.enforcer, "circuit_breaker", "view"))

	breakers.GET("", h.List)
	breakers.GET("/:name", h.GetByID)

	// Reset requires circuit_breaker:manage permission (separate group)
	breakersManage := api.Group("/circuit-breakers")
	breakersManage.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))
	breakersManage.Use(middleware.ExtractOrganizationID())
	breakersManage.Use(middleware.RequirePermission(h.enforcer, "circuit_breaker", "manage"))
	breakersManage.POST("/:name/reset", h.Reset)
}
