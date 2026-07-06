package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/repository"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"log/slog"
)



// InboundWebhookService handles inbound webhook business logic.
// MED-3: Service does NOT hold enforcer - permission checks via middleware.
type InboundWebhookService struct {
	configRepo   repository.InboundWebhookConfigRepository
	deliveryRepo repository.InboundWebhookDeliveryRepository
	eventBus     *domain.EventBus
	auditService *AuditService
	config       *config.InboundWebhookConfig
	logger       logger.Logger
}

// NewInboundWebhookService creates a new InboundWebhookService instance.
func NewInboundWebhookService(
	configRepo repository.InboundWebhookConfigRepository,
	deliveryRepo repository.InboundWebhookDeliveryRepository,
	auditService *AuditService,
	cfg *config.InboundWebhookConfig,
	log *slog.Logger,
) *InboundWebhookService {
	return &InboundWebhookService{
		configRepo:   configRepo,
		deliveryRepo: deliveryRepo,
		auditService: auditService,
		config:       cfg,
		logger:       logger.NewSlogLogger(log.Handler(), logger.LevelInfo),
	}
}

// SetEventBus sets the EventBus for publishing events.
// Uses setter pattern for post-construction injection (matches WebhookService/ActivityService pattern).
func (s *InboundWebhookService) SetEventBus(eventBus *domain.EventBus) {
	s.eventBus = eventBus
}

// CreateInboundWebhookConfigDTO holds request data for creating inbound webhook configs.
type CreateInboundWebhookConfigDTO struct {
	Name            string   `json:"name"`
	Provider        string   `json:"provider"`
	Events          []string `json:"events"`
	SignatureHeader *string  `json:"signature_header,omitempty"`
	Active          *bool    `json:"active,omitempty"`
}

// UpdateInboundWebhookConfigDTO holds request data for updating inbound webhook configs.
type UpdateInboundWebhookConfigDTO struct {
	Name            *string   `json:"name,omitempty"`
	Events          *[]string `json:"events,omitempty"`
	Active          *bool     `json:"active,omitempty"`
	SignatureHeader *string   `json:"signature_header,omitempty"`
}

// InboundWebhookVerifyResult holds the result of signature verification (passed from middleware to service).
type InboundWebhookVerifyResult struct {
	Config       *domain.InboundWebhookConfig
	Body         []byte
	Signature    string
	Timestamp    string
	Provider     string
	EventType    string
	Headers      map[string]string
}

// Ingest processes an inbound webhook payload that has already been verified by middleware.
// CRIT-3: Body is already buffered by middleware - just store it.
// CRIT-4: Size limit already enforced by middleware.
func (s *InboundWebhookService) Ingest(ctx context.Context, result *InboundWebhookVerifyResult) (*domain.InboundWebhookDelivery, error) {
	// Store raw body as JSON value - json.Marshal on []byte produces a base64 JSON string.
	// For non-JSON payloads, wrap as {"raw": "<base64>"} to preserve original content.
	var payloadJSON []byte
	if len(result.Body) > 0 && json.Valid(result.Body) {
		payloadJSON = result.Body
	} else if len(result.Body) > 0 {
		wrapped, err := json.Marshal(map[string]string{"raw": base64.StdEncoding.EncodeToString(result.Body)})
		if err != nil {
			return nil, apperrors.WrapInternal(err)
		}
		payloadJSON = wrapped
	} else {
		payloadJSON = []byte(`{}`)
	}

	headersJSON, err := json.Marshal(result.Headers)
	if err != nil {
		s.logger.Error(ctx, "failed to marshal headers",
			logger.String("provider", result.Provider),
			logger.Err(err),
		)
		return nil, apperrors.WrapInternal(err)
	}

	// Create delivery record with OrganizationID from config (FR-017)
	delivery := &domain.InboundWebhookDelivery{
		ConfigID:       result.Config.ID,
		OrganizationID: result.Config.OrganizationID,
		Provider:       result.Provider,
		EventType:      result.EventType,
		Payload:        payloadJSON,
		Headers:        headersJSON,
		Status:         domain.DeliveryStatusPending,
		Attempts:       0,
	}

	if err := s.deliveryRepo.Create(ctx, delivery); err != nil {
		s.logger.Error(ctx, "failed to create delivery record",
			logger.String("provider", result.Provider),
			logger.Err(err),
		)
		return nil, apperrors.WrapInternal(err)
	}

	s.logger.Info(ctx, "inbound webhook received",
		logger.String("delivery_id", delivery.ID.String()),
		logger.String("provider", result.Provider),
		logger.String("event_type", result.EventType),
		logger.String("config_id", result.Config.ID.String()),
	)

	return delivery, nil
}

