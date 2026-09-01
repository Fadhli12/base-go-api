package handler

import (
	"encoding/json"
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

// RateLimitPlanHandler handles rate limit plan management HTTP endpoints.
type RateLimitPlanHandler struct {
	planService  *service.RateLimitPlanService
	auditService *service.AuditService
	enforcer     *permission.Enforcer
}

// NewRateLimitPlanHandler creates a new RateLimitPlanHandler instance.
func NewRateLimitPlanHandler(
	planService *service.RateLimitPlanService,
	auditService *service.AuditService,
	enforcer *permission.Enforcer,
) *RateLimitPlanHandler {
	return &RateLimitPlanHandler{
		planService:  planService,
		auditService: auditService,
		enforcer:     enforcer,
	}
}

// Create handles creating a new rate limit plan.
//
//	@Summary		Create a rate limit plan
//	@Description	Create a new rate limit plan with the given configuration
//	@Tags			rate-limit-plans
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body	request.CreateRateLimitPlanRequest	true	"Rate limit plan details"
//	@Success		201	{object}	response.Envelope{data=domain.RateLimitPlanResponse}
//	@Failure		400	{object}	response.Envelope	"Invalid request"
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		403	{object}	response.Envelope	"Access denied"
//	@Failure		409	{object}	response.Envelope	"Plan name already exists"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/rate-limit-plans [post]
func (h *RateLimitPlanHandler) Create(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Warn(ctx, "create rate limit plan failed - not authenticated")
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	orgID, hasOrgID := middleware.GetOrganizationID(c)
	orgDomain := resolveOrgDomain(hasOrgID, orgID)

	allowed, err := h.enforcer.Enforce(userID.String(), orgDomain, "rate_limit_plan", "manage")
	if err != nil || !allowed {
		log.Warn(ctx, "create rate limit plan failed - permission denied",
			log.String("user_id", userID.String()),
			log.String("org_domain", orgDomain),
		)
		return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "Insufficient permissions"))
	}

	var req request.CreateRateLimitPlanRequest
	if err := c.Bind(&req); err != nil {
		log.Error(ctx, "failed to bind request", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid request body"))
	}

	if err := req.Validate(); err != nil {
		log.Warn(ctx, "validation failed", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	// Reject inconsistent request: is_unlimited=true with non-zero limits
	if req.IsUnlimited && (req.RequestsPerWindow > 0 || req.WindowSeconds > 0) {
		log.Warn(ctx, "inconsistent request: is_unlimited with non-zero limits",
			log.Int("requests_per_window", req.RequestsPerWindow),
			log.Int("window_seconds", req.WindowSeconds),
		)
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "VALIDATION_ERROR", "Cannot specify requests_per_window or window_seconds when is_unlimited is true"))
	}

	// If unlimited, zero out the limits
	requestsPerWindow := req.RequestsPerWindow
	windowSeconds := req.WindowSeconds
	if req.IsUnlimited {
		requestsPerWindow = 0
		windowSeconds = 0
	}

	log.Info(ctx, "creating rate limit plan",
		log.String("name", req.Name),
		log.String("user_id", userID.String()),
	)

	plan, err := h.planService.Create(ctx, req.Name, requestsPerWindow, windowSeconds, req.IsUnlimited)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "rate limit plan creation failed",
				log.String("name", req.Name),
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "rate limit plan creation failed",
			log.String("name", req.Name),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to create rate limit plan"))
	}

	// Audit log (Create: Before state is nil since resource didn't exist)
	if h.auditService != nil {
		planResp := plan.ToResponse()
		afterJSON, _ := json.Marshal(planResp)
		_ = h.auditService.LogAction(ctx, userID, domain.AuditActionCreate, "rate_limit_plan", plan.ID.String(), nil, afterJSON, c.RealIP(), c.Request().UserAgent())
	}

	log.Info(ctx, "rate limit plan created successfully",
		log.String("plan_id", plan.ID.String()),
		log.String("name", plan.Name),
	)

	return c.JSON(http.StatusCreated, response.SuccessWithContext(c, plan.ToResponse()))
}

