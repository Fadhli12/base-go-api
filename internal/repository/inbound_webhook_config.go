package repository

import (
	"context"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// InboundWebhookConfigRepository defines the interface for inbound webhook config data access.
type InboundWebhookConfigRepository interface {
	Create(ctx context.Context, config *domain.InboundWebhookConfig) error
	FindByPath(ctx context.Context, path string) (*domain.InboundWebhookConfig, error)
	FindByID(ctx context.Context, id uuid.UUID) (*domain.InboundWebhookConfig, error)
	List(ctx context.Context, orgID *uuid.UUID, activeOnly bool, limit, offset int) ([]*domain.InboundWebhookConfig, int64, error)
	Update(ctx context.Context, config *domain.InboundWebhookConfig) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	FindInactive(ctx context.Context) ([]*domain.InboundWebhookConfig, error)
}

// inboundWebhookConfigRepository implements InboundWebhookConfigRepository interface.
type inboundWebhookConfigRepository struct {
	db *gorm.DB
}

// NewInboundWebhookConfigRepository creates a new InboundWebhookConfigRepository instance.
func NewInboundWebhookConfigRepository(db *gorm.DB) InboundWebhookConfigRepository {
	return &inboundWebhookConfigRepository{db: db}
}

// Create inserts a new inbound webhook config into the database.
func (r *inboundWebhookConfigRepository) Create(ctx context.Context, config *domain.InboundWebhookConfig) error {
	if err := r.db.WithContext(ctx).Create(config).Error; err != nil {
		return errors.WrapInternal(err)
	}
	return nil
}

// FindByPath finds an active inbound webhook config by its endpoint path.
// Automatically filters out soft-deleted and inactive records.
func (r *inboundWebhookConfigRepository) FindByPath(ctx context.Context, path string) (*domain.InboundWebhookConfig, error) {
	var config domain.InboundWebhookConfig
	err := r.db.WithContext(ctx).
		Where("endpoint_path = ? AND active = ? AND deleted_at IS NULL", path, true).
		First(&config).Error
	if err == gorm.ErrRecordNotFound {
		return nil, errors.ErrNotFound
	}
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return &config, nil
}

// FindByID finds an inbound webhook config by its UUID.
// Automatically filters out soft-deleted records.
func (r *inboundWebhookConfigRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.InboundWebhookConfig, error) {
	var config domain.InboundWebhookConfig
	err := r.db.WithContext(ctx).
		Where("id = ? AND deleted_at IS NULL", id).
		First(&config).Error
	if err == gorm.ErrRecordNotFound {
		return nil, errors.ErrNotFound
	}
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return &config, nil
}

// List retrieves inbound webhook configs with optional org filtering and pagination.
// If orgID is nil, returns global configs (organization_id IS NULL).
func (r *inboundWebhookConfigRepository) List(ctx context.Context, orgID *uuid.UUID, activeOnly bool, limit, offset int) ([]*domain.InboundWebhookConfig, int64, error) {
	var configs []*domain.InboundWebhookConfig
	var total int64

	db := r.db.WithContext(ctx).Model(&domain.InboundWebhookConfig{})

	// Filter by deleted_at
	db = db.Where("deleted_at IS NULL")

	// Filter by organization
	if orgID == nil {
		db = db.Where("organization_id IS NULL")
	} else {
		db = db.Where("organization_id = ?", orgID)
	}

	// Filter by active status if requested
	if activeOnly {
		db = db.Where("active = ?", true)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	err := db.Order("created_at DESC").Limit(limit).Offset(offset).Find(&configs).Error
	if err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	return configs, total, nil
}

// Update updates an existing inbound webhook config.
func (r *inboundWebhookConfigRepository) Update(ctx context.Context, config *domain.InboundWebhookConfig) error {
	result := r.db.WithContext(ctx).Save(config)
	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

// SoftDelete soft-deletes an inbound webhook config by its UUID.
func (r *inboundWebhookConfigRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&domain.InboundWebhookConfig{}, "id = ?", id)
	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

// FindInactive finds all inactive inbound webhook configs (for cleanup).
func (r *inboundWebhookConfigRepository) FindInactive(ctx context.Context) ([]*domain.InboundWebhookConfig, error) {
	var configs []*domain.InboundWebhookConfig
	err := r.db.WithContext(ctx).
		Where("active = ? AND deleted_at IS NULL", false).
		Find(&configs).Error
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return configs, nil
}
