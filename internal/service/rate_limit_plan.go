package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/example/go-api-base/internal/cache"
	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/repository"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
)

// planNameRegex validates rate limit plan names: lowercase alphanumeric, underscores, hyphens.
var planNameRegex = regexp.MustCompile(`^[a-z0-9_-]+$`)

// RateLimitPlanService handles rate limit plan business logic.
type RateLimitPlanService struct {
	planRepo repository.RateLimitPlanRepository
	orgRepo  repository.OrganizationRepository
	cache    cache.Driver
	auditSvc *AuditService
	config   *config.RateLimitPlanConfig
	eventBus *domain.EventBus
	logger   logger.Logger
}

// NewRateLimitPlanService creates a new RateLimitPlanService instance.
func NewRateLimitPlanService(
	planRepo repository.RateLimitPlanRepository,
	orgRepo repository.OrganizationRepository,
	cacheDriver cache.Driver,
	auditSvc *AuditService,
	cfg *config.RateLimitPlanConfig,
	logger logger.Logger,
) *RateLimitPlanService {
	if cfg == nil {
		defaultCfg := config.DefaultRateLimitPlanConfig()
		cfg = &defaultCfg
	}
	return &RateLimitPlanService{
		planRepo: planRepo,
		orgRepo:  orgRepo,
		cache:    cacheDriver,
		auditSvc: auditSvc,
		config:   cfg,
		logger:   logger,
	}
}

// SetEventBus sets the event bus for publishing rate limit plan events.
func (s *RateLimitPlanService) SetEventBus(bus *domain.EventBus) {
	s.eventBus = bus
}

// SubscribeToEventBus subscribes to rate limit plan events on the given EventBus.
func (s *RateLimitPlanService) SubscribeToEventBus(bus *domain.EventBus) {
	s.SetEventBus(bus)
	// Currently no inbound events to subscribe to for rate limit plan service.
	// This is a hook for future event-driven plan assignment changes.
}

// Create creates a new rate limit plan.
func (s *RateLimitPlanService) Create(
	ctx context.Context,
	name string,
	requestsPerWindow int,
	windowSeconds int,
	isUnlimited bool,
) (*domain.RateLimitPlan, error) {
	// Validate name
	if !planNameRegex.MatchString(name) || len(name) < 1 || len(name) > 100 {
		return nil, apperrors.NewAppError("VALIDATION_ERROR",
			"plan name must be 1-100 characters, lowercase alphanumeric, underscores, or hyphens", 422)
	}

	// Validate limits for non-unlimited plans
	if !isUnlimited {
		if requestsPerWindow < 1 {
			return nil, apperrors.NewAppError("VALIDATION_ERROR",
				"requests_per_window must be at least 1 for non-unlimited plans", 422)
		}
		if windowSeconds < 1 {
			return nil, apperrors.NewAppError("VALIDATION_ERROR",
				"window_seconds must be at least 1 for non-unlimited plans", 422)
		}
	}

	// Check uniqueness
	existing, _ := s.planRepo.FindByName(ctx, name)
	if existing != nil {
		return nil, apperrors.NewAppError("CONFLICT",
			fmt.Sprintf("rate limit plan with name '%s' already exists", name), 409)
	}

	plan := &domain.RateLimitPlan{
		Name:              name,
		RequestsPerWindow: requestsPerWindow,
		WindowSeconds:     windowSeconds,
		IsUnlimited:       isUnlimited,
	}

	if err := s.planRepo.Create(ctx, plan); err != nil {
		s.logger.Error(ctx, "failed to create rate limit plan",
			s.logger.String("name", name),
			logger.Err(err),
		)
		return nil, apperrors.WrapInternal(err)
	}

	s.logger.Info(ctx, "rate limit plan created",
		s.logger.String("plan_id", plan.ID.String()),
		s.logger.String("name", plan.Name),
	)

	// Publish event
	if s.eventBus != nil {
		_ = s.eventBus.Publish(domain.WebhookEvent{
			Type:    domain.EventRateLimitPlanCreated,
			Payload: plan.ToResponse(),
		})
	}

	return plan, nil
}