// List retrieves rate limit plans with pagination.
//
//	@Summary		List rate limit plans
//	@Description	Retrieve all rate limit plans with pagination
//	@Tags			rate-limit-plans
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page		query	int	false	"Page number"	default(1)
//	@Param			page_size	query	int	false	"Page size"		default(20)
//	@Success		200	{object}	response.Envelope{data=domain.RateLimitPlanListResponse}
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		403	{object}	response.Envelope	"Access denied"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/rate-limit-plans [get]
func (h *RateLimitPlanHandler) List(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Warn(ctx, "list rate limit plans failed - not authenticated")
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	orgID, hasOrgID := middleware.GetOrganizationID(c)
	orgDomain := resolveOrgDomain(hasOrgID, orgID)

	allowed, err := h.enforcer.Enforce(userID.String(), orgDomain, "rate_limit_plan", "view")
	if err != nil || !allowed {
		log.Warn(ctx, "list rate limit plans failed - permission denied",
			log.String("user_id", userID.String()),
			log.String("org_domain", orgDomain),
		)
		return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "Insufficient permissions"))
	}

	var query request.ListRateLimitPlansQuery
	if err := c.Bind(&query); err != nil {
		log.Warn(ctx, "failed to bind query params", logger.Err(err))
		// Use defaults
		query.Page = 1
		query.PageSize = 20
	}

	if err := query.Validate(); err != nil {
		log.Warn(ctx, "query validation failed", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Invalid query parameters", err.Error()))
	}

	log.Info(ctx, "listing rate limit plans",
		log.String("user_id", userID.String()),
		log.Int("page", query.Page),
		log.Int("page_size", query.PageSize),
	)

	plans, total, err := h.planService.List(ctx, query.Page, query.PageSize)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "failed to list rate limit plans",
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "failed to list rate limit plans", logger.Err(err))
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to list rate limit plans"))
	}

	planResponses := make([]domain.RateLimitPlanResponse, len(plans))
	for i, p := range plans {
		planResponses[i] = p.ToResponse()
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, domain.RateLimitPlanListResponse{
		Plans:    planResponses,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}))
}

// GetByID retrieves a rate limit plan by ID.
//
//	@Summary		Get a rate limit plan
//	@Description	Retrieve a specific rate limit plan by its ID
//	@Tags			rate-limit-plans
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Rate limit plan ID"
//	@Success		200	{object}	response.Envelope{data=domain.RateLimitPlanResponse}
//	@Failure		400	{object}	response.Envelope	"Invalid plan ID"
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		403	{object}	response.Envelope	"Access denied"
//	@Failure		404	{object}	response.Envelope	"Plan not found"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/rate-limit-plans/{id} [get]
func (h *RateLimitPlanHandler) GetByID(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		log.Warn(ctx, "invalid rate limit plan ID", log.String("id", idStr))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid rate limit plan ID"))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Warn(ctx, "get rate limit plan failed - not authenticated")
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	orgID, hasOrgID := middleware.GetOrganizationID(c)
	orgDomain := resolveOrgDomain(hasOrgID, orgID)

	allowed, err := h.enforcer.Enforce(userID.String(), orgDomain, "rate_limit_plan", "view")
	if err != nil || !allowed {
		log.Warn(ctx, "get rate limit plan failed - permission denied",
			log.String("plan_id", id.String()),
			log.String("user_id", userID.String()),
		)
		return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "Insufficient permissions"))
	}

	log.Info(ctx, "fetching rate limit plan",
		log.String("plan_id", id.String()),
		log.String("user_id", userID.String()),
	)

	plan, err := h.planService.GetByID(ctx, id)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "failed to retrieve rate limit plan",
				log.String("plan_id", id.String()),
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "failed to retrieve rate limit plan",
			log.String("plan_id", id.String()),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve rate limit plan"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, plan.ToResponse()))
}

