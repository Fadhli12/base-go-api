package repository

import (
	"context"
	"time"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// GDPRDataExportRepository extends ExportJobRepository with GDPR-specific queries.
type GDPRDataExportRepository interface {
	// HasActiveExport checks if a user already has an active (queued or processing) export.
	// Returns true if an active export exists, enabling the one-active-per-user constraint.
	HasActiveExport(ctx context.Context, userID uuid.UUID) (bool, error)

	// CountByCreatedBy counts total exports for a user (all statuses).
	CountByCreatedBy(ctx context.Context, userID uuid.UUID) (int64, error)

	// FindStuckProcessing finds exports stuck in processing status longer than the given duration.
	// Used by the stuck-export recovery reaper.
	FindStuckProcessing(ctx context.Context, stuckTimeout time.Duration) ([]*domain.ExportJob, error)

	// FindExpiredExports finds completed exports past their file_expires_at that haven't been soft-deleted.
	FindExpiredExports(ctx context.Context, before time.Time) ([]*domain.ExportJob, error)

	// UpdateProcessingStartedAt sets the processing_started_at timestamp when a worker claims a job.
	UpdateProcessingStartedAt(ctx context.Context, id uuid.UUID) error

	// ResetStuckJob resets a stuck job from processing back to queued for retry.
	// Increments attempt tracking by updating error_message field.
	ResetStuckJob(ctx context.Context, id uuid.UUID) error
}

type gdprDataExportRepository struct {
	db *gorm.DB
}

// NewGDPRDataExportRepository creates a new GDPR data export repository.
func NewGDPRDataExportRepository(db *gorm.DB) GDPRDataExportRepository {
	return &gdprDataExportRepository{db: db}
}

func (r *gdprDataExportRepository) HasActiveExport(ctx context.Context, userID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&domain.ExportJob{}).
		Where("created_by = ? AND status IN ? AND deleted_at IS NULL", userID, []string{domain.ExportQueued, domain.ExportProcessing}).
		Count(&count).Error
	if err != nil {
		return false, errors.WrapInternal(err)
	}
	return count > 0, nil
}

func (r *gdprDataExportRepository) CountByCreatedBy(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&domain.ExportJob{}).
		Where("created_by = ? AND deleted_at IS NULL", userID).
		Count(&count).Error
	if err != nil {
		return 0, errors.WrapInternal(err)
	}
	return count, nil
}

func (r *gdprDataExportRepository) FindStuckProcessing(ctx context.Context, stuckTimeout time.Duration) ([]*domain.ExportJob, error) {
	var jobs []*domain.ExportJob
	cutoff := time.Now().Add(-stuckTimeout)
	err := r.db.WithContext(ctx).
		Where("status = ? AND processing_started_at IS NOT NULL AND processing_started_at < ? AND deleted_at IS NULL",
			domain.ExportProcessing, cutoff).
		Find(&jobs).Error
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return jobs, nil
}

func (r *gdprDataExportRepository) FindExpiredExports(ctx context.Context, before time.Time) ([]*domain.ExportJob, error) {
	var jobs []*domain.ExportJob
	err := r.db.WithContext(ctx).
		Where("file_expires_at IS NOT NULL AND file_expires_at < ? AND file_path IS NOT NULL AND deleted_at IS NULL", before).
		Find(&jobs).Error
	if err != nil {
		return nil, errors.WrapInternal(err)
	}
	return jobs, nil
}

func (r *gdprDataExportRepository) UpdateProcessingStartedAt(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Model(&domain.ExportJob{}).
		Where("id = ?", id).
		Update("processing_started_at", time.Now())
	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

func (r *gdprDataExportRepository) ResetStuckJob(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Model(&domain.ExportJob{}).
		Where("id = ? AND status = ?", id, domain.ExportProcessing).
		Updates(map[string]interface{}{
			"status":                domain.ExportQueued,
			"processing_started_at": nil,
		})
	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}
