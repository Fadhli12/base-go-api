package repository

import (
	"context"

	"github.com/example/go-api-base/internal/domain"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RateLimitPlanRepository defines the interface for rate limit plan data access operations.
// RateLimitPlan supports soft delete via gorm.DeletedAt.
type RateLimitPlanRepository interface {
	Create(ctx context.Context, plan *domain.RateLimitPlan) error
	FindByID(ctx context.Context, id uuid.UUID) (*domain.RateLimitPlan, error)
	FindByName(ctx context.Context, name string) (*domain.RateLimitPlan, error)
	List(ctx context.Context, limit, offset int) ([]*domain.RateLimitPlan, int64, error)
	Update(ctx context.Context, plan *domain.RateLimitPlan) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
}

// rateLimitPlanRepository implements RateLimitPlanRepository interface.
type rateLimitPlanRepository struct {
	db *gorm.DB
}

// NewRateLimitPlanRepository creates a new RateLimitPlanRepository instance.
func NewRateLimitPlanRepository(db *gorm.DB) RateLimitPlanRepository {
	return &rateLimitPlanRepository{db: db}
}

// Create inserts a new rate limit plan into the database.
func (r *rateLimitPlanRepository) Create(ctx context.Context, plan *domain.RateLimitPlan) error {
	if err := r.db.WithContext(ctx).Create(plan).Error; err != nil {
		return apperrors.WrapInternal(err)
	}
	return nil
}

// FindByID finds a rate limit plan by its UUID.
// Automatically filters out soft-deleted records.
func (r *rateLimitPlanRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.RateLimitPlan, error) {
	var plan domain.RateLimitPlan
	err := r.db.WithContext(ctx).
		Where("id = ?", id).
		First(&plan).Error
	if err == gorm.ErrRecordNotFound {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, apperrors.WrapInternal(err)
	}
	return &plan, nil
}

// FindByName finds a rate limit plan by its name.
// Automatically filters out soft-deleted records via gorm.DeletedAt.
func (r *rateLimitPlanRepository) FindByName(ctx context.Context, name string) (*domain.RateLimitPlan, error) {
	var plan domain.RateLimitPlan
	err := r.db.WithContext(ctx).
		Where("name = ?", name).
		First(&plan).Error
	if err == gorm.ErrRecordNotFound {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, apperrors.WrapInternal(err)
	}
	return &plan, nil
}

// List retrieves rate limit plans with pagination.
// Returns plans ordered by name and the total count.
func (r *rateLimitPlanRepository) List(ctx context.Context, limit, offset int) ([]*domain.RateLimitPlan, int64, error) {
	var plans []*domain.RateLimitPlan
	var total int64

	db := r.db.WithContext(ctx).Model(&domain.RateLimitPlan{})

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, apperrors.WrapInternal(err)
	}

	err := db.Order("name ASC").Limit(limit).Offset(offset).Find(&plans).Error
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err)
	}

	return plans, total, nil
}

// Update updates an existing rate limit plan in the database.
func (r *rateLimitPlanRepository) Update(ctx context.Context, plan *domain.RateLimitPlan) error {
	result := r.db.WithContext(ctx).Save(plan)
	if result.Error != nil {
		return apperrors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

// SoftDelete performs a soft delete on a rate limit plan by its ID.
func (r *rateLimitPlanRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&domain.RateLimitPlan{}, "id = ?", id)
	if result.Error != nil {
		return apperrors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}