// Update handles updating a rate limit plan.
//
//	@Summary		Update a rate limit plan
//	@Description	Update a rate limit plan's configuration
//	@Tags			rate-limit-plans
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path	string								true	"Rate limit plan ID"
//	@Param			request	body	request.UpdateRateLimitPlanRequest	true	"Rate limit plan update details"
//	@Success		200	{object}	response.Envelope{data=domain.RateLimitPlanResponse}
//	@Failure		400	{object}	response.Envelope	"Invalid request"
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		403	{object}	response.Envelope	"Access denied"
//	@Failure		404	{object}	response.Envelope	"Plan not found"
//	@Failure		409	{object}	response.Envelope	"Plan name already exists"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/rate-limit-plans/{id} [put]
func (h *RateLimitPlanHandler) Update(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		log.Warn(ctx, "invalid rate limit plan ID", log.String("id", idStr))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid rate limit plan ID"))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Warn(ctx, "update rate limit plan failed - not authenticated")
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	orgID, hasOrgID := middleware.GetOrganizationID(c)
	orgDomain := resolveOrgDomain(hasOrgID, orgID)

	allowed, err := h.enforcer.Enforce(userID.String(), orgDomain, "rate_limit_plan", "manage")
	if err != nil || !allowed {
		log.Warn(ctx, "update rate limit plan failed - permission denied",
			log.String("plan_id", id.String()),
			log.String("user_id", userID.String()),
		)
		return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "Insufficient permissions"))
	}

	var req request.UpdateRateLimitPlanRequest
	if err := c.Bind(&req); err != nil {
		log.Error(ctx, "failed to bind request", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid request body"))
	}

	if err := req.Validate(); err != nil {
		log.Warn(ctx, "validation failed", logger.Err(err))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContextAndDetails(c, "VALIDATION_ERROR", "Validation failed", err.Error()))
	}

	log.Info(ctx, "updating rate limit plan",
		log.String("plan_id", id.String()),
		log.String("user_id", userID.String()),
	)

	// Get before state for audit
	beforePlan, err := h.planService.GetByID(ctx, id)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "failed to retrieve rate limit plan for update",
				log.String("plan_id", id.String()),
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "failed to retrieve rate limit plan for update",
			log.String("plan_id", id.String()),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve rate limit plan"))
	}
	beforeJSON, _ := json.Marshal(beforePlan.ToResponse())

	// Convert request DTO to domain DTO
	domainReq := &domain.UpdateRateLimitPlanRequest{
		Name:              req.Name,
		RequestsPerWindow: req.RequestsPerWindow,
		WindowSeconds:     req.WindowSeconds,
		IsUnlimited:       req.IsUnlimited,
	}

	// If setting IsUnlimited=true, zero out the limits in the request
	if req.IsUnlimited != nil && *req.IsUnlimited {
		zero := 0
		domainReq.RequestsPerWindow = &zero
		domainReq.WindowSeconds = &zero
	}

	plan, err := h.planService.Update(ctx, id, domainReq)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "rate limit plan update failed",
				log.String("plan_id", id.String()),
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "rate limit plan update failed",
			log.String("plan_id", id.String()),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to update rate limit plan"))
	}

	// Audit log
	if h.auditService != nil {
		afterJSON, _ := json.Marshal(plan.ToResponse())
		_ = h.auditService.LogAction(ctx, userID, domain.AuditActionUpdate, "rate_limit_plan", plan.ID.String(), beforeJSON, afterJSON, c.RealIP(), c.Request().UserAgent())
	}

	log.Info(ctx, "rate limit plan updated successfully",
		log.String("plan_id", plan.ID.String()),
		log.String("name", plan.Name),
	)

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, plan.ToResponse()))
}

// SoftDelete handles soft-deleting a rate limit plan.
//
//	@Summary		Delete a rate limit plan
//	@Description	Soft delete a rate limit plan (system-protected plans cannot be deleted)
//	@Tags			rate-limit-plans
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Rate limit plan ID"
//	@Success		200	{object}	response.Envelope
//	@Failure		400	{object}	response.Envelope	"Invalid plan ID"
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		403	{object}	response.Envelope	"Access denied or system-protected plan"
//	@Failure		404	{object}	response.Envelope	"Plan not found"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/rate-limit-plans/{id} [delete]
func (h *RateLimitPlanHandler) SoftDelete(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		log.Warn(ctx, "invalid rate limit plan ID", log.String("id", idStr))
		return c.JSON(http.StatusBadRequest, response.ErrorWithContext(c, "BAD_REQUEST", "Invalid rate limit plan ID"))
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		log.Warn(ctx, "delete rate limit plan failed - not authenticated")
		return c.JSON(http.StatusUnauthorized, response.ErrorWithContext(c, "UNAUTHORIZED", "User not authenticated"))
	}

	orgID, hasOrgID := middleware.GetOrganizationID(c)
	orgDomain := resolveOrgDomain(hasOrgID, orgID)

	allowed, err := h.enforcer.Enforce(userID.String(), orgDomain, "rate_limit_plan", "manage")
	if err != nil || !allowed {
		log.Warn(ctx, "delete rate limit plan failed - permission denied",
			log.String("plan_id", id.String()),
			log.String("user_id", userID.String()),
		)
		return c.JSON(http.StatusForbidden, response.ErrorWithContext(c, "FORBIDDEN", "Insufficient permissions"))
	}

	log.Info(ctx, "deleting rate limit plan",
		log.String("plan_id", id.String()),
		log.String("user_id", userID.String()),
	)

	// Get before state for audit
	beforePlan, err := h.planService.GetByID(ctx, id)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "failed to retrieve rate limit plan for deletion",
				log.String("plan_id", id.String()),
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "failed to retrieve rate limit plan for deletion",
			log.String("plan_id", id.String()),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to retrieve rate limit plan"))
	}
	beforeJSON, _ := json.Marshal(beforePlan.ToResponse())

	if err := h.planService.SoftDelete(ctx, id); err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "rate limit plan deletion failed",
				log.String("plan_id", id.String()),
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "rate limit plan deletion failed",
			log.String("plan_id", id.String()),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to delete rate limit plan"))
	}

	// Audit log
	if h.auditService != nil {
		_ = h.auditService.LogAction(ctx, userID, domain.AuditActionDelete, "rate_limit_plan", id.String(), beforeJSON, nil, c.RealIP(), c.Request().UserAgent())
	}

	log.Info(ctx, "rate limit plan deleted successfully",
		log.String("plan_id", id.String()),
	)

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, map[string]string{"status": "deleted"}))
}

