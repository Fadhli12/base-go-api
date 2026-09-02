package repository

import (
	"context"

	"github.com/example/go-api-base/internal/domain"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type ListBulkOperationsParams struct {
	OrganizationID *uuid.UUID
	UserID         *uuid.UUID
	Status         string
	Limit          int
	Offset         int
}

type BulkOperationRepository interface {
	Create(ctx context.Context, op *domain.BulkOperation) error
	FindByID(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) (*domain.BulkOperation, error)
	List(ctx context.Context, params ListBulkOperationsParams) ([]*domain.BulkOperation, int64, error)
	UpdateProgress(ctx context.Context, id uuid.UUID, processed, failed int, errors datatypes.JSON) error
	UpdateStatus(ctx context.Context, id uuid.UUID, status string) error
	SoftDelete(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) error
}

type bulkOperationRepository struct {
	db *gorm.DB
}

func NewBulkOperationRepository(db *gorm.DB) BulkOperationRepository {
	return &bulkOperationRepository{db: db}
}

func (r *bulkOperationRepository) Create(ctx context.Context, op *domain.BulkOperation) error {
	if err := r.db.WithContext(ctx).Create(op).Error; err != nil {
		return err
	}
	return nil
}

func (r *bulkOperationRepository) FindByID(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) (*domain.BulkOperation, error) {
	var op domain.BulkOperation
	query := r.db.WithContext(ctx).Where("id = ?", id)
	
	if orgID != nil && *orgID != uuid.Nil {
		query = query.Where("organization_id = ?", orgID)
	}

	if err := query.First(&op).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperrors.ErrNotFound
		}
		return nil, err
	}

	return &op, nil
}

func (r *bulkOperationRepository) List(ctx context.Context, params ListBulkOperationsParams) ([]*domain.BulkOperation, int64, error) {
	var ops []*domain.BulkOperation
	var total int64

	query := r.db.WithContext(ctx).Model(&domain.BulkOperation{})

	if params.OrganizationID != nil && *params.OrganizationID != uuid.Nil {
		query = query.Where("organization_id = ?", params.OrganizationID)
	}

	if params.UserID != nil && *params.UserID != uuid.Nil {
		query = query.Where("started_by = ?", params.UserID)
	}

	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if params.Limit > 0 {
		query = query.Limit(params.Limit)
	}
	if params.Offset > 0 {
		query = query.Offset(params.Offset)
	}

	if err := query.Order("created_at DESC").Find(&ops).Error; err != nil {
		return nil, 0, err
	}

	return ops, total, nil
}

func (r *bulkOperationRepository) UpdateProgress(ctx context.Context, id uuid.UUID, processed, failed int, errors datatypes.JSON) error {
	// safely append to JSONB error array in postgres:
	// errors field receives the entire array directly or we can use jsonb_cat for postgres
	// For simplicity and database agnosticism we can do:
	// "errors": gorm.Expr("errors || ?", errors) for PG JSONB append
	// However, depending on dialect, just passing the new array will overwrite.
	// We'll use the JSONB concat operator in postgres.
	res := r.db.WithContext(ctx).Model(&domain.BulkOperation{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"processed_items": gorm.Expr("processed_items + ?", processed),
			"failed_items":    gorm.Expr("failed_items + ?", failed),
			"errors":          gorm.Expr("errors || ?::jsonb", errors),
		})
	
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

func (r *bulkOperationRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	res := r.db.WithContext(ctx).Model(&domain.BulkOperation{}).
		Where("id = ?", id).
		Update("status", status)
	
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

func (r *bulkOperationRepository) SoftDelete(ctx context.Context, id uuid.UUID, orgID *uuid.UUID) error {
	query := r.db.WithContext(ctx).Where("id = ?", id)
	if orgID != nil && *orgID != uuid.Nil {
		query = query.Where("organization_id = ?", orgID)
	}

	res := query.Delete(&domain.BulkOperation{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}
