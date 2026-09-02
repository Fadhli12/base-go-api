// Package http provides HTTP server configuration and middleware.
package http

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/example/go-api-base/internal/cache"
	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/http/handler"
	"github.com/example/go-api-base/internal/http/middleware"
	"github.com/example/go-api-base/internal/http/response"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/module/invoice"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/service"
	"github.com/example/go-api-base/internal/storage"
	"github.com/example/go-api-base/internal/telemetry"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
	echoSwagger "github.com/swaggo/echo-swagger"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"gorm.io/gorm"
)

// Server wraps Echo server with dependencies
type Server struct {
	echo                  *echo.Echo
	config                *config.Config
	db                    *gorm.DB
	redis                 *redis.Client
	cache                 cache.Driver
	logger                logger.Logger
	enforcer              *permission.Enforcer
	permCache             *permission.Cache
	invalidator           *permission.Invalidator
	auditSvc              *service.AuditService
	emailWorker           *service.EmailWorker
	webhookWorker         *service.WebhookWorker
	webhookService        *service.WebhookService
	activityService       *service.ActivityService
	activityReaper        *service.ActivityReaper
	wsHub                 *service.Hub
	wsHandler             *handler.WebSocketHandler
	analyticsService      *service.AnalyticsService
	analyticsReaper       *service.AnalyticsReaper
	aggregationWorker     *service.AggregationWorker
	idempotencyService    *service.IdempotencyService
	oauthProviderService  *service.OAuthProviderService
	oauthLoginService     *service.OAuthLoginService
	sessionService        *service.SessionService
	sessionReaper         *service.SessionReaper
	rateLimitPlanService  *service.RateLimitPlanService
	planAwareRateLimiter  *middleware.PlanAwareRateLimiter
	gdprDataExportService *service.GDPRDataExportService
	circuitBreakerService *service.CircuitBreakerService
	detailedHealthService *service.DetailedHealthService
	emailProvider         service.EmailProvider
	tracerProvider        *sdktrace.TracerProvider
	meterProvider         *sdkmetric.MeterProvider
	httpMetricsRecorder   *telemetry.HTTPMetricsRecorder
	userService           *service.UserService
	invoiceService        *invoice.Service
	newsService           *service.NewsService
	jobService            *service.JobService
	twoFactorSvc          *service.TwoFactorService
	exportService         service.ExportService
	importService         service.ImportService
	exportWorker          *service.ExportWorker
	importWorker          *service.ImportWorker
	storageDriver         storage.Driver
	eventBus              *domain.EventBus
	inboundWebhookService *service.InboundWebhookService
	inboundWebhookWorker  *service.InboundWebhookWorker
	recoveryService       *service.RecoveryService
	bulkOperationHandler  *handler.BulkOperationHandler
	scheduledTaskHandler  *handler.ScheduledTaskHandler
}

// ServerConfig holds Echo server configuration.
type ServerConfig struct {
	// Debug enables debug mode (prints more verbose logs, disables some optimizations)
	Debug bool
	// HideBanner hides the Echo startup banner
	HideBanner bool
	// HidePort hides the port in the startup message
	HidePort bool
}

// NewServer creates a new HTTP server with middleware chain
// tp and mp are optional OpenTelemetry providers (nil = tracing/metrics disabled).
func NewServer(cfg *config.Config, db *gorm.DB, redisClient *redis.Client, cacheDriver cache.Driver, log logger.Logger, tp *sdktrace.TracerProvider, mp *sdkmetric.MeterProvider) *Server {
	e := echo.New()

	// Configure Echo settings
	e.Debug = isDebugMode()
	e.HideBanner = true
	e.HidePort = true

	s := &Server{
		echo:           e,
		config:         cfg,
		db:             db,
		redis:          redisClient,
		cache:          cacheDriver,
		logger:         log,
		tracerProvider: tp,
		meterProvider:  mp,
	}

	// Set custom error handler
	e.HTTPErrorHandler = s.HTTPErrorHandler

	// Set up middleware chain: recover -> otel -> request_id -> otel_span_enrichment -> structured_logging -> cors -> rate_limit
	// Order matters: recover should be first to catch all panics, otel before request_id to capture full lifecycle
	// Span enrichment runs after handlers to capture user_id/org_id from JWT claims
	e.Use(middleware.Recover())
	e.Use(middleware.OTelTracerMiddleware(s.tracerProvider))
	e.Use(middleware.RequestID())
	e.Use(middleware.OTelSpanEnrichmentMiddleware())

	// Add StructuredLogging middleware if logger is provided
	if log != nil {
		e.Use(middleware.StructuredLogging(middleware.DefaultLoggingMiddlewareConfig(log)))
	}

	e.Use(middleware.CORS(cfg))

	// Apply rate limiting with cache driver.
	// Uses a skipper so that the global rate limiter only applies to
	// public/unauthenticated routes. Authenticated routes are rate-limited
	// by the plan-aware rate limiter (applied per-route-group after JWT).
	if cacheDriver != nil {
		rateLimiter := middleware.NewRateLimiterWithSkipper(
			cacheDriver,
			middleware.DefaultRequestsPerMinute,
			cfg.Cache.RateLimitTTL,
			middleware.AuthenticatedSkipper(),
		)
		e.Use(rateLimiter.Middleware())
	}

	// Register HTTP server metrics (duration, count, response size) and apply
	// the recording middleware. The recorder is nil-safe when metrics are
	// disabled, in which case the middleware becomes a pass-through.
	// Placed AFTER the rate limiter so 429s are not counted as real traffic.
	if mp != nil {
		recorder, err := telemetry.RegisterHTTPMetrics()
		if err != nil {
			slog.Error("failed to register HTTP metrics", "error", err)
			// Non-fatal: middleware will no-op with a nil recorder.
		} else {
			s.httpMetricsRecorder = recorder
		}
	}
	e.Use(middleware.OTelHTTPMetricsMiddleware(s.httpMetricsRecorder))

	return s
}

// NewServerWithConfig creates a new Echo server with custom configuration.
//
// Parameters:
//   - serverConfig: Server configuration options
//
// Returns:
//   - *echo.Echo: Configured Echo instance
func NewServerWithConfig(serverConfig ServerConfig) *echo.Echo {
	e := echo.New()

	e.Debug = serverConfig.Debug
	e.HideBanner = serverConfig.HideBanner
	e.HidePort = serverConfig.HidePort

	return e
}

// HTTPErrorHandler handles all HTTP errors and returns JSON envelope responses
func (s *Server) HTTPErrorHandler(err error, c echo.Context) {
	// Skip if response already written
	if c.Response().Committed {
		return
	}

	// Get request ID from context
	requestID := middleware.GetRequestID(c)

	// Default to internal server error
	statusCode := http.StatusInternalServerError
	errorCode := "INTERNAL_ERROR"
	message := "Internal server error"

	// Check if it's an echo HTTPError
	if echoErr, ok := err.(*echo.HTTPError); ok {
		statusCode = echoErr.Code
		errorCode = "HTTP_ERROR"
		if msg, ok := echoErr.Message.(string); ok {
			message = msg
		}
		if statusCode == http.StatusNotFound {
			errorCode = "NOT_FOUND"
			message = "Resource not found"
		}
	} else if appErr := apperrors.GetAppError(err); appErr != nil {
		// Check if it's an AppError
		statusCode = appErr.HTTPStatus
		errorCode = appErr.Code
		message = appErr.Message
	} else {
		// Log unknown errors
		slog.Error("unhandled error",
			slog.String("error", err.Error()),
			slog.String("request_id", requestID),
		)
	}

	// Log error with appropriate level
	if statusCode >= 500 {
		slog.Error("server error",
			slog.Int("status", statusCode),
			slog.String("code", errorCode),
			slog.String("message", message),
			slog.String("request_id", requestID),
			slog.String("error", err.Error()),
		)
	}

	// Return JSON envelope
	resp := response.Envelope{
		Error: &response.ErrorDetail{
			Code:    errorCode,
			Message: message,
		},
		Meta: &response.Meta{
			RequestID: requestID,
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		},
	}

	if err := c.JSON(statusCode, resp); err != nil {
		slog.Error("failed to write error response", slog.String("error", err.Error()))
	}
}

