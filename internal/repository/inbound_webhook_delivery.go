package repository

import (
	"context"
	"time"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// InboundWebhookDeliveryRepository defines the interface for inbound webhook delivery data access.
// Note: InboundWebhookDelivery records are NEVER soft-deleted - they are immutable audit records.
type InboundWebhookDeliveryRepository interface {
	Create(ctx context.Context, delivery *domain.InboundWebhookDelivery) error
	FindByID(ctx context.Context, id uuid.UUID) (*domain.InboundWebhookDelivery, error)
	FindByConfigID(ctx context.Context, configID uuid.UUID, status *string, limit, offset int) ([]*domain.InboundWebhookDelivery, int64, error)
	List(ctx context.Context, configID uuid.UUID, page, pageSize int) ([]*domain.InboundWebhookDelivery, int64, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status string, errorMsg *string, processedAt *time.Time) error
	UpdateForRetry(ctx context.Context, id uuid.UUID, attempts int, nextRetryAt time.Time) error
	FindStuck(ctx context.Context, timeout time.Duration) ([]*domain.InboundWebhookDelivery, error)
	FindOlderThan(ctx context.Context, age time.Duration) ([]*domain.InboundWebhookDelivery, error)
	DeleteHard(ctx context.Context, id uuid.UUID) error
	FindOrphanedBySoftDeletedConfig(ctx context.Context) ([]*domain.InboundWebhookDelivery, error)
	CountPending(ctx context.Context, configID uuid.UUID) (int64, error)
	FindAllPending(ctx context.Context, limit, offset int) ([]*domain.InboundWebhookDelivery, int64, error)
}

// inboundWebhookDeliveryRepository implements InboundWebhookDeliveryRepository interface.
type inboundWebhookDeliveryRepository struct {
	db *gorm.DB
}

// NewInboundWebhookDeliveryRepository creates a new InboundWebhookDeliveryRepository instance.
func NewInboundWebhookDeliveryRepository(db *gorm.DB) InboundWebhookDeliveryRepository {
	return &inboundWebhookDeliveryRepository{db: db}
}

// Create inserts a new inbound webhook delivery into the database.
func (r *inboundWebhookDeliveryRepository) Create(ctx context.Context, delivery *domain.InboundWebhookDelivery) error {
	if err := r.db.WithContext(ctx).Create(delivery).Error; err != nil {
		return errors.WrapInternal(err)
	}
	return nil
}

// FindByID finds an inbound webhook delivery by its UUID.
func (r *inboundWebhookDeliveryRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.InboundWebhookDelivery, error) {
	var delivery domain.InboundWebhookDelivery
	err := r.db.WithContext(ctx).
		Where("id = ?", id).
		First(&delivery).Error
	if err == gorm.ErrRecordNotFound {
		return nil, errors.ErrNotFound
	}
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return &delivery, nil
}

// FindByConfigID retrieves deliveries for a config with optional status filtering and pagination.
func (r *inboundWebhookDeliveryRepository) FindByConfigID(ctx context.Context, configID uuid.UUID, status *string, limit, offset int) ([]*domain.InboundWebhookDelivery, int64, error) {
	var deliveries []*domain.InboundWebhookDelivery
	var total int64

	db := r.db.WithContext(ctx).Model(&domain.InboundWebhookDelivery{}).Where("config_id = ?", configID)

	if status != nil && *status != "" {
		db = db.Where("status = ?", *status)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	err := db.Order("created_at DESC").Limit(limit).Offset(offset).Find(&deliveries).Error
	if err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	return deliveries, total, nil
}

// FindAllPending retrieves all pending deliveries across all configs, filtering by next_retry_at.
// Used by worker to find deliveries ready for processing.
func (r *inboundWebhookDeliveryRepository) FindAllPending(ctx context.Context, limit, offset int) ([]*domain.InboundWebhookDelivery, int64, error) {
	var deliveries []*domain.InboundWebhookDelivery
	var total int64

	now := time.Now()
	db := r.db.WithContext(ctx).Model(&domain.InboundWebhookDelivery{}).
		Where("status = ?", domain.DeliveryStatusPending).
		Where("next_retry_at IS NULL OR next_retry_at <= ?", now)

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	err := db.Order("created_at ASC").Limit(limit).Offset(offset).Find(&deliveries).Error
	if err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	return deliveries, total, nil
}

// List retrieves deliveries for a config with pagination.
func (r *inboundWebhookDeliveryRepository) List(ctx context.Context, configID uuid.UUID, page, pageSize int) ([]*domain.InboundWebhookDelivery, int64, error) {
	return r.FindByConfigID(ctx, configID, nil, pageSize, (page-1)*pageSize)
}

// UpdateStatus updates the status, error message, and processed timestamp of a delivery.
func (r *inboundWebhookDeliveryRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status string, errorMsg *string, processedAt *time.Time) error {
	updates := map[string]interface{}{
		"status": status,
	}
	if errorMsg != nil {
		updates["error"] = *errorMsg
	}
	if processedAt != nil {
		updates["processed_at"] = *processedAt
	}

	// Set processing_started_at when transitioning to processing state (FR-015)
	if status == domain.DeliveryStatusProcessing {
		now := time.Now()
		updates["processing_started_at"] = &now
	}

	result := r.db.WithContext(ctx).
		Model(&domain.InboundWebhookDelivery{}).
		Where("id = ?", id).
		Updates(updates)

	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

// UpdateForRetry updates attempts and next_retry_at for a delivery.
func (r *inboundWebhookDeliveryRepository) UpdateForRetry(ctx context.Context, id uuid.UUID, attempts int, nextRetryAt time.Time) error {
	result := r.db.WithContext(ctx).
		Model(&domain.InboundWebhookDelivery{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"attempts":      attempts,
			"next_retry_at": nextRetryAt,
			"status":        domain.DeliveryStatusPending,
		})

	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

// FindStuck finds deliveries stuck in processing status for longer than the timeout.
func (r *inboundWebhookDeliveryRepository) FindStuck(ctx context.Context, timeout time.Duration) ([]*domain.InboundWebhookDelivery, error) {
	var deliveries []*domain.InboundWebhookDelivery
	cutoff := time.Now().Add(-timeout)

	err := r.db.WithContext(ctx).
		Where("status = ? AND processing_started_at < ?", domain.DeliveryStatusProcessing, cutoff).
		Find(&deliveries).Error
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return deliveries, nil
}

// FindOlderThan finds deliveries older than the specified age (for retention cleanup).
func (r *inboundWebhookDeliveryRepository) FindOlderThan(ctx context.Context, age time.Duration) ([]*domain.InboundWebhookDelivery, error) {
	var deliveries []*domain.InboundWebhookDelivery
	cutoff := time.Now().Add(-age)

	err := r.db.WithContext(ctx).
		Where("created_at < ?", cutoff).
		Find(&deliveries).Error
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return deliveries, nil
}

// DeleteHard permanently deletes a delivery record (used by retention reaper).
func (r *inboundWebhookDeliveryRepository) DeleteHard(ctx context.Context, id uuid.UUID) error {
	// Use Unscoped() to bypass any soft-delete filtering (though deliveries don't have soft delete)
	result := r.db.WithContext(ctx).Unscoped().Delete(&domain.InboundWebhookDelivery{}, "id = ?", id)
	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	return nil
}

// FindOrphanedBySoftDeletedConfig finds deliveries whose config has been soft-deleted.
func (r *inboundWebhookDeliveryRepository) FindOrphanedBySoftDeletedConfig(ctx context.Context) ([]*domain.InboundWebhookDelivery, error) {
	var deliveries []*domain.InboundWebhookDelivery

	// Subquery to find configs that are soft-deleted
	subQuery := r.db.WithContext(ctx).
		Table("inbound_webhook_configs").
		Where("deleted_at IS NOT NULL").
		Select("id")

	err := r.db.WithContext(ctx).
		Where("config_id IN (?)", subQuery).
		Find(&deliveries).Error
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return deliveries, nil
}

// CountPending counts pending deliveries for a config (for WorkerHealth.QueueDepth).
func (r *inboundWebhookDeliveryRepository) CountPending(ctx context.Context, configID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&domain.InboundWebhookDelivery{}).
		Where("config_id = ? AND status = ?", configID, domain.DeliveryStatusPending).
		Count(&count).Error
	if err != nil {
		return 0, errors.WrapInternal(err)
	}
	return count, nil
}
