package repository

import (
	"context"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"strings"
)

// UserRepository defines the interface for user data access operations
type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	FindAll(ctx context.Context) ([]domain.User, error)
	Update(ctx context.Context, user *domain.User) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	ListDeleted(ctx context.Context, limit int, offset int) (interface{}, int64, error)
	RestoreDeleted(ctx context.Context, id uuid.UUID) error
}

// userRepository implements UserRepository interface
type userRepository struct {
	db *gorm.DB
}

// NewUserRepository creates a new UserRepository instance
func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{
		db: db,
	}
}

// Create inserts a new user into the database
func (r *userRepository) Create(ctx context.Context, user *domain.User) error {
	if err := r.db.WithContext(ctx).Create(user).Error; err != nil {
		return errors.WrapInternal(err)
	}
	return nil
}

// FindByEmail finds a user by their email address
func (r *userRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	var user domain.User
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errors.ErrNotFound
		}
		return nil, errors.WrapInternal(err)
	}
	return &user, nil
}

// FindByID finds a user by their UUID
func (r *userRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var user domain.User
	if err := r.db.WithContext(ctx).First(&user, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errors.ErrNotFound
		}
		return nil, errors.WrapInternal(err)
	}
	return &user, nil
}

// FindAll retrieves all users from the database
func (r *userRepository) FindAll(ctx context.Context) ([]domain.User, error) {
	var users []domain.User
	if err := r.db.WithContext(ctx).Where("deleted_at IS NULL").Find(&users).Error; err != nil {
		return nil, errors.WrapInternal(err)
	}
	return users, nil
}

// Update updates an existing user in the database
func (r *userRepository) Update(ctx context.Context, user *domain.User) error {
	if err := r.db.WithContext(ctx).Save(user).Error; err != nil {
		return errors.WrapInternal(err)
	}
	return nil
}

// SoftDelete performs a soft delete on a user by their ID
func (r *userRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&domain.User{}, "id = ?", id)
	if result.Error != nil {
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

// ListDeleted retrieves softly deleted users
func (r *userRepository) ListDeleted(ctx context.Context, limit int, offset int) (interface{}, int64, error) {
	var users []domain.User
	var total int64

	query := r.db.WithContext(ctx).Unscoped().Where("deleted_at IS NOT NULL")

	if err := query.Model(&domain.User{}).Count(&total).Error; err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	if err := query.Limit(limit).Offset(offset).Find(&users).Error; err != nil {
		return nil, 0, errors.WrapInternal(err)
	}

	return users, total, nil
}

// RestoreDeleted restores a softly deleted user
func (r *userRepository) RestoreDeleted(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Unscoped().Model(&domain.User{}).Where("id = ?", id).UpdateColumn("deleted_at", gorm.Expr("NULL"))
	if result.Error != nil {
		if result.Error == gorm.ErrDuplicatedKey || strings.Contains(result.Error.Error(), "duplicate key value") || strings.Contains(result.Error.Error(), "23505") {
			return errors.WrapConflict(result.Error, "User email is already taken")
		}
		return errors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.ErrNotFound
	}
	return nil
}