// GetByID retrieves a rate limit plan by ID with cache backing.
func (s *RateLimitPlanService) GetByID(ctx context.Context, id uuid.UUID) (*domain.RateLimitPlan, error) {
	// Try cache first
	cached, err := s.getCachedPlanConfig(ctx, id)
	if err == nil && cached != nil {
		// Cache hit - reconstruct plan from cached config
		plan, repoErr := s.planRepo.FindByID(ctx, id)
		if repoErr != nil {
			return nil, repoErr
		}
		return plan, nil
	}

	// Cache miss - fetch from DB
	plan, err := s.planRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return plan, nil
}

// GetByName retrieves a rate limit plan by name.
func (s *RateLimitPlanService) GetByName(ctx context.Context, name string) (*domain.RateLimitPlan, error) {
	plan, err := s.planRepo.FindByName(ctx, name)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

// GetPlanByOrgID retrieves the rate limit plan for an organization.
// If no org context, returns the default plan.
func (s *RateLimitPlanService) GetPlanByOrgID(ctx context.Context, orgID uuid.UUID) (*domain.RateLimitPlan, error) {
	if orgID == uuid.Nil {
		// No org context - return default plan
		defaultID, err := uuid.Parse(s.config.DefaultPlanID)
		if err != nil {
			return nil, apperrors.WrapInternal(err)
		}
		return s.GetByID(ctx, defaultID)
	}

	// Check cache for org→plan mapping
	if s.cache != nil {
		cacheKey := fmt.Sprintf("ratelimit:orgplan:%s", orgID.String())
		val, err := s.cache.Get(ctx, cacheKey)
		if err == nil && val != nil {
			var planIDStr string
			if jsonErr := json.Unmarshal(val, &planIDStr); jsonErr == nil {
				planID, parseErr := uuid.Parse(planIDStr)
				if parseErr == nil {
					plan, planErr := s.GetByID(ctx, planID)
					if planErr == nil {
						return plan, nil
					}
				}
			}
		}
		// Fail-open: if cache error, proceed to DB
	}

	// Look up org's plan from DB
	org, err := s.orgRepo.FindByID(ctx, orgID)
	if err != nil {
		// Org not found - fall back to default
		defaultID, parseErr := uuid.Parse(s.config.DefaultPlanID)
		if parseErr != nil {
			return nil, apperrors.WrapInternal(parseErr)
		}
		return s.GetByID(ctx, defaultID)
	}

	// Cache the org→plan mapping
	if s.cache != nil {
		cacheKey := fmt.Sprintf("ratelimit:orgplan:%s", orgID.String())
		planIDBytes, _ := json.Marshal(org.RateLimitPlanID.String())
		_ = s.cache.Set(ctx, cacheKey, planIDBytes, s.config.CacheTTL)
	}

	return s.GetByID(ctx, org.RateLimitPlanID)
}

// GetUsageByOrgID retrieves rate limit usage for an organization.
func (s *RateLimitPlanService) GetUsageByOrgID(ctx context.Context, orgID uuid.UUID) (*domain.UsageResponse, error) {
	plan, err := s.GetPlanByOrgID(ctx, orgID)
	if err != nil {
		return nil, err
	}

	planResp := plan.ToResponse()

	// Unlimited plans
	if plan.IsUnlimited {
		return &domain.UsageResponse{
			Plan:      planResp,
			Limit:     "unlimited",
			Remaining: "unlimited",
		}, nil
	}

	// Counter-based rate limiting
	key := fmt.Sprintf("ratelimit:plan:%s", orgID.String())
	var count int64 = 0

	if s.cache != nil {
		incrResult, incrErr := s.cache.IncrBy(ctx, key, 1, plan.WindowSeconds)
		if incrErr != nil {
			// Fail-open on cache errors
			s.logger.Warn(ctx, "rate limit cache increment failed, allowing request",
				logger.Err(incrErr),
				s.logger.String("org_id", orgID.String()),
			)
			return &domain.UsageResponse{
				Plan:      planResp,
				Limit:     plan.RequestsPerWindow,
				Remaining: plan.RequestsPerWindow,
			}, nil
		}
		count = incrResult
	}

	remaining := plan.RequestsPerWindow - int(count)
	if remaining < 0 {
		remaining = 0
	}

	return &domain.UsageResponse{
		Plan:      planResp,
		Limit:     plan.RequestsPerWindow,
		Remaining: remaining,
	}, nil
}

// List retrieves rate limit plans with pagination.
func (s *RateLimitPlanService) List(ctx context.Context, page, pageSize int) ([]*domain.RateLimitPlan, int64, error) {
	if page <= 0 {
		page = s.config.DefaultPageSize
	}
	if pageSize <= 0 {
		pageSize = s.config.DefaultPageSize
	}
	if pageSize > s.config.MaxPageSize {
		pageSize = s.config.MaxPageSize
	}

	offset := (page - 1) * pageSize
	plans, total, err := s.planRepo.List(ctx, pageSize, offset)
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err)
	}

	return plans, total, nil
}