// CreateConfig creates a new inbound webhook config.
func (s *InboundWebhookService) CreateConfig(ctx context.Context, orgID *uuid.UUID, dto *CreateInboundWebhookConfigDTO) (*domain.InboundWebhookConfig, error) {
	// Validate name
	name := dto.Name
	if name == "" {
		return nil, apperrors.NewAppError("VALIDATION_ERROR", "name is required", 422)
	}

	// Validate provider
	if dto.Provider != "stripe" && dto.Provider != "github" && dto.Provider != "slack" && dto.Provider != "custom" {
		return nil, apperrors.NewAppError("VALIDATION_ERROR", "invalid provider", 422)
	}

	// Generate endpoint path from name
	endpointPath := generateEndpointPath(name)

	// Generate secret
	secret, err := generateSecret()
	if err != nil {
		s.logger.Error(ctx, "failed to generate secret")
		return nil, apperrors.WrapInternal(err)
	}

	// Serialize events
	eventsJSON, err := json.Marshal(dto.Events)
	if err != nil {
		return nil, apperrors.WrapInternal(err)
	}

	active := true
	if dto.Active != nil {
		active = *dto.Active
	}

	config := &domain.InboundWebhookConfig{
		OrganizationID:  orgID,
		Name:            name,
		Provider:        dto.Provider,
		Secret:          secret,
		Events:          eventsJSON,
		Active:          active,
		EndpointPath:    endpointPath,
	}
	if dto.SignatureHeader != nil {
		config.SignatureHeader = dto.SignatureHeader
	}

	if err := s.configRepo.Create(ctx, config); err != nil {
		s.logger.Error(ctx, "failed to create config",
			logger.String("name", name),
			logger.Err(err),
		)
		return nil, apperrors.WrapInternal(err)
	}

	s.logger.Info(ctx, "inbound webhook config created",
		logger.String("config_id", config.ID.String()),
		logger.String("name", name),
		logger.String("provider", config.Provider),
	)

	if s.auditService != nil {
		_ = s.auditService.LogAction(ctx, uuid.Nil, "inbound_webhook_config.created", "inbound_webhook_config", config.ID.String(), nil, config.ToResponse(), "", "")
	}

	return config, nil
}

// ListConfigs lists inbound webhook configs with pagination.
func (s *InboundWebhookService) ListConfigs(ctx context.Context, orgID *uuid.UUID, activeOnly bool, page, pageSize int) ([]*domain.InboundWebhookConfig, int64, error) {
	return s.configRepo.List(ctx, orgID, activeOnly, pageSize, (page-1)*pageSize)
}

// GetConfig gets a single inbound webhook config by ID.
func (s *InboundWebhookService) GetConfig(ctx context.Context, id uuid.UUID) (*domain.InboundWebhookConfig, error) {
	return s.configRepo.FindByID(ctx, id)
}