// Echo returns the underlying Echo instance
func (s *Server) Echo() *echo.Echo {
	return s.echo
}

// DB returns the database connection
func (s *Server) DB() *gorm.DB {
	return s.db
}

// Redis returns the Redis client
func (s *Server) Redis() *redis.Client {
	return s.redis
}

// Config returns the server configuration
func (s *Server) Config() *config.Config {
	return s.config
}

// Logger returns the logger
func (s *Server) Logger() logger.Logger {
	return s.logger
}

// SetLogger sets the logger
func (s *Server) SetLogger(log logger.Logger) {
	s.logger = log
}

// Enforcer returns the permission enforcer
func (s *Server) Enforcer() *permission.Enforcer {
	return s.enforcer
}

// SetEnforcer sets the permission enforcer
func (s *Server) SetEnforcer(enforcer *permission.Enforcer) {
	s.enforcer = enforcer
}

// PermissionCache returns the permission cache
func (s *Server) PermissionCache() *permission.Cache {
	return s.permCache
}

// SetPermissionCache sets the permission cache
func (s *Server) SetPermissionCache(cache *permission.Cache) {
	s.permCache = cache
}

// Invalidator returns the permission invalidator
func (s *Server) Invalidator() *permission.Invalidator {
	return s.invalidator
}

// SetInvalidator sets the permission invalidator
func (s *Server) SetInvalidator(invalidator *permission.Invalidator) {
	s.invalidator = invalidator
}

// AuditService returns the audit service
func (s *Server) AuditService() *service.AuditService {
	return s.auditSvc
}

// SetAuditService sets the audit service
func (s *Server) SetAuditService(auditSvc *service.AuditService) {
	s.auditSvc = auditSvc
}

// SetEmailWorker sets the email worker
func (s *Server) SetEmailWorker(emailWorker *service.EmailWorker) {
	s.emailWorker = emailWorker
}

// EmailWorker returns the email worker
func (s *Server) EmailWorker() *service.EmailWorker {
	return s.emailWorker
}

// SetWebhookWorker sets the webhook worker
func (s *Server) SetWebhookWorker(webhookWorker *service.WebhookWorker) {
	s.webhookWorker = webhookWorker
}

// WebhookWorker returns the webhook worker
func (s *Server) WebhookWorker() *service.WebhookWorker {
	return s.webhookWorker
}

// SetWebhookService sets the webhook service
func (s *Server) SetWebhookService(webhookService *service.WebhookService) {
	s.webhookService = webhookService
}

// SetInboundWebhookService sets the inbound webhook service
func (s *Server) SetInboundWebhookService(svc *service.InboundWebhookService) {
	s.inboundWebhookService = svc
}

// SetInboundWebhookWorker sets the inbound webhook worker
func (s *Server) SetInboundWebhookWorker(worker *service.InboundWebhookWorker) {
	s.inboundWebhookWorker = worker
}

// SetRecoveryService sets the recovery service
func (s *Server) SetRecoveryService(svc *service.RecoveryService) {
	s.recoveryService = svc
}

// SetBulkOperationHandler sets the bulk operation handler
func (s *Server) SetBulkOperationHandler(h *handler.BulkOperationHandler) {
	s.bulkOperationHandler = h
}

// BulkOperationHandler returns the bulk operation handler
func (s *Server) BulkOperationHandler() *handler.BulkOperationHandler {
	return s.bulkOperationHandler
}

// SetScheduledTaskHandler sets the scheduled task handler
func (s *Server) SetScheduledTaskHandler(h *handler.ScheduledTaskHandler) {
	s.scheduledTaskHandler = h
}

// ScheduledTaskHandler returns the scheduled task handler
func (s *Server) ScheduledTaskHandler() *handler.ScheduledTaskHandler {
	return s.scheduledTaskHandler
}

// InboundWebhookWorker returns the inbound webhook worker
func (s *Server) InboundWebhookWorker() *service.InboundWebhookWorker {
	return s.inboundWebhookWorker
}

// InboundWebhookService returns the inbound webhook service
func (s *Server) InboundWebhookService() *service.InboundWebhookService {
	return s.inboundWebhookService
}

// WebhookService returns the webhook service
func (s *Server) WebhookService() *service.WebhookService {
	return s.webhookService
}

// SetActivityService sets the activity service
func (s *Server) SetActivityService(activityService *service.ActivityService) {
	s.activityService = activityService
}

// ActivityService returns the activity service
func (s *Server) ActivityService() *service.ActivityService {
	return s.activityService
}

// SetActivityReaper sets the activity reaper
func (s *Server) SetActivityReaper(reaper *service.ActivityReaper) {
	s.activityReaper = reaper
}

// ActivityReaper returns the activity reaper
func (s *Server) ActivityReaper() *service.ActivityReaper {
	return s.activityReaper
}

// WsHub returns the WebSocket hub.
func (s *Server) WsHub() *service.Hub {
	return s.wsHub
}

// SetWsHub sets the WebSocket hub.
func (s *Server) SetWsHub(hub *service.Hub) {
	s.wsHub = hub
}

// WsHandler returns the WebSocket handler.
func (s *Server) WsHandler() *handler.WebSocketHandler {
	return s.wsHandler
}

// SetWsHandler sets the WebSocket handler.
func (s *Server) SetWsHandler(h *handler.WebSocketHandler) {
	s.wsHandler = h
}

// SetAnalyticsService sets the analytics service
func (s *Server) SetAnalyticsService(analyticsService *service.AnalyticsService) {
	s.analyticsService = analyticsService
}

// AnalyticsService returns the analytics service
func (s *Server) AnalyticsService() *service.AnalyticsService {
	return s.analyticsService
}

// SetAnalyticsReaper sets the analytics reaper
func (s *Server) SetAnalyticsReaper(reaper *service.AnalyticsReaper) {
	s.analyticsReaper = reaper
}

// AnalyticsReaper returns the analytics reaper
func (s *Server) AnalyticsReaper() *service.AnalyticsReaper {
	return s.analyticsReaper
}

// SetAggregationWorker sets the aggregation worker
func (s *Server) SetAggregationWorker(worker *service.AggregationWorker) {
	s.aggregationWorker = worker
}

// SetOAuthProviderService sets the OAuth provider service
func (s *Server) SetOAuthProviderService(oauthProviderService *service.OAuthProviderService) {
	s.oauthProviderService = oauthProviderService
}

// OAuthProviderService returns the OAuth provider service
func (s *Server) OAuthProviderService() *service.OAuthProviderService {
	return s.oauthProviderService
}

// SetOAuthLoginService sets the OAuth login service
func (s *Server) SetOAuthLoginService(loginService *service.OAuthLoginService) {
	s.oauthLoginService = loginService
}

// OAuthLoginService returns the OAuth login service
func (s *Server) OAuthLoginService() *service.OAuthLoginService {
	return s.oauthLoginService
}

// AggregationWorker returns the aggregation worker
func (s *Server) AggregationWorker() *service.AggregationWorker {
	return s.aggregationWorker
}

// SetIdempotencyService sets the idempotency service
func (s *Server) SetIdempotencyService(svc *service.IdempotencyService) {
	s.idempotencyService = svc
}

// IdempotencyService returns the idempotency service
func (s *Server) IdempotencyService() *service.IdempotencyService {
	return s.idempotencyService
}

// SetSessionService sets the session service
func (s *Server) SetSessionService(svc *service.SessionService) {
	s.sessionService = svc
}

// SessionService returns the session service
func (s *Server) SessionService() *service.SessionService {
	return s.sessionService
}

// SetSessionReaper sets the session reaper
func (s *Server) SetSessionReaper(reaper *service.SessionReaper) {
	s.sessionReaper = reaper
}