// Update updates a rate limit plan with partial updates.
func (s *RateLimitPlanService) Update(
	ctx context.Context,
	id uuid.UUID,
	req *domain.UpdateRateLimitPlanRequest,
) (*domain.RateLimitPlan, error) {
	plan, err := s.planRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Apply IsUnlimited first, since it affects validation of numeric fields
	if req.IsUnlimited != nil {
		plan.IsUnlimited = *req.IsUnlimited
		if plan.IsUnlimited {
			plan.RequestsPerWindow = 0
			plan.WindowSeconds = 0
		}
	}

	// Apply partial updates
	if req.Name != nil {
		name := *req.Name
		if !planNameRegex.MatchString(name) || len(name) < 1 || len(name) > 100 {
			return nil, apperrors.NewAppError("VALIDATION_ERROR",
				"plan name must be 1-100 characters, lowercase alphanumeric, underscores, or hyphens", 422)
		}
		// Check uniqueness if name changed
		if name != plan.Name {
			existing, _ := s.planRepo.FindByName(ctx, name)
			if existing != nil {
				return nil, apperrors.NewAppError("CONFLICT",
					fmt.Sprintf("rate limit plan with name '%s' already exists", name), 409)
			}
		}
		plan.Name = name
	}

	if req.RequestsPerWindow != nil {
		if !plan.IsUnlimited && *req.RequestsPerWindow < 1 {
			return nil, apperrors.NewAppError("VALIDATION_ERROR",
				"requests_per_window must be at least 1 for non-unlimited plans", 422)
		}
		plan.RequestsPerWindow = *req.RequestsPerWindow
	}

	if req.WindowSeconds != nil {
		if !plan.IsUnlimited && *req.WindowSeconds < 1 {
			return nil, apperrors.NewAppError("VALIDATION_ERROR",
				"window_seconds must be at least 1 for non-unlimited plans", 422)
		}
		plan.WindowSeconds = *req.WindowSeconds
	}

	// Switching from unlimited to limited: validate limits are set
	if req.IsUnlimited != nil && !*req.IsUnlimited {
		if plan.RequestsPerWindow < 1 {
			return nil, apperrors.NewAppError("VALIDATION_ERROR",
				"requests_per_window must be at least 1 when switching from unlimited to limited", 422)
		}
		if plan.WindowSeconds < 1 {
			return nil, apperrors.NewAppError("VALIDATION_ERROR",
				"window_seconds must be at least 1 when switching from unlimited to limited", 422)
		}
	}

	// After all updates, validate consistency: non-unlimited plans must have positive limits
	if !plan.IsUnlimited && (plan.RequestsPerWindow < 1 || plan.WindowSeconds < 1) {
		return nil, apperrors.NewAppError("VALIDATION_ERROR",
			"non-unlimited plans must have requests_per_window >= 1 and window_seconds >= 1", 422)
	}

	if err := s.planRepo.Update(ctx, plan); err != nil {
		s.logger.Error(ctx, "failed to update rate limit plan",
			s.logger.String("plan_id", id.String()),
			logger.Err(err),
		)
		return nil, apperrors.WrapInternal(err)
	}

	// Invalidate plan config cache
	s.invalidatePlanCache(ctx, id)

	s.logger.Info(ctx, "rate limit plan updated",
		s.logger.String("plan_id", plan.ID.String()),
		s.logger.String("name", plan.Name),
	)

	// Publish event
	if s.eventBus != nil {
		_ = s.eventBus.Publish(domain.WebhookEvent{
			Type:    domain.EventRateLimitPlanUpdated,
			Payload: plan.ToResponse(),
		})
	}

	return plan, nil
}