// UpdateConfig updates an inbound webhook config.
func (s *InboundWebhookService) UpdateConfig(ctx context.Context, id uuid.UUID, dto *UpdateInboundWebhookConfigDTO) (*domain.InboundWebhookConfig, error) {
	config, err := s.configRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Update fields if provided
	if dto.Name != nil {
		config.Name = *dto.Name
	}
	if dto.Events != nil {
		eventsJSON, err := json.Marshal(dto.Events)
		if err != nil {
			return nil, apperrors.WrapInternal(err)
		}
		config.Events = eventsJSON
	}
	if dto.Active != nil {
		config.Active = *dto.Active
	}
	if dto.SignatureHeader != nil {
		config.SignatureHeader = dto.SignatureHeader
	}

	if err := s.configRepo.Update(ctx, config); err != nil {
		s.logger.Error(ctx, "failed to update config",
			logger.String("config_id", id.String()),
			logger.Err(err),
		)
		return nil, apperrors.WrapInternal(err)
	}

	s.logger.Info(ctx, "inbound webhook config updated",
		logger.String("config_id", config.ID.String()),
	)

	if s.auditService != nil {
		_ = s.auditService.LogAction(ctx, uuid.Nil, "inbound_webhook_config.updated", "inbound_webhook_config", config.ID.String(), nil, config.ToResponse(), "", "")
	}

	return config, nil
}

// RotateSecret generates a new secret for an inbound webhook config.
// HIGH-3: Old secret is stored as previous_secret with grace period.
func (s *InboundWebhookService) RotateSecret(ctx context.Context, id uuid.UUID) (*domain.InboundWebhookConfig, error) {
	config, err := s.configRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Store old secret as previous
	config.PreviousSecret = config.Secret
	now := time.Now()
	config.SecretRotatedAt = &now

	// Generate new secret
	newSecret, err := generateSecret()
	if err != nil {
		s.logger.Error(ctx, "failed to generate new secret")
		return nil, apperrors.WrapInternal(err)
	}
	config.Secret = newSecret

	if err := s.configRepo.Update(ctx, config); err != nil {
		s.logger.Error(ctx, "failed to rotate secret",
			logger.String("config_id", id.String()),
			logger.Err(err),
		)
		return nil, apperrors.WrapInternal(err)
	}

	s.logger.Info(ctx, "inbound webhook secret rotated",
		logger.String("config_id", config.ID.String()),
	)

	if s.auditService != nil {
		_ = s.auditService.LogAction(ctx, uuid.Nil, "inbound_webhook_config.secret_rotated", "inbound_webhook_config", config.ID.String(), nil, config.ToResponse(), "", "")
	}

	return config, nil
}

// DeleteConfig soft-deletes an inbound webhook config.
func (s *InboundWebhookService) DeleteConfig(ctx context.Context, id uuid.UUID) error {
	if err := s.configRepo.SoftDelete(ctx, id); err != nil {
		s.logger.Error(ctx, "failed to delete config",
			logger.String("config_id", id.String()),
			logger.Err(err),
		)
		return err
	}

	s.logger.Info(ctx, "inbound webhook config deleted",
		logger.String("config_id", id.String()),
	)

	if s.auditService != nil {
		_ = s.auditService.LogAction(ctx, uuid.Nil, "inbound_webhook_config.deleted", "inbound_webhook_config", id.String(), nil, nil, "", "")
	}

	return nil
}

// ListDeliveries lists deliveries for a config with pagination.
func (s *InboundWebhookService) ListDeliveries(ctx context.Context, configID uuid.UUID, page, pageSize int) ([]*domain.InboundWebhookDelivery, int64, error) {
	return s.deliveryRepo.List(ctx, configID, page, pageSize)
}

// GetDelivery gets a single delivery by ID.
func (s *InboundWebhookService) GetDelivery(ctx context.Context, id uuid.UUID) (*domain.InboundWebhookDelivery, error) {
	return s.deliveryRepo.FindByID(ctx, id)
}