// SessionReaper returns the session reaper
func (s *Server) SessionReaper() *service.SessionReaper {
	return s.sessionReaper
}

// SetRateLimitPlanService sets the rate limit plan service
func (s *Server) SetRateLimitPlanService(svc *service.RateLimitPlanService) {
	s.rateLimitPlanService = svc
}

// RateLimitPlanService returns the rate limit plan service
func (s *Server) RateLimitPlanService() *service.RateLimitPlanService {
	return s.rateLimitPlanService
}

// SetPlanAwareRateLimiter sets the plan-aware rate limiter
func (s *Server) SetPlanAwareRateLimiter(limiter *middleware.PlanAwareRateLimiter) {
	s.planAwareRateLimiter = limiter
}

// PlanAwareRateLimiter returns the plan-aware rate limiter
func (s *Server) PlanAwareRateLimiter() *middleware.PlanAwareRateLimiter {
	return s.planAwareRateLimiter
}

// SetGDPRDataExportService sets the GDPR data export service
func (s *Server) SetGDPRDataExportService(svc *service.GDPRDataExportService) {
	s.gdprDataExportService = svc
}

// GDPRDataExportService returns the GDPR data export service
func (s *Server) GDPRDataExportService() *service.GDPRDataExportService {
	return s.gdprDataExportService
}

// SetCircuitBreakerService sets the circuit breaker service
func (s *Server) SetCircuitBreakerService(svc *service.CircuitBreakerService) {
	s.circuitBreakerService = svc
}

// CircuitBreakerService returns the circuit breaker service
func (s *Server) CircuitBreakerService() *service.CircuitBreakerService {
	return s.circuitBreakerService
}

// SetDetailedHealthService sets the detailed health service
func (s *Server) SetDetailedHealthService(svc *service.DetailedHealthService) {
	s.detailedHealthService = svc
}

// DetailedHealthService returns the detailed health service
func (s *Server) DetailedHealthService() *service.DetailedHealthService {
	return s.detailedHealthService
}

// EmailProvider returns the email provider set during route registration
func (s *Server) EmailProvider() service.EmailProvider {
	return s.emailProvider
}

// SetTracerProvider sets the OpenTelemetry TracerProvider for the server.
func (s *Server) SetTracerProvider(tp *sdktrace.TracerProvider) {
	s.tracerProvider = tp
}

// TracerProvider returns the OpenTelemetry TracerProvider.
func (s *Server) TracerProvider() *sdktrace.TracerProvider {
	return s.tracerProvider
}

// SetMeterProvider sets the OpenTelemetry MeterProvider for the server.
func (s *Server) SetMeterProvider(mp *sdkmetric.MeterProvider) {
	s.meterProvider = mp
}

// MeterProvider returns the OpenTelemetry MeterProvider.
func (s *Server) MeterProvider() *sdkmetric.MeterProvider {
	return s.meterProvider
}

// EventBus returns the event bus
func (s *Server) EventBus() *domain.EventBus {
	return s.eventBus
}

// SetEventBus sets the event bus
func (s *Server) SetEventBus(eventBus *domain.EventBus) {
	s.eventBus = eventBus
}

// UserService returns the user service
func (s *Server) UserService() *service.UserService {
	return s.userService
}

// SetUserService sets the user service
func (s *Server) SetUserService(userService *service.UserService) {
	s.userService = userService
}

// InvoiceService returns the invoice service
func (s *Server) InvoiceService() *invoice.Service {
	return s.invoiceService
}

// SetInvoiceService sets the invoice service
func (s *Server) SetInvoiceService(invoiceService *invoice.Service) {
	s.invoiceService = invoiceService
}

// NewsService returns the news service
func (s *Server) NewsService() *service.NewsService {
	return s.newsService
}

// SetNewsService sets the news service
func (s *Server) SetNewsService(newsService *service.NewsService) {
	s.newsService = newsService
}

func (s *Server) JobService() *service.JobService {
	return s.jobService
}

func (s *Server) SetJobService(jobService *service.JobService) {
	s.jobService = jobService
}

func (s *Server) SetTwoFactorService(twoFactorSvc *service.TwoFactorService) {
	s.twoFactorSvc = twoFactorSvc
}

func (s *Server) SetExportWorker(exportWorker *service.ExportWorker) {
	s.exportWorker = exportWorker
}

func (s *Server) ExportWorker() *service.ExportWorker {
	return s.exportWorker
}

func (s *Server) SetImportWorker(importWorker *service.ImportWorker) {
	s.importWorker = importWorker
}

func (s *Server) ImportWorker() *service.ImportWorker {
	return s.importWorker
}

func (s *Server) ExportService() service.ExportService {
	return s.exportService
}

func (s *Server) ImportService() service.ImportService {
	return s.importService
}

func (s *Server) SetStorageDriver(driver storage.Driver) {
	s.storageDriver = driver
}

func (s *Server) StorageDriver() storage.Driver {
	return s.storageDriver
}

// Start starts the HTTP server
func (s *Server) Start() error {
	address := fmt.Sprintf(":%d", s.config.Server.Port)
	slog.Info("Starting HTTP server", slog.String("address", address))
	return s.echo.Start(address)
}

// Stop gracefully shuts down the server
func (s *Server) Stop(ctx context.Context) error {
	slog.Info("Shutting down HTTP server")
	return s.echo.Shutdown(ctx)
}

