package handler

import (
	"net/http"
	"time"

	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/labstack/echo/v4"
	"github.com/google/uuid"
)

// InboundWebhookHandler handles inbound webhook HTTP endpoints.
type InboundWebhookHandler struct {
	service      *service.InboundWebhookService
	worker       *service.InboundWebhookWorker
	enforcer     *permission.Enforcer
	rateLimiter  *service.InboundWebhookRateLimiter
	configRepo   repository.InboundWebhookConfigRepository
}

// NewInboundWebhookHandler creates a new InboundWebhookHandler instance.
func NewInboundWebhookHandler(
	svc *service.InboundWebhookService,
	worker *service.InboundWebhookWorker,
	enforcer *permission.Enforcer,
	configRepo repository.InboundWebhookConfigRepository,
	rateLimiter *service.InboundWebhookRateLimiter,
) *InboundWebhookHandler {
	return &InboundWebhookHandler{
		service:      svc,
		worker:       worker,
		enforcer:     enforcer,
		configRepo:   configRepo,
		rateLimiter:  rateLimiter,
	}
}

// RegisterRoutes registers inbound webhook routes.
func (h *InboundWebhookHandler) RegisterRoutes(g *echo.Group, jwtSecret string) {
	// Public ingestion endpoint with signature verification and rate limiting
	ingest := g.Group("/webhooks/inbound")
	ingest.Use(middleware.InboundWebhookRateLimit(middleware.InboundWebhookRateLimitConfig{
		Limiter: h.rateLimiter,
	}))
	ingest.Use(middleware.InboundWebhookVerify(middleware.InboundWebhookVerifyConfig{
		ConfigRepo:       h.configRepo,
		ToleranceSeconds: 300,
		GracePeriod:      24 * time.Hour,
		MaxPayloadSize:   1024 * 1024,
	}))
	ingest.POST("/:path", h.Ingest)

	// Admin management endpoints - split by permission level
	inbound := g.Group("/inbound-webhooks")
	inbound.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     jwtSecret,
		ContextKey: "user",
	}))

	// View routes (GET) - require inbound_webhook:view
	view := inbound.Group("")
	view.Use(middleware.RequirePermission(h.enforcer, "inbound_webhook", "view"))
	view.GET("", h.ListConfigs)
	view.GET("/:id", h.GetConfig)
	view.GET("/:id/deliveries", h.ListDeliveries)
	view.GET("/deliveries/:id", h.GetDelivery)

	// Manage routes (POST/PUT/DELETE) - require inbound_webhook:manage + audit logging
	manage := inbound.Group("")
	manage.Use(middleware.RequirePermission(h.enforcer, "inbound_webhook", "manage"))
	manage.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
		Skipper: func(c echo.Context) bool {
			// Skip audit for GET requests (shouldn't reach here anyway)
			return c.Request().Method == http.MethodGet
		},
	}))
	manage.POST("", h.CreateConfig)
	manage.PUT("/:id", h.UpdateConfig)
	manage.DELETE("/:id", h.DeleteConfig)
	manage.POST("/:id/rotate-secret", h.RotateSecret)
	manage.POST("/deliveries/:id/replay", h.ReplayDelivery)
}

// Ingest handles public webhook ingestion (no JWT - signature verification is auth).
func (h *InboundWebhookHandler) Ingest(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	// Get verification result from middleware
	result := middleware.GetVerifyResultFromContext(c)
	if result == nil {
		log.Warn(ctx, "ingest failed - no verification result")
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "Signature verification failed"))
	}

	// Convert middleware result to service result
	svcResult := &service.InboundWebhookVerifyResult{
		Config:    result.Config,
		Body:      result.Body,
		Signature: result.Signature,
		Timestamp: result.Timestamp,
		Provider:  result.Provider,
		EventType: result.EventType,
		Headers:   result.Headers,
	}

	// Create delivery record
	delivery, err := h.service.Ingest(ctx, svcResult)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "ingest failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to process webhook"))
	}

	return c.JSON(http.StatusAccepted, response.SuccessWithContext(c, delivery.ToResponse()))
}

// CreateConfig creates a new inbound webhook configuration.
func (h *InboundWebhookHandler) CreateConfig(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	orgID, hasOrgID := middleware.GetOrganizationID(c)

	var req service.CreateInboundWebhookConfigDTO
	if err := c.Bind(&req); err != nil {
		log.Error(ctx, "failed to bind request", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid request body"))
	}

	if err := validateCreateDTO(&req); err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "VALIDATION_ERROR", err.Error()))
	}

	var orgIDPtr *uuid.UUID
	if hasOrgID && orgID != uuid.Nil {
		orgIDPtr = &orgID
	}

	config, err := h.service.CreateConfig(ctx, orgIDPtr, &req)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "create config failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to create config"))
	}

	return c.JSON(http.StatusCreated, response.SuccessWithContext(c, config.ToCreateResponse()))
}