// SoftDelete soft-deletes a rate limit plan. System-protected plans cannot be deleted.
func (s *RateLimitPlanService) SoftDelete(ctx context.Context, id uuid.UUID) error {
	plan, err := s.planRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if plan.IsSystemProtected() {
		return apperrors.NewAppError("FORBIDDEN",
			"cannot delete system-protected rate limit plan", 403)
	}

	if err := s.planRepo.SoftDelete(ctx, id); err != nil {
		s.logger.Error(ctx, "failed to soft delete rate limit plan",
			s.logger.String("plan_id", id.String()),
			logger.Err(err),
		)
		return err
	}

	// Invalidate caches
	s.invalidatePlanCache(ctx, id)

	s.logger.Info(ctx, "rate limit plan soft deleted",
		s.logger.String("plan_id", id.String()),
	)

	// Publish event
	if s.eventBus != nil {
		_ = s.eventBus.Publish(domain.WebhookEvent{
			Type:    domain.EventRateLimitPlanDeleted,
			Payload: map[string]string{"id": id.String()},
		})
	}

	return nil
}

// getCachedPlanConfig retrieves a rate limit plan config from cache.
func (s *RateLimitPlanService) getCachedPlanConfig(ctx context.Context, planID uuid.UUID) (*domain.RateLimitPlanCachedConfig, error) {
	if s.cache == nil {
		return nil, apperrors.ErrNotFound
	}

	cacheKey := fmt.Sprintf("ratelimit:plan_config:%s", planID.String())
	val, err := s.cache.Get(ctx, cacheKey)
	if err != nil || val == nil {
		return nil, apperrors.ErrNotFound
	}

	var cached domain.RateLimitPlanCachedConfig
	if jsonErr := json.Unmarshal(val, &cached); jsonErr != nil {
		return nil, apperrors.ErrNotFound
	}

	return &cached, nil
}

// cachePlanConfig caches a rate limit plan config.
func (s *RateLimitPlanService) cachePlanConfig(ctx context.Context, plan *domain.RateLimitPlan) {
	if s.cache == nil {
		return
	}

	cacheKey := fmt.Sprintf("ratelimit:plan_config:%s", plan.ID.String())
	cached := plan.ToCachedConfig()
	data, err := json.Marshal(cached)
	if err != nil {
		s.logger.Error(ctx, "failed to marshal plan config for caching",
			s.logger.String("plan_id", plan.ID.String()),
			logger.Err(err),
		)
		return
	}
	_ = s.cache.Set(ctx, cacheKey, data, s.config.CacheTTL)
}

// invalidatePlanCache removes a plan config from cache.
func (s *RateLimitPlanService) invalidatePlanCache(ctx context.Context, planID uuid.UUID) {
	if s.cache == nil {
		return
	}
	cacheKey := fmt.Sprintf("ratelimit:plan_config:%s", planID.String())
	_ = s.cache.Delete(ctx, cacheKey)
}

// invalidateOrgPlanCache removes an org→plan mapping from cache.
func (s *RateLimitPlanService) invalidateOrgPlanCache(ctx context.Context, orgID uuid.UUID) {
	if s.cache == nil {
		return
	}
	cacheKey := fmt.Sprintf("ratelimit:orgplan:%s", orgID.String())
	_ = s.cache.Delete(ctx, cacheKey)
}