// RegisterRoutes registers all application routes
func (s *Server) RegisterRoutes() {
	// Initialize repositories
	userRepo := repository.NewUserRepository(s.db)
	refreshTokenRepo := repository.NewRefreshTokenRepository(s.db)
	passwordResetTokenRepo := repository.NewPasswordResetTokenRepository(s.db)
	permissionRepo := repository.NewPermissionRepository(s.db)
	roleRepo := repository.NewRoleRepository(s.db)
	rolePermissionRepo := repository.NewRolePermissionRepository(s.db)
	userRoleRepo := repository.NewUserRoleRepository(s.db)
	userPermissionRepo := repository.NewUserPermissionRepository(s.db)
	auditLogRepo := repository.NewAuditLogRepository(s.db)
	mediaRepo := repository.NewMediaRepository(s.db)
	apiKeyRepo := repository.NewAPIKeyRepository(s.db)
	organizationRepo := repository.NewOrganizationRepository(s.db)
	webhookRepo := repository.NewWebhookRepository(s.db)
	webhookDeliveryRepo := repository.NewWebhookDeliveryRepository(s.db)
	emailTemplateRepo := repository.NewEmailTemplateRepository(s.db)
	emailQueueRepo := repository.NewEmailQueueRepository(s.db)
	emailBounceRepo := repository.NewEmailBounceRepository(s.db)

	// Initialize email services (needed for auth and org services)
	smtpProvider := service.NewSMTPProvider(&s.config.Email)
	templateEngine := service.NewTemplateEngine(emailTemplateRepo)
	emailService := service.NewEmailService(
		&s.config.Email,
		emailTemplateRepo,
		emailQueueRepo,
		emailBounceRepo,
		templateEngine,
		smtpProvider,
	)

	// Initialize services
	// HIGH-003: Token service now includes issuer/audience claims
	tokenService := service.NewTokenService(
		s.config.JWT.Secret,
		s.config.JWT.Issuer,
		s.config.JWT.Audience,
		s.config.JWT.AccessExpiry,
		s.config.JWT.RefreshExpiry,
	)
	passwordHasher := service.NewPasswordHasher()

	// HIGH-002: Audit service for auth events
	auditService := service.NewAuditService(auditLogRepo, service.DefaultAuditServiceConfig())
	s.SetAuditService(auditService)

	// CRIT-002: Auth service now includes password reset token repository
	authService := service.NewAuthService(
		userRepo,
		refreshTokenRepo,
		passwordResetTokenRepo,
		tokenService,
		passwordHasher,
		emailService,
		auditService,
		s.config.PasswordReset.TokenExpiry,
		roleRepo,
		userRoleRepo,
	)
	userService := service.NewUserService(userRepo, userRoleRepo, userPermissionRepo)
	s.userService = userService
	permissionService := service.NewPermissionService(permissionRepo)
	roleService := service.NewRoleService(roleRepo, rolePermissionRepo, permissionRepo)

	// Initialize organization service
	orgService := service.NewOrganizationService(organizationRepo, userRepo, s.enforcer, auditService, emailService, s.cache, slog.Default())

	// Initialize webhook service and handler
	webhookService := service.NewWebhookService(webhookRepo, webhookDeliveryRepo, &s.config.Webhook, s.logger, s.config.SSRF.ToInternal())
	s.SetWebhookService(webhookService)
	webhookHandler := handler.NewWebhookHandler(webhookService, s.enforcer, s.logger)

	// Initialize inbound webhook service, worker, handler, and rate limiter
	inboundWebhookConfigRepo := repository.NewInboundWebhookConfigRepository(s.db)
	inboundWebhookDeliveryRepo := repository.NewInboundWebhookDeliveryRepository(s.db)
	inboundWebhookService := service.NewInboundWebhookService(
		inboundWebhookConfigRepo,
		inboundWebhookDeliveryRepo,
		s.AuditService(),
		&s.config.InboundWebhook,
		slog.Default(),
	)
	inboundWebhookWorker := service.NewInboundWebhookWorker(&s.config.InboundWebhook, inboundWebhookService, inboundWebhookDeliveryRepo)
	s.SetInboundWebhookService(inboundWebhookService)
	s.SetInboundWebhookWorker(inboundWebhookWorker)

	// Construct rate limiter for public ingestion endpoint
	var inboundWebhookRateLimiter *service.InboundWebhookRateLimiter
	if s.redis != nil {
		inboundWebhookRateLimiter = service.NewInboundWebhookRateLimiter(
			s.redis,
			s.config.InboundWebhook.RateLimit,
			s.config.InboundWebhook.RateLimitWindow,
		)
	}

	inboundWebhookHandler := handler.NewInboundWebhookHandler(inboundWebhookService, inboundWebhookWorker, s.enforcer, inboundWebhookConfigRepo, inboundWebhookRateLimiter)

	// Initialize WebSocket hub and handler
	wsPresence := service.NewRedisPresence(s.redis, s.logger, s.config.WebSocket)
	wsRedisPubSub := service.NewRedisPubSub(s.redis, s.logger, s.config.WebSocket)
	wsHub := service.NewHub(wsPresence, wsRedisPubSub, s.logger, s.config.WebSocket)
	wsRedisPubSub.SetHub(wsHub) // break circular dependency: Hub ↔ RedisPubSub
	s.SetWsHub(wsHub)

	wsHandler := handler.NewWebSocketHandler(wsHub, wsPresence, s.enforcer, auditService, s.logger, s.config.WebSocket)
	s.SetWsHandler(wsHandler)

	// Initialize settings service
	userSettingsRepo := repository.NewUserSettingsRepository(s.db)
	systemSettingsRepo := repository.NewSystemSettingsRepository(s.db)
	settingsService := service.NewSettingsService(userSettingsRepo, systemSettingsRepo, s.auditSvc, slog.Default())

	// Initialize feature flag service
	featureFlagRepo := repository.NewFeatureFlagRepository(s.db)
	featureFlagService := service.NewFeatureFlagService(featureFlagRepo, s.enforcer, s.auditSvc, slog.Default())

	// Initialize comment service
	commentRepo := repository.NewCommentRepository(s.db)
	commentService := service.NewCommentService(commentRepo, userRepo, s.enforcer, s.auditSvc, slog.Default())

	// Initialize tag service
	tagRepo := repository.NewTagRepository(s.db)
	entityTagRepo := repository.NewEntityTagRepository(s.db)
	tagService := service.NewTagService(tagRepo, entityTagRepo, s.enforcer, s.auditSvc, slog.Default())
	tagHandler := handler.NewTagHandler(tagService)

	// Initialize API key service
	apiKeyService := service.NewAPIKeyService(apiKeyRepo, userRepo, auditService, s.enforcer)
	apiKeyHandler := handler.NewAPIKeyHandler(apiKeyService)

	// Initialize storage driver
	storageDriver, err := storage.NewDriver(storage.Config{
		Type:      s.config.Storage.Driver,
		LocalPath: s.config.Storage.LocalPath,
		BaseURL:   s.config.Storage.BaseURL,
	})
	if err != nil {
		slog.Error("Failed to initialize storage driver", "error", err)
		// Continue without media functionality if storage fails
		storageDriver = nil
	}
	s.SetStorageDriver(storageDriver)

	// Initialize media service
	var mediaService service.MediaService
	if storageDriver != nil {
		mediaService = service.NewMediaService(mediaRepo, s.enforcer, storageDriver, s.config.JWT.Secret)
	}

	// Initialize handlers
	authHandler := handler.NewAuthHandler(authService, s.sessionService)
	userHandler := handler.NewUserHandler(userService)
	permissionHandler := handler.NewPermissionHandler(permissionService)
	roleHandler := handler.NewRoleHandler(roleService)
	orgHandler := handler.NewOrganizationHandler(orgService)
	settingsHandler := handler.NewSettingsHandler(settingsService, s.enforcer)
	featureFlagHandler := handler.NewFeatureFlagHandler(featureFlagService, s.enforcer)
	commentHandler := handler.NewCommentHandler(commentService)

	// Initialize invoice module
	invoiceRepo := invoice.NewRepository(s.db)
	invoiceService := invoice.NewService(invoiceRepo, s.enforcer)
	s.invoiceService = invoiceService
	invoiceHandler := invoice.NewHandler(invoiceService, s.enforcer)

	// Initialize media handler if media service is available
	var mediaHandler *handler.MediaHandler
	var versionHandler *handler.MediaVersionHandler
	if mediaService != nil {
		// Use configured signing key or fallback to JWT secret for backwards compatibility
		signingKey := s.config.Storage.SigningKey
		if signingKey == "" {
			signingKey = s.config.JWT.Secret // Fallback to JWT secret
		}
		mediaHandler = handler.NewMediaHandler(mediaService, auditService, s.enforcer, signingKey)

		// Initialize media version dependencies
		mediaVersionRepo := repository.NewMediaVersionRepository(s.db)
		versionService := service.NewVersionService(mediaRepo, mediaVersionRepo, storageDriver, signingKey, auditService, s.enforcer)
		versionHandler = handler.NewMediaVersionHandler(versionService, mediaService, s.enforcer)
	}

	// Initialize data portability services and handler
	dpValidator := service.NewDataPortabilityValidator()
	dpRateLimiter := service.NewDataPortabilityRateLimiter(s.redis, s.config.DataPortability.ExportRateLimit, s.config.DataPortability.ImportRateLimit, s.config.DataPortability.ImportRateLimitRecords)
	entityRegistry := domain.NewEntityRegistry()

	exportJobRepo := repository.NewExportJobRepository(s.db)
	importJobRepo := repository.NewImportJobRepository(s.db)
	importIDMapRepo := repository.NewImportIDMapRepository(s.db)

	exportConfig := service.DefaultExportConfig()
	if s.config.Storage.SigningKey != "" {
		exportConfig.SigningKey = s.config.Storage.SigningKey
	} else {
		exportConfig.SigningKey = s.config.JWT.Secret
	}

	importConfig := service.DefaultImportConfig()

	var exportSvc service.ExportService
	var importSvc service.ImportService
	if storageDriver != nil {
		exportSvc = service.NewExportService(exportJobRepo, s.enforcer, dpRateLimiter, entityRegistry, s.logger, exportConfig)
		importSvc = service.NewImportService(importJobRepo, importIDMapRepo, dpValidator, dpRateLimiter, s.enforcer, entityRegistry, auditService, s.db, importConfig, s.logger)
		s.exportService = exportSvc
		s.importService = importSvc
	}

	dpHandler := handler.NewDataPortabilityHandler(exportSvc, importSvc, s.enforcer, dpRateLimiter, s.logger)

	// Swagger documentation (conditional based on config)
	if s.config.Swagger.Enabled {
		swagger := s.echo.Group(s.config.Swagger.Path)
		swagger.GET("/*", echoSwagger.WrapHandler)
		slog.Info("Swagger documentation enabled", "path", s.config.Swagger.Path)
	} else {
		slog.Info("Swagger documentation disabled")
	}

	// Health check routes (public, no auth required)
	healthHandler := handler.NewHealthHandler(s.db, s.redis)
	s.echo.GET("/healthz", healthHandler.Healthz)
	s.echo.GET("/readyz", healthHandler.Readyz)

	// Prometheus metrics endpoint (public, no auth required)
	// Root-level /metrics to avoid collision with /api/v1/analytics/metrics
	if s.config.OTel.MetricsEnabled {
		s.echo.GET(s.config.OTel.MetricsPath, echo.WrapHandler(telemetry.PrometheusHandler()))
	}

	// API v1 routes
	v1 := s.echo.Group("/api/v1")

	// Apply versioning middleware to v1 group
	// Order: Version context → Deprecation headers → Sunset enforcement → regular middleware
	v1.Use(middleware.APIVersion(middleware.APIVersionConfig{
		Version:             "v1",
		EnableVersionHeader: s.config.Versioning.EnableVersionHeader,
	}))

	// Add RFC 8594 deprecation headers if v1 is deprecated
	if s.config.Versioning.IsDeprecated("v1") {
		v1.Use(middleware.DeprecationHeaders(middleware.DeprecationConfig{
			Version:      "v1",
			DeprecatedAt: s.config.Versioning.GetDeprecatedAt("v1"),
			SunsetDate:   s.config.Versioning.SunsetDate,
			MigrationURL: s.config.Versioning.MigrationURL,
		}))
	}

	// Add sunset enforcement if enabled and sunset date is configured
	if s.config.Versioning.SunsetEnforce && !s.config.Versioning.SunsetDate.IsZero() {
		v1.Use(middleware.SunsetEnforcement(middleware.SunsetConfig{
			SunsetDate:    s.config.Versioning.SunsetDate,
			MigrationURL:  s.config.Versioning.MigrationURL,
			EnableEnforce: s.config.Versioning.SunsetEnforce,
		}))
	}

	// API v2 routes (placeholder for future expansion)
	v2 := s.echo.Group("/api/v2")
	v2.Use(middleware.APIVersion(middleware.APIVersionConfig{
		Version:             "v2",
		EnableVersionHeader: s.config.Versioning.EnableVersionHeader,
	}))
	v2.GET("/healthz", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"status":      "ok",
			"api_version": "v2",
		})
	})

	// Auth routes (public)
	auth := v1.Group("/auth")
	auth.POST("/register", authHandler.Register)
	auth.POST("/login", authHandler.Login)
	auth.POST("/refresh", authHandler.Refresh)
	auth.POST("/password-reset", authHandler.RequestPasswordReset)
	auth.POST("/password-reset/confirm", authHandler.ResetPassword)

	// Auth routes (protected - require JWT)
	authProtected := v1.Group("/auth")
	authProtected.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))
	authProtected.POST("/logout", authHandler.Logout)

	// 022: Session management routes (protected)
	// SessionHandler is created and registered in main.go if sessionService is available
	if s.sessionService != nil {
		sessionHandler := handler.NewSessionHandler(s.sessionService, s.auditSvc, s.enforcer)
		sessionHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// 2FA routes (protected)
	if s.twoFactorSvc != nil {
		twoFactorHandler := handler.NewTwoFactorHandler(s.twoFactorSvc)
		twoFactor := v1.Group("/auth/2fa")
		twoFactor.Use(middleware.JWT(middleware.JWTConfig{
			Secret: s.config.JWT.Secret,
		}))
		twoFactor.POST("/setup", twoFactorHandler.InitiateSetup)
		twoFactor.POST("/verify-enable", twoFactorHandler.VerifyAndEnable)
		twoFactor.GET("/status", twoFactorHandler.GetStatus)
		twoFactor.DELETE("", twoFactorHandler.Disable)
		twoFactor.POST("/regenerate-codes", twoFactorHandler.RegenerateCodes)

		// 2FA login verification (public - no JWT required, uses pending token)
		twoFactorPublic := v1.Group("/auth/2fa")
		twoFactorPublic.POST("/verify", twoFactorHandler.Verify2FALogin)
		twoFactorPublic.POST("/recovery-login", twoFactorHandler.UseRecoveryCode)
	}

	// MED-006: Auth metrics endpoint (protected, admin-only in production)
	metricsHandler := handler.NewMetricsHandler()
	metrics := v1.Group("/metrics")
	metrics.Use(middleware.JWT(middleware.JWTConfig{
		Secret: s.config.JWT.Secret,
	}))
	metrics.GET("/auth", metricsHandler.GetAuthMetrics)

	// Permission routes
	s.RegisterPermissionRoutes(v1, permissionHandler)

	// Role routes
	s.RegisterRoleRoutes(v1, roleHandler)

	// Invoice routes
	s.RegisterInvoiceRoutes(v1, invoiceHandler)

	// Media routes (if handler initialized)
	if mediaHandler != nil {
		mediaHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Media version routes (if handler initialized)
	if versionHandler != nil {
		versionHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// API Key routes
	s.RegisterAPIKeyRoutes(v1, apiKeyHandler)

	// Protected routes (require JWT authentication)
	protected := v1.Group("")
	protected.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Apply organization context extraction and plan-aware rate limiting
	// to all authenticated routes after JWT middleware.
	protected.Use(middleware.ExtractOrganizationID())
	if s.planAwareRateLimiter != nil {
		protected.Use(s.planAwareRateLimiter.Middleware())
	}

	// User routes
	protected.GET("/me", userHandler.GetCurrentUser)

	// User admin routes
	s.RegisterUserRoutes(v1, userHandler)

	// Organization routes
	s.RegisterOrganizationRoutes(v1, orgHandler)

	// Webhook routes
	s.RegisterWebhookRoutes(v1, webhookHandler)

	// Inbound webhook routes (public ingestion + admin management)
	inboundWebhookHandler.RegisterRoutes(v1, s.config.JWT.Secret)

	// Recovery routes
	if s.recoveryService != nil {
		recoveryHandler := handler.NewRecoveryHandler(s.recoveryService, s.enforcer)
		recoveryHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Bulk operation routes
	if s.bulkOperationHandler != nil {
		s.bulkOperationHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Scheduled task routes
	if s.scheduledTaskHandler == nil && s.db != nil {
		scheduledTaskRepo := repository.NewScheduledTaskRepository(s.db)
		scheduledTaskService := service.NewScheduledTaskService(scheduledTaskRepo, s.AuditService())
		s.scheduledTaskHandler = handler.NewScheduledTaskHandler(scheduledTaskService, s.eventBus, s.enforcer)
	}
	if s.scheduledTaskHandler != nil {
		s.scheduledTaskHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// WebSocket routes
	wsHandler.RegisterRoutes(v1, s.config.JWT.Secret)

	// Data portability routes (export + import)
	if exportSvc != nil || importSvc != nil {
		dpHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Settings routes
	s.RegisterSettingsRoutes(v1, settingsHandler)

	// Feature flag routes
	s.RegisterFeatureFlagRoutes(v1, featureFlagHandler)

	// Comment routes
	s.RegisterCommentRoutes(v1, commentHandler)

	// Tag routes
	s.RegisterTagRoutes(v1, tagHandler)

	// Email routes
	s.RegisterEmailRoutes(v1)

	// Notification routes
	notificationRepo := repository.NewNotificationRepository(s.db)
	notificationPrefRepo := repository.NewNotificationPreferenceRepository(s.db)
	notificationService := service.NewNotificationService(notificationRepo, notificationPrefRepo, emailService, userRepo, s.cache, slog.Default())
	notificationHandler := handler.NewNotificationHandler(notificationService)
	s.RegisterNotificationRoutes(v1, notificationHandler)

	// Activity feed routes
	activityRepo := repository.NewActivityRepository(s.db)
	activityReadRepo := repository.NewActivityReadRepository(s.db)
	activityFollowRepo := repository.NewActivityFollowRepository(s.db)
	activityService := service.NewActivityService(activityRepo, activityReadRepo, activityFollowRepo, userRepo, s.enforcer, auditService, slog.Default())
	activityFollowService := service.NewActivityFollowService(activityFollowRepo, s.enforcer, auditService, slog.Default())
	s.SetActivityService(activityService)
	activityHandler := handler.NewActivityHandler(activityService, activityFollowService, s.enforcer)
	activityHandler.RegisterRoutes(v1, s.config.JWT.Secret)

	// Analytics dashboard routes
	if s.analyticsService != nil {
		analyticsHandler := handler.NewAnalyticsHandler(s.analyticsService, s.enforcer, s.aggregationWorker)
		analyticsHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Idempotency key routes
	if s.idempotencyService != nil && s.config.Idempotency.Enabled {
		idempotencyHandler := handler.NewIdempotencyHandler(s.idempotencyService, s.AuditService(), s.enforcer)
		idempotencyHandler.RegisterRoutes(v1, s.config.JWT.Secret)

		// Apply idempotency middleware to protected group
		// The middleware self-skips for GET/DELETE/OPTIONS/HEAD methods
		idempotencyMiddleware := middleware.NewIdempotencyMiddleware(s.cache, s.idempotencyService, s.config.Idempotency, slog.Default())
		protected.Use(idempotencyMiddleware.Middleware())
	}

	// Rate limit plan management routes
	if s.rateLimitPlanService != nil {
		rateLimitPlanHandler := handler.NewRateLimitPlanHandler(s.rateLimitPlanService, s.AuditService(), s.enforcer)
		rateLimitPlanHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// GDPR data export routes
	if s.gdprDataExportService != nil {
		gdprHandler := handler.NewGDPRDataExportHandler(s.gdprDataExportService, s.AuditService(), s.enforcer)
		gdprHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Circuit breaker routes
	if s.circuitBreakerService != nil {
		circuitBreakerHandler := handler.NewCircuitBreakerHandler(s.circuitBreakerService, s.AuditService(), s.enforcer)
		circuitBreakerHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Detailed health routes
	if s.detailedHealthService != nil && s.config.DetailedHealth.Enabled {
		detailedHealthHandler := handler.NewDetailedHealthHandler(s.detailedHealthService, s.AuditService(), s.enforcer)
		detailedHealthHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// OAuth provider and login routes
	oauthEncryptionService, encryptionErr := service.NewOAuthEncryptionService([]byte(s.config.JWT.Secret))
	if encryptionErr != nil {
		slog.Error("Failed to create OAuth encryption service", "error", encryptionErr)
	}
	if oauthEncryptionService != nil {
		oauthProviderRepo := repository.NewOAuthProviderRepository(s.db)
		oauthAccountRepo := repository.NewOAuthAccountRepository(s.db)
		oauthStateManager := service.NewRedisOAuthStateManager(s.redis, s.config.OAuth, s.logger)

		// OAuth provider service (admin CRUD)
		oauthProviderService := service.NewOAuthProviderService(
			oauthProviderRepo,
			oauthEncryptionService,
			s.auditSvc,
			s.config.OAuth,
			s.logger,
		)
		s.SetOAuthProviderService(oauthProviderService)
		oauthProviderHandler := handler.NewOAuthProviderHandler(oauthProviderService, s.enforcer, s.logger)
		oauthProviderHandler.RegisterRoutes(v1, s.config.JWT.Secret)

		// OAuth login service (login, callback, link flows)
		oauthLoginService := service.NewOAuthLoginService(
			oauthProviderRepo,
			oauthAccountRepo,
			userRepo,
			roleRepo,
			userRoleRepo,
			refreshTokenRepo,
			oauthStateManager,
			oauthEncryptionService,
			tokenService,
			auditService,
			s.config.OAuth,
			s.logger,
			s.config.SSRF.ToInternal(),
		)
		s.SetOAuthLoginService(oauthLoginService)

		// OAuth login handler (initiate, callback, link)
		oauthLoginHandler := handler.NewOAuthLoginHandler(oauthLoginService, s.enforcer, s.logger, s.config.OAuth)
		oauthLoginHandler.RegisterRoutes(v1, s.config.JWT.Secret)

		// OAuth account handler (unlink, list linked accounts)
		oauthAccountHandler := handler.NewOAuthAccountHandler(
			oauthProviderService,
			oauthAccountRepo,
			oauthProviderRepo,
			userRepo,
			s.enforcer,
			s.auditSvc,
			s.logger,
		)
		oauthAccountHandler.RegisterRoutes(v1, s.config.JWT.Secret)
	}

	// Search routes
	savedSearchRepo := repository.NewSavedSearchRepository(s.db)
	searchService := service.NewSearchService(s.db, savedSearchRepo, slog.Default())
	searchHandler := handler.NewSearchHandler(searchService, auditService)
	s.RegisterSearchRoutes(v1, searchHandler)

	s.RegisterJobRoutes(v1)
}

// RegisterEmailRoutes registers email-related routes
// Requires JWT authentication and permission checks
func (s *Server) RegisterEmailRoutes(api *echo.Group) {
	// Initialize email repositories
	emailTemplateRepo := repository.NewEmailTemplateRepository(s.db)
	emailQueueRepo := repository.NewEmailQueueRepository(s.db)
	emailBounceRepo := repository.NewEmailBounceRepository(s.db)

	// Initialize email services
	var emailProvider service.EmailProvider
	switch s.config.Email.Provider {
	case "sendgrid":
		ssrfCfg := s.config.SSRF.ToInternal()
		emailProvider = service.NewSendGridProvider(&s.config.Email, &ssrfCfg)
	case "ses":
		sesCfg := &config.SESConfig{
			Region:          s.config.Email.AWSRegion,
			AccessKeyID:     s.config.Email.AWSAccessKeyID,
			SecretAccessKey: s.config.Email.AWSSecretAccessKey,
			FromAddress:     s.config.Email.SESFromAddress,
			FromName:        s.config.Email.SESFromName,
		}
		emailProvider = service.NewSESProvider(sesCfg)
	default:
		emailProvider = service.NewSMTPProvider(&s.config.Email)
	}
	s.emailProvider = emailProvider
	templateEngine := service.NewTemplateEngine(emailTemplateRepo)
	emailService := service.NewEmailService(
		&s.config.Email,
		emailTemplateRepo,
		emailQueueRepo,
		emailBounceRepo,
		templateEngine,
		emailProvider,
	)

	// Initialize handlers
	emailTemplateHandler := handler.NewEmailTemplateHandler(emailService, emailTemplateRepo)
	emailHandler := handler.NewEmailHandler(emailService, emailQueueRepo)

	// Email template routes (require JWT + permissions)
	templates := api.Group("/email-templates")
	templates.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Permission check for template management
	if s.enforcer != nil {
		templates.Use(middleware.RequirePermission(s.enforcer, "email_templates", "manage"))
	}

	// Apply audit middleware
	if s.auditSvc != nil {
		templates.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	templates.POST("", emailTemplateHandler.Create)
	templates.GET("", emailTemplateHandler.GetAll)
	templates.GET("/:id", emailTemplateHandler.GetByID)
	templates.PUT("/:id", emailTemplateHandler.Update)
	templates.DELETE("/:id", emailTemplateHandler.Delete)

	// Email sending routes (require JWT)
	emails := api.Group("/emails")
	emails.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Apply audit middleware for email operations
	if s.auditSvc != nil {
		emails.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	emails.POST("", emailHandler.SendEmail)
	emails.GET("/:id", emailHandler.GetStatus)

	// Webhook routes (public - no auth required)
	webhooks := api.Group("/webhooks")
	webhooks.POST("/:provider/delivery", emailHandler.WebhookDelivery)
	webhooks.POST("/:provider/bounce", emailHandler.WebhookBounce)
}

// RegisterNotificationRoutes registers notification-related routes.
// Uses JWT middleware for authentication. Ownership is enforced at the service/repository layer,
// so no RequirePermission middleware is applied here.
func (s *Server) RegisterNotificationRoutes(api *echo.Group, notifHandler *handler.NotificationHandler) {
	notifications := api.Group("/notifications")

	// JWT middleware - required
	notifications.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// NO RequirePermission middleware - ownership is enforced in service/repository layer

	// Audit middleware
	if s.auditSvc != nil {
		notifications.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	notifications.GET("", notifHandler.List)
	notifications.GET("/unread-count", notifHandler.CountUnread)
	notifications.PATCH("/:id/read", notifHandler.MarkAsRead)
	notifications.POST("/read-all", notifHandler.MarkAllAsRead)
	notifications.DELETE("/:id", notifHandler.Archive)
	notifications.GET("/preferences", notifHandler.GetPreferences)
	notifications.PUT("/preferences", notifHandler.UpdatePreference)
}

// RegisterSearchRoutes registers search and saved search routes.
// Uses JWT middleware for authentication. Ownership is enforced at the service/repository layer.
func (s *Server) RegisterSearchRoutes(api *echo.Group, searchHandler *handler.SearchHandler) {
	search := api.Group("/search")

	search.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	search.GET("", searchHandler.Search)

	savedSearches := api.Group("/saved-searches")
	savedSearches.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	if s.auditSvc != nil {
		savedSearches.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	savedSearches.POST("", searchHandler.CreateSavedSearch)
	savedSearches.GET("", searchHandler.ListSavedSearches)
	savedSearches.GET("/:id", searchHandler.GetSavedSearch)
	savedSearches.PUT("/:id", searchHandler.UpdateSavedSearch)
	savedSearches.DELETE("/:id", searchHandler.DeleteSavedSearch)
}

// RegisterPermissionRoutes registers permission-related routes
// Requires JWT authentication and permission:manage permission for write operations
func (s *Server) RegisterPermissionRoutes(api *echo.Group, permHandler *handler.PermissionHandler) {
	permissions := api.Group("/permissions")

	// All permission routes require JWT authentication
	permissions.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Permission management requires permission:manage permission
	if s.enforcer != nil {
		permissions.Use(middleware.RequirePermission(s.enforcer, "permissions", "manage"))
	}

	// Apply audit middleware to mutating routes
	if s.auditSvc != nil {
		permissions.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	permissions.POST("", permHandler.Create)
	permissions.GET("", permHandler.GetAll)
}

// RegisterRoleRoutes registers role-related routes
// Requires JWT authentication and role:manage permission
func (s *Server) RegisterRoleRoutes(api *echo.Group, roleHandler *handler.RoleHandler) {
	roles := api.Group("/roles")

	// All role routes require JWT authentication
	roles.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Role management requires role:manage permission
	if s.enforcer != nil {
		roles.Use(middleware.RequirePermission(s.enforcer, "roles", "manage"))
	}

	// Apply audit middleware to mutating routes
	if s.auditSvc != nil {
		roles.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	roles.POST("", roleHandler.Create)
	roles.GET("", roleHandler.GetAll)
	roles.GET("/:id", roleHandler.GetByID)
	roles.PUT("/:id", roleHandler.Update)
	roles.DELETE("/:id", roleHandler.SoftDelete)
	roles.POST("/:id/permissions/:pid", roleHandler.AttachPermission)
	roles.DELETE("/:id/permissions/:pid", roleHandler.DetachPermission)
}

// RegisterUserRoutes registers user admin routes
// Requires JWT authentication and user:manage permission
func (s *Server) RegisterUserRoutes(api *echo.Group, userHandler *handler.UserHandler) {
	users := api.Group("/users")

	// All user routes require JWT authentication
	users.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// User management requires user:manage permission
	if s.enforcer != nil {
		users.Use(middleware.RequirePermission(s.enforcer, "users", "manage"))
	}

	// Apply audit middleware to mutating routes
	if s.auditSvc != nil {
		users.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	users.GET("", userHandler.ListUsers)
	users.POST("", userHandler.CreateUser)
	users.GET("/:id", userHandler.GetUserByID)
	users.PUT("/:id", userHandler.UpdateUser)
	users.DELETE("/:id", userHandler.SoftDelete)
	users.POST("/:id/roles", userHandler.AssignRole)
	users.DELETE("/:id/roles/:roleId", userHandler.RemoveRole)
	users.GET("/:id/roles", userHandler.GetUserRoles)
	users.POST("/:id/permissions", userHandler.GrantPermission)
	users.DELETE("/:id/permissions/:permId", userHandler.RemovePermission)
	users.GET("/:id/effective-permissions", userHandler.GetEffectivePermissions)
}

// RegisterAPIKeyRoutes registers API key management routes
// Requires JWT authentication. Users can only manage their own API keys.
func (s *Server) RegisterAPIKeyRoutes(api *echo.Group, apiKeyHandler *handler.APIKeyHandler) {
	apiKeys := api.Group("/api-keys")

	// All API key routes require JWT authentication
	apiKeys.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Apply audit middleware for mutating operations
	if s.auditSvc != nil {
		apiKeys.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	// CRUD routes - ownership is checked in handlers
	apiKeys.POST("", apiKeyHandler.Create)
	apiKeys.GET("", apiKeyHandler.List)
	apiKeys.GET("/:id", apiKeyHandler.GetByID)
	apiKeys.DELETE("/:id", apiKeyHandler.Revoke)
}

// RegisterInvoiceRoutes registers invoice-related routes
// Requires JWT authentication and permission checks
func (s *Server) RegisterInvoiceRoutes(api *echo.Group, invoiceHandler *invoice.Handler) {
	invoices := api.Group("/invoices")

	// All invoice routes require JWT authentication
	invoices.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Invoice management requires invoice:view permission for read operations
	// and invoice:create, invoice:update, invoice:delete for write operations
	if s.enforcer != nil {
		// Apply permission middleware for invoice operations
		invoices.Use(middleware.RequirePermission(s.enforcer, "invoices", "view"))
	}

	// Apply audit middleware to mutating routes
	if s.auditSvc != nil {
		invoices.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	// CRUD routes - permission checks handled in handler (ownership scope)
	invoices.POST("", invoiceHandler.Create)       // invoice:create checked via ownership
	invoices.GET("", invoiceHandler.List)          // invoice:view checked via ownership
	invoices.GET("/:id", invoiceHandler.GetByID)   // invoice:view checked via ownership
	invoices.PUT("/:id", invoiceHandler.Update)    // invoice:update checked via ownership
	invoices.DELETE("/:id", invoiceHandler.Delete) // invoice:delete checked via ownership
}

// RegisterOrganizationRoutes registers organization-related routes
// Requires JWT authentication. Write operations require specific permissions.
func (s *Server) RegisterOrganizationRoutes(api *echo.Group, orgHandler *handler.OrganizationHandler) {
	orgs := api.Group("/organizations")

	// All organization routes require JWT authentication
	orgs.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Apply audit middleware to mutating routes
	if s.auditSvc != nil {
		orgs.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	// CRUD routes - permission checks handled in handler (organization scope)
	orgs.POST("", orgHandler.Create)                              // Create organization (auth required)
	orgs.GET("", orgHandler.List)                                 // List user's organizations (auth required)
	orgs.GET("/:id", orgHandler.GetByID)                          // Get organization (auth + membership check)
	orgs.PUT("/:id", orgHandler.Update)                           // Update organization (auth + manage permission)
	orgs.DELETE("/:id", orgHandler.Delete)                        // Delete organization (auth + manage permission)
	orgs.POST("/:id/members", orgHandler.AddMember)               // Add member (auth + invite permission)
	orgs.GET("/:id/members", orgHandler.GetMembers)               // Get members (auth + membership check)
	orgs.DELETE("/:id/members/:user_id", orgHandler.RemoveMember) // Remove member (auth + remove permission)
}

// RegisterWebhookRoutes registers webhook CRUD routes.
// All routes require JWT authentication. Permission checks are handled in the handler.
func (s *Server) RegisterWebhookRoutes(api *echo.Group, webhookHandler *handler.WebhookHandler) {
	webhooks := api.Group("/webhooks")

	// All webhook routes require JWT authentication
	webhooks.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// Apply organization context middleware (extracts X-Organization-ID header)
	webhooks.Use(middleware.ExtractOrganizationID())

	// Apply audit middleware to mutating routes
	if s.auditSvc != nil {
		webhooks.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	// CRUD routes - permission checks handled in handler (webhook scope)
	webhooks.POST("", webhookHandler.Create)           // Create webhook (auth + webhooks:manage)
	webhooks.GET("", webhookHandler.List)              // List webhooks (auth + webhooks:view)
	webhooks.GET("/:id", webhookHandler.GetByID)       // Get webhook (auth + webhooks:view + ownership)
	webhooks.PUT("/:id", webhookHandler.Update)        // Update webhook (auth + webhooks:manage + ownership)
	webhooks.DELETE("/:id", webhookHandler.SoftDelete) // Delete webhook (auth + webhooks:manage + ownership)

	// Delivery routes - permission checks handled in handler
	webhooks.GET("/:id/deliveries", webhookHandler.ListDeliveries)                      // List deliveries (auth + webhooks:view + ownership)
	webhooks.GET("/:id/deliveries/:delivery_id", webhookHandler.GetDelivery)            // Get delivery (auth + webhooks:view + ownership)
	webhooks.POST("/:id/deliveries/:delivery_id/replay", webhookHandler.ReplayDelivery) // Replay delivery (auth + webhooks:manage + ownership)
}

// RegisterSettingsRoutes registers settings-related routes
// All routes require JWT authentication and organization context via X-Organization-ID header
func (s *Server) RegisterSettingsRoutes(api *echo.Group, settingsHandler *handler.SettingsHandler) {
	settings := api.Group("/settings")

	// All settings routes require JWT authentication
	settings.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	// User settings routes
	settings.GET("/user", settingsHandler.GetUserSettings)    // Get user settings
	settings.PUT("/user", settingsHandler.UpdateUserSettings) // Update user settings

	// Effective settings (merged system + user)
	settings.GET("/effective", settingsHandler.GetEffectiveSettings)

	// System settings routes
	settings.GET("/system", settingsHandler.GetSystemSettings)    // Get system settings
	settings.PUT("/system", settingsHandler.UpdateSystemSettings) // Update system settings (manage_system permission enforced by handler/middleware)
}

func (s *Server) RegisterJobRoutes(api *echo.Group) {
	jobRepo := repository.NewJobRepositoryWithQueueKey(s.redis, s.config.Job.QueueKey)
	jobService := service.NewJobService(jobRepo, &s.config.Job, slog.Default())
	s.jobService = jobService

	jobHandler := handler.NewJobHandler(jobService, s.enforcer, slog.Default())

	jobs := api.Group("/jobs")

	jobs.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	if s.auditSvc != nil {
		jobs.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	jobs.POST("", jobHandler.Submit)
	jobs.GET("", jobHandler.List)
	jobs.GET("/:id", jobHandler.GetByID)
	jobs.DELETE("/:id", jobHandler.Cancel)
	jobs.POST("/:id/resubmit", jobHandler.ResubmitJob)
}

func (s *Server) RegisterFeatureFlagRoutes(api *echo.Group, featureFlagHandler *handler.FeatureFlagHandler) {
	featureFlags := api.Group("/feature-flags")

	featureFlags.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	featureFlags.Use(middleware.ExtractOrganizationID())

	if s.auditSvc != nil {
		featureFlags.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	featureFlags.POST("", featureFlagHandler.Create)
	featureFlags.GET("", featureFlagHandler.List)
	featureFlags.GET("/evaluate", featureFlagHandler.EvaluateAll)
	featureFlags.GET("/:id", featureFlagHandler.GetByID)
	featureFlags.PUT("/:id", featureFlagHandler.Update)
	featureFlags.DELETE("/:id", featureFlagHandler.Delete)
	featureFlags.GET("/:key/evaluate", featureFlagHandler.Evaluate)
}

func (s *Server) RegisterCommentRoutes(api *echo.Group, commentHandler *handler.CommentHandler) {
	comments := api.Group("/comments")

	comments.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))

	comments.Use(middleware.ExtractOrganizationID())

	if s.auditSvc != nil {
		comments.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	comments.PUT("/:id", commentHandler.Update)
	comments.DELETE("/:id", commentHandler.Delete)
	comments.GET("/:id", commentHandler.GetByID)
	comments.GET("/:id/replies", commentHandler.ListReplies)
	comments.POST("/:id/pin", commentHandler.Pin)
	comments.POST("/:id/unpin", commentHandler.Unpin)

	commentable := api.Group("")
	commentable.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))
	commentable.Use(middleware.ExtractOrganizationID())
	if s.auditSvc != nil {
		commentable.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}
	commentable.POST("/:type/:id/comments", commentHandler.Create)
	commentable.GET("/:type/:id/comments", commentHandler.ListByCommentable)
}

func (s *Server) RegisterTagRoutes(api *echo.Group, tagHandler *handler.TagHandler) {
	tags := api.Group("/tags")
	tags.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))
	tags.Use(middleware.ExtractOrganizationID())

	if s.auditSvc != nil {
		tags.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}

	tags.GET("/autocomplete", tagHandler.Autocomplete)
	tags.GET("/slug/:slug", tagHandler.GetBySlug)
	tags.GET("/:id", tagHandler.GetByID)
	tags.GET("", tagHandler.List)
	tags.POST("", tagHandler.Create)
	tags.PUT("/:id", tagHandler.Update)
	tags.DELETE("/:id", tagHandler.Delete)

	tagRoutes := api.Group("")
	tagRoutes.Use(middleware.JWT(middleware.JWTConfig{
		Secret:     s.config.JWT.Secret,
		ContextKey: "user",
	}))
	tagRoutes.Use(middleware.ExtractOrganizationID())
	if s.auditSvc != nil {
		tagRoutes.Use(middleware.Audit(middleware.AuditMiddlewareConfig{
			Skipper:      middleware.DefaultAuditSkipper(),
			AuditService: s.auditSvc,
		}))
	}
	tagRoutes.POST("/:type/:id/tags", tagHandler.AttachTags)
	tagRoutes.DELETE("/:type/:id/tags", tagHandler.DetachTags)
	tagRoutes.GET("/:type/:id/tags", tagHandler.ListEntityTags)
}

// HealthCheck performs health checks on dependencies
func (s *Server) HealthCheck(ctx context.Context) error {
	// Check database
	if s.db != nil {
		sqlDB, err := s.db.DB()
		if err != nil {
			return fmt.Errorf("database connection error: %w", err)
		}
		if err := sqlDB.PingContext(ctx); err != nil {
			return fmt.Errorf("database ping failed: %w", err)
		}
	}

	// Check Redis
	if s.redis != nil {
		if err := s.redis.Ping(ctx).Err(); err != nil {
			return fmt.Errorf("redis ping failed: %w", err)
		}
	}

	return nil
}

// isDebugMode checks if debug mode should be enabled based on environment.
// Returns true if LOG_LEVEL is set to "debug" (case-insensitive).
func isDebugMode() bool {
	logLevel := os.Getenv("LOG_LEVEL")
	return logLevel == "debug" || logLevel == "DEBUG"
}