func validateCreateDTO(req *service.CreateInboundWebhookConfigDTO) error {
	if req.Name == "" {
		return apperrors.NewAppError("VALIDATION_ERROR", "name is required", 422)
	}
	if req.Provider != "stripe" && req.Provider != "github" && req.Provider != "slack" && req.Provider != "custom" {
		return apperrors.NewAppError("VALIDATION_ERROR", "invalid provider", 422)
	}
	return nil
}

func parseUUIDParam(c echo.Context, param string) (uuid.UUID, error) {
	return uuid.Parse(c.Param(param))
}

// ListConfigs lists inbound webhook configurations.
func (h *InboundWebhookHandler) ListConfigs(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	orgID, hasOrgID := middleware.GetOrganizationID(c)

	activeOnly := c.QueryParam("active") == "true"
	page := 1
	pageSize := 20

	if p := c.QueryParam("page"); p != "" {
		if parsed, err := parseIntParam(p); err == nil && parsed > 0 {
			page = parsed
		}
	}
	if ps := c.QueryParam("page_size"); ps != "" {
		if parsed, err := parseIntParam(ps); err == nil && parsed > 0 {
			pageSize = parsed
			if pageSize > 100 {
				pageSize = 100
			}
		}
	}

	var orgIDPtr *uuid.UUID
	if hasOrgID && orgID != uuid.Nil {
		orgIDPtr = &orgID
	}

	configs, total, err := h.service.ListConfigs(ctx, orgIDPtr, activeOnly, page, pageSize)
	if err != nil {
		log.Error(ctx, "list configs failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list configs"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]interface{}{
		"configs": configs,
		"total":   total,
		"page":    page,
		"page_size": pageSize,
	}))
}

// GetConfig gets a single inbound webhook configuration.
func (h *InboundWebhookHandler) GetConfig(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	config, err := h.service.GetConfig(ctx, id)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "get config failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to get config"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, config.ToResponse()))
}

// UpdateConfig updates an inbound webhook configuration.
func (h *InboundWebhookHandler) UpdateConfig(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	var req service.UpdateInboundWebhookConfigDTO
	if err := c.Bind(&req); err != nil {
		log.Error(ctx, "failed to bind request", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid request body"))
	}

	config, err := h.service.UpdateConfig(ctx, id, &req)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "update config failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to update config"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, config.ToResponse()))
}

// DeleteConfig deletes an inbound webhook configuration.
func (h *InboundWebhookHandler) DeleteConfig(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	if err := h.service.DeleteConfig(ctx, id); err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "delete config failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to delete config"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]string{
		"message": "Config deleted successfully",
	}))
}

// ListDeliveries lists deliveries for a config.
func (h *InboundWebhookHandler) ListDeliveries(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	configID, err := parseUUIDParam(c, "id")
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	page := 1
	pageSize := 20

	if p := c.QueryParam("page"); p != "" {
		if parsed, err := parseIntParam(p); err == nil && parsed > 0 {
			page = parsed
		}
	}
	if ps := c.QueryParam("page_size"); ps != "" {
		if parsed, err := parseIntParam(ps); err == nil && parsed > 0 {
			pageSize = parsed
			if pageSize > 100 {
				pageSize = 100
			}
		}
	}

	deliveries, total, err := h.service.ListDeliveries(ctx, configID, page, pageSize)
	if err != nil {
		log.Error(ctx, "list deliveries failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list deliveries"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]interface{}{
		"deliveries": deliveries,
		"total":      total,
		"page":       page,
		"page_size":  pageSize,
	}))
}

// GetDelivery gets a single delivery record.
func (h *InboundWebhookHandler) GetDelivery(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	delivery, err := h.service.GetDelivery(ctx, id)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "get delivery failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to get delivery"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, delivery.ToResponse()))
}

// RotateSecret rotates the secret for an inbound webhook config.
func (h *InboundWebhookHandler) RotateSecret(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	config, err := h.service.RotateSecret(ctx, id)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "rotate secret failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to rotate secret"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, config.ToCreateResponse()))
}

// ReplayDelivery replays a failed delivery.
func (h *InboundWebhookHandler) ReplayDelivery(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	id, err := parseUUIDParam(c, "id")
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", err.Error()))
	}

	if err := h.service.ReplayDelivery(ctx, id); err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "replay delivery failed", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to replay delivery"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]string{
		"message": "Delivery queued for replay",
	}))
}
