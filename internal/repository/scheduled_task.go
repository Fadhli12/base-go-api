package repository

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/pkg/errors"
)

// ScheduledTaskRepository defines data access methods for scheduled tasks.
type ScheduledTaskRepository interface {
	Create(ctx context.Context, task *domain.ScheduledTask) error
	FindByID(ctx context.Context, id uuid.UUID) (*domain.ScheduledTask, error)
	FindAllPaginated(ctx context.Context, orgID *uuid.UUID, page, pageSize int) ([]domain.ScheduledTask, int64, error)
	Update(ctx context.Context, task *domain.ScheduledTask) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	FindDueTasks(ctx context.Context, limit time.Time) ([]domain.ScheduledTask, error)
	ListDeleted(ctx context.Context, limit int, offset int) (interface{}, int64, error)
	RestoreDeleted(ctx context.Context, id uuid.UUID) error
}

type scheduledTaskRepository struct {
	db *gorm.DB
}

// NewScheduledTaskRepository creates a new repository instance.
func NewScheduledTaskRepository(db *gorm.DB) ScheduledTaskRepository {
	return &scheduledTaskRepository{db: db}
}

func (r *scheduledTaskRepository) Create(ctx context.Context, task *domain.ScheduledTask) error {
	if err := r.db.WithContext(ctx).Create(task).Error; err != nil {
		if isUniqueConstraintViolation(err) {
			return errors.NewAppError("CONFLICT", "Task with this name already exists", 409)
		}
		return err
	}
	return nil
}

func (r *scheduledTaskRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.ScheduledTask, error) {
	var task domain.ScheduledTask
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&task).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errors.ErrNotFound
		}
		return nil, err
	}
	return &task, nil
}

func (r *scheduledTaskRepository) FindAllPaginated(ctx context.Context, orgID *uuid.UUID, page, pageSize int) ([]domain.ScheduledTask, int64, error) {
	var tasks []domain.ScheduledTask
	var total int64

	query := r.db.WithContext(ctx).Model(&domain.ScheduledTask{})
	if orgID != nil {
		query = query.Where("organization_id = ?", orgID)
	} else {
		query = query.Where("organization_id IS NULL")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	if err := query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&tasks).Error; err != nil {
		return nil, 0, err
	}

	return tasks, total, nil
}

func (r *scheduledTaskRepository) Update(ctx context.Context, task *domain.ScheduledTask) error {
	if err := r.db.WithContext(ctx).Save(task).Error; err != nil {
		if isUniqueConstraintViolation(err) {
			return errors.NewAppError("CONFLICT", "Task with this name already exists", 409)
		}
		return err
	}
	return nil
}

func (r *scheduledTaskRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&domain.ScheduledTask{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

func (r *scheduledTaskRepository) FindDueTasks(ctx context.Context, limit time.Time) ([]domain.ScheduledTask, error) {
	var tasks []domain.ScheduledTask
	err := r.db.WithContext(ctx).
		Where("is_active = ?", true).
		Where("next_run_at <= ?", limit).
		Order("next_run_at ASC").
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

func isUniqueConstraintViolation(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "duplicate key") ||
		strings.Contains(errStr, "unique constraint") ||
		strings.Contains(errStr, "23505")
}

// ListDeleted retrieves softly deleted scheduled tasks
func (r *scheduledTaskRepository) ListDeleted(ctx context.Context, limit int, offset int) (interface{}, int64, error) {
	var tasks []domain.ScheduledTask
	var total int64

	query := r.db.WithContext(ctx).Unscoped().Where("deleted_at IS NOT NULL")

	if err := query.Model(&domain.ScheduledTask{}).Count(&total).Error; err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	if err := query.Limit(limit).Offset(offset).Find(&tasks).Error; err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	return tasks, total, nil
}

// RestoreDeleted restores a softly deleted scheduled task
func (r *scheduledTaskRepository) RestoreDeleted(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Unscoped().Model(&domain.ScheduledTask{}).Where("id = ?", id).UpdateColumn("deleted_at", gorm.Expr("NULL"))
	if result.Error != nil {
		if isUniqueConstraintViolation(result.Error) {
			return errors.WrapConflict(result.Error, "Task with this name already exists")
		}
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}