// Usage retrieves the current rate limit usage for the authenticated user's organization.
// This endpoint is authenticated-only and does not require special permissions.
//
//	@Summary		Get rate limit usage
//	@Description	Retrieve the current rate limit usage and remaining quota for the user's organization
//	@Tags			rate-limit
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.Envelope{data=domain.UsageResponse}
//	@Failure		401	{object}	response.Envelope	"Unauthorized"
//	@Failure		500	{object}	response.Envelope	"Internal server error"
//	@Router			/api/v1/rate-limit/usage [get]
func (h *RateLimitPlanHandler) Usage(c echo.Context) error {
	log := middleware.GetLogger(c)
	ctx := c.Request().Context()

	orgID, hasOrgID := middleware.GetOrganizationID(c)

	// If no org context, use uuid.Nil which will resolve to the default plan
	var resolvedOrgID uuid.UUID
	if hasOrgID && orgID != uuid.Nil {
		resolvedOrgID = orgID
	}
	// If no org ID, resolvedOrgID stays as uuid.Nil (zero value)

	log.Info(ctx, "fetching rate limit usage",
		log.String("org_id", resolvedOrgID.String()),
	)

	usage, err := h.planService.GetUsageByOrgID(ctx, resolvedOrgID)
	if err != nil {
		if appErr := apperrors.GetAppError(err); appErr != nil {
			log.Error(ctx, "failed to get rate limit usage",
				log.String("org_id", resolvedOrgID.String()),
				log.String("error_code", appErr.Code),
				logger.Err(err),
			)
			return c.JSON(appErr.HTTPStatus, response.ErrorWithContext(c, appErr.Code, appErr.Message))
		}
		log.Error(ctx, "failed to get rate limit usage",
			log.String("org_id", resolvedOrgID.String()),
			logger.Err(err),
		)
		return c.JSON(http.StatusInternalServerError, response.ErrorWithContext(c, "INTERNAL_ERROR", "Failed to get rate limit usage"))
	}

	return c.JSON(http.StatusOK, response.SuccessWithContext(c, usage))
}

// RegisterRoutes registers all rate limit plan routes on the given Echo group.
func (h *RateLimitPlanHandler) RegisterRoutes(api *echo.Group, jwtSecret string) {
	plans := api.Group("/rate-limit-plans")

	// All plan routes require JWT authentication
	plans.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))

	// Extract organization context
	plans.Use(middleware.ExtractOrganizationID())

	// View operations require rate_limit_plan:view permission
	plans.Use(middleware.RequirePermission(h.enforcer, "rate_limit_plan", "view"))

	// Read operations
	plans.GET("", h.List)
	plans.GET("/:id", h.GetByID)

	// Write operations require rate_limit_plan:manage permission (separate group)
	plansManage := api.Group("/rate-limit-plans")
	plansManage.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))
	plansManage.Use(middleware.ExtractOrganizationID())
	plansManage.Use(middleware.RequirePermission(h.enforcer, "rate_limit_plan", "manage"))
	plansManage.POST("", h.Create)
	plansManage.PUT("/:id", h.Update)
	plansManage.DELETE("/:id", h.SoftDelete)

	// Usage endpoint (authenticated-only, no special permission)
	usage := api.Group("/rate-limit")
	usage.Use(middleware.JWT(middleware.JWTConfig{Secret: jwtSecret, ContextKey: "user"}))
	usage.Use(middleware.ExtractOrganizationID())
	usage.GET("/usage", h.Usage)
}