// ReplayDelivery resets a failed delivery to pending status for reprocessing.
func (s *InboundWebhookService) ReplayDelivery(ctx context.Context, id uuid.UUID) error {
	delivery, err := s.deliveryRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	// Can only replay failed deliveries
	if delivery.Status != domain.DeliveryStatusFailed {
		return apperrors.NewAppError("CONFLICT", "can only replay failed deliveries", 409)
	}

	// Reset to pending
	if err := s.deliveryRepo.UpdateForRetry(ctx, id, 0, time.Time{}); err != nil {
		s.logger.Error(ctx, "failed to replay delivery",
			logger.String("delivery_id", id.String()),
			logger.Err(err),
		)
		return apperrors.WrapInternal(err)
	}

	s.logger.Info(ctx, "inbound webhook delivery replayed",
		logger.String("delivery_id", id.String()),
	)

	if s.auditService != nil {
		_ = s.auditService.LogAction(ctx, uuid.Nil, "inbound_webhook_delivery.replayed", "inbound_webhook_delivery", id.String(), nil, nil, "", "")
	}

	return nil
}

// PublishEvent publishes an EventBus event for a processed delivery.
func (s *InboundWebhookService) PublishEvent(ctx context.Context, delivery *domain.InboundWebhookDelivery) {
	if s.eventBus == nil {
		return
	}

	// Parse payload for event
	var payload interface{}
	if len(delivery.Payload) > 0 {
		_ = json.Unmarshal(delivery.Payload, &payload)
	}

	event := &domain.InboundWebhookEvent{
		Type:       fmt.Sprintf("inbound_webhook.received.%s", delivery.Provider),
		DeliveryID: delivery.ID,
		Provider:   delivery.Provider,
		EventType:  delivery.EventType,
		Payload:    payload,
		OrgID:      delivery.OrganizationID,
		Timestamp:  time.Now(),
	}

	s.eventBus.Publish(event.ToWebhookEvent())

	s.logger.Debug(ctx, "published inbound webhook event",
		logger.String("delivery_id", delivery.ID.String()),
		logger.String("event_type", event.Type),
	)
}

// generateEndpointPath generates a URL-safe endpoint path from a name
func generateEndpointPath(name string) string {
	path := strings.ToLower(name)
	path = strings.ReplaceAll(path, " ", "-")
	suffix := uuid.New().String()[:8]
	return fmt.Sprintf("%s-%s", path, suffix)
}

// Process handles the processing of a single delivery.
// Called by InboundWebhookWorker.processLoop.
func (s *InboundWebhookService) Process(ctx context.Context, delivery *domain.InboundWebhookDelivery) error {
	// Mark as processing
	if err := s.deliveryRepo.UpdateStatus(ctx, delivery.ID, domain.DeliveryStatusProcessing, nil, nil); err != nil {
		return err
	}

	// Publish EventBus event
	s.PublishEvent(ctx, delivery)

	// Mark as completed
	now := time.Now()
	if err := s.deliveryRepo.UpdateStatus(ctx, delivery.ID, domain.DeliveryStatusCompleted, nil, &now); err != nil {
		return err
	}

	return nil
}

// HandleProcessingError handles errors during delivery processing.
// Implements exponential backoff retry logic.
func (s *InboundWebhookService) HandleProcessingError(ctx context.Context, delivery *domain.InboundWebhookDelivery, processErr error) error {
	attempts := delivery.Attempts + 1
	sanitizedErr := sanitizeErrorMessage(processErr)

	// Check if max retries exceeded
	if attempts >= s.config.RetryMax {
		// Terminal failure
		if err := s.deliveryRepo.UpdateStatus(ctx, delivery.ID, domain.DeliveryStatusFailed, &sanitizedErr, nil); err != nil {
			return err
		}

		s.logger.Error(ctx, "delivery failed after max retries",
			logger.String("delivery_id", delivery.ID.String()),
			logger.Int("attempts", attempts),
			logger.Err(processErr),
		)
		return nil
	}

	// Schedule retry with exponential backoff
	nextRetryAt := time.Now().Add(delivery.GetBackoffDuration())
	if err := s.deliveryRepo.UpdateForRetry(ctx, delivery.ID, attempts, nextRetryAt); err != nil {
		return err
	}

	s.logger.Warn(ctx, "delivery failed, scheduling retry",
		logger.String("delivery_id", delivery.ID.String()),
		logger.Int("attempts", attempts),
		logger.Time("next_retry_at", nextRetryAt),
		logger.Err(processErr),
	)

	return nil
}
