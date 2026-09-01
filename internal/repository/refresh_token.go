package repository

import (
	"context"
	"time"

	"github.com/example/go-api-base/internal/domain"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RefreshTokenRepository defines the interface for refresh token data access operations
type RefreshTokenRepository interface {
	Create(ctx context.Context, token *domain.RefreshToken) error
	// FindByHash finds a token by hash — MUST find tokens regardless of soft-delete state
	// (used in refresh token validation flow)
	FindByHash(ctx context.Context, hash string) (*domain.RefreshToken, error)
	// FindByID finds a token by ID — scoped, excludes soft-deleted tokens
	FindByID(ctx context.Context, id uuid.UUID) (*domain.RefreshToken, error)
	// FindByIDUnscoped finds a token by ID including soft-deleted (for admin/audit)
	FindByIDUnscoped(ctx context.Context, id uuid.UUID) (*domain.RefreshToken, error)
	MarkRevoked(ctx context.Context, hash string) error
	RevokeAllByUser(ctx context.Context, userID uuid.UUID) error
	// CleanupExpired soft-deletes expired refresh tokens by setting deleted_at.
	// retentionDays specifies how many days past expiration before soft-deleting.
	// Returns the count of soft-deleted records.
	CleanupExpired(ctx context.Context, retentionDays int) (int64, error)
	FindActiveByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error)
	FindActiveByUserIDPaginated(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*domain.RefreshToken, error)
	CountActiveByUserID(ctx context.Context, userID uuid.UUID) (int64, error)
	FindByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error)
	UpdateLastActive(ctx context.Context, id uuid.UUID) error
	FindByAccessTokenJTI(ctx context.Context, jti string) (*domain.RefreshToken, error)
	SoftDeleteByID(ctx context.Context, id uuid.UUID) error
	// MED-004: Token family methods for refresh token rotation detection
	// RevokeFamily revokes all tokens in a family — MUST find tokens regardless of soft-delete state
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	// FindFamilyTokens finds all tokens in a family — MUST include soft-deleted tokens
	FindFamilyTokens(ctx context.Context, familyID uuid.UUID) ([]*domain.RefreshToken, error)
	// DeleteExpired hard-deletes tokens that are both expired AND soft-deleted past retention.
	// retentionDays specifies how many days past soft-delete before hard-deletion.
	// Used by SessionReaper for final cleanup.
	DeleteExpired(ctx context.Context, retentionDays int) error
	RevokeOldestByUser(ctx context.Context, userID uuid.UUID, excludeTokenHash string) error
}

// refreshTokenRepository implements RefreshTokenRepository interface
type refreshTokenRepository struct {
	db *gorm.DB
}

// NewRefreshTokenRepository creates a new RefreshTokenRepository instance
func NewRefreshTokenRepository(db *gorm.DB) RefreshTokenRepository {
	return &refreshTokenRepository{
		db: db,
	}
}

// Create inserts a new refresh token into the database
func (r *refreshTokenRepository) Create(ctx context.Context, token *domain.RefreshToken) error {
	if err := r.db.WithContext(ctx).Create(token).Error; err != nil {
		return apperrors.WrapInternal(err)
	}
	return nil
}

// FindByHash finds a refresh token by its hash.
// Uses Unscoped() because token validation must find tokens regardless of soft-delete state.
// A soft-deleted token should still return "revoked" or "expired" rather than "not found".
func (r *refreshTokenRepository) FindByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	var token domain.RefreshToken
	if err := r.db.WithContext(ctx).Unscoped().Where("token_hash = ?", hash).First(&token).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperrors.ErrNotFound
		}
		return nil, apperrors.WrapInternal(err)
	}
	return &token, nil
}

// FindByID finds a token by ID, excluding soft-deleted tokens (for user-facing session listing).
func (r *refreshTokenRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.RefreshToken, error) {
	var token domain.RefreshToken
	if err := r.db.WithContext(ctx).First(&token, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperrors.ErrNotFound
		}
		return nil, apperrors.WrapInternal(err)
	}
	return &token, nil
}

// FindByIDUnscoped finds a token by ID including soft-deleted tokens (for admin/audit operations).
func (r *refreshTokenRepository) FindByIDUnscoped(ctx context.Context, id uuid.UUID) (*domain.RefreshToken, error) {
	var token domain.RefreshToken
	if err := r.db.WithContext(ctx).Unscoped().First(&token, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperrors.ErrNotFound
		}
		return nil, apperrors.WrapInternal(err)
	}
	return &token, nil
}

// MarkRevoked marks a refresh token as revoked
func (r *refreshTokenRepository) MarkRevoked(ctx context.Context, hash string) error {
	now := time.Now()
	result := r.db.WithContext(ctx).Model(&domain.RefreshToken{}).
		Where("token_hash = ?", hash).
		Update("revoked_at", now)
	if result.Error != nil {
		return apperrors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

// RevokeAllByUser revokes all active (non-revoked, non-expired, non-deleted) refresh tokens for a user
func (r *refreshTokenRepository) RevokeAllByUser(ctx context.Context, userID uuid.UUID) error {
	now := time.Now()
	err := r.db.WithContext(ctx).Model(&domain.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now).Error
	if err != nil {
		return apperrors.WrapInternal(err)
	}
	return nil
}

// CleanupExpired soft-deletes expired refresh tokens past the retention period by setting deleted_at.
// retentionDays specifies how many days past expiration before tokens are eligible for soft-deletion.
// Returns the count of soft-deleted records.
func (r *refreshTokenRepository) CleanupExpired(ctx context.Context, retentionDays int) (int64, error) {
	now := time.Now()
	cutoff := now.AddDate(0, 0, -retentionDays)
	result := r.db.WithContext(ctx).
		Where("expires_at < ? AND deleted_at IS NULL", cutoff).
		Delete(&domain.RefreshToken{})
	if result.Error != nil {
		return 0, apperrors.WrapInternal(result.Error)
	}
	return result.RowsAffected, nil
}

// FindActiveByUserID finds all active (non-expired, non-revoked, non-deleted) sessions for a user.
// Explicitly includes deleted_at IS NULL for clarity, though GORM soft-delete filtering also applies.
func (r *refreshTokenRepository) FindActiveByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error) {
	var tokens []*domain.RefreshToken
	now := time.Now()
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ? AND deleted_at IS NULL", userID, now).
		Find(&tokens).Error; err != nil {
		return nil, apperrors.WrapInternal(err)
	}
	return tokens, nil
}

// FindActiveByUserIDPaginated finds active sessions with pagination.
// Explicitly includes deleted_at IS NULL for clarity.
func (r *refreshTokenRepository) FindActiveByUserIDPaginated(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*domain.RefreshToken, error) {
	var tokens []*domain.RefreshToken
	now := time.Now()
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ? AND deleted_at IS NULL", userID, now).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&tokens).Error; err != nil {
		return nil, apperrors.WrapInternal(err)
	}
	return tokens, nil
}

// CountActiveByUserID counts active sessions for a user.
// Explicitly includes deleted_at IS NULL for clarity.
// Used for max session enforcement.
func (r *refreshTokenRepository) CountActiveByUserID(ctx context.Context, userID uuid.UUID) (int64, error) {
	var count int64
	now := time.Now()
	if err := r.db.WithContext(ctx).Model(&domain.RefreshToken{}).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ? AND deleted_at IS NULL", userID, now).
		Count(&count).Error; err != nil {
		return 0, apperrors.WrapInternal(err)
	}
	return count, nil
}

// FindByUserID finds all refresh tokens for a specific user, including revoked and expired.
func (r *refreshTokenRepository) FindByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error) {
	var tokens []*domain.RefreshToken
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).Find(&tokens).Error; err != nil {
		return nil, apperrors.WrapInternal(err)
	}
	return tokens, nil
}

// UpdateLastActive updates the last_active_at timestamp of a refresh token.
func (r *refreshTokenRepository) UpdateLastActive(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	result := r.db.WithContext(ctx).Model(&domain.RefreshToken{}).
		Where("id = ?", id).
		Update("last_active_at", now)
	if result.Error != nil {
		return apperrors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

// FindByAccessTokenJTI finds a refresh token by its linked access token JTI.
// Used for IsCurrent comparison in session listing.
func (r *refreshTokenRepository) FindByAccessTokenJTI(ctx context.Context, jti string) (*domain.RefreshToken, error) {
	var token domain.RefreshToken
	if err := r.db.WithContext(ctx).Where("access_token_jti = ?", jti).First(&token).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperrors.ErrNotFound
		}
		return nil, apperrors.WrapInternal(err)
	}
	return &token, nil
}

// SoftDeleteByID soft-deletes a refresh token by ID (sets deleted_at).
// Used for admin deletion of sessions.
func (r *refreshTokenRepository) SoftDeleteByID(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Delete(&domain.RefreshToken{}, "id = ?", id)
	if result.Error != nil {
		return apperrors.WrapInternal(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

// MED-004: RevokeFamily revokes all tokens in a token family (for rotation attack detection).
// Uses Unscoped() because family revocation must find tokens regardless of soft-delete state.
func (r *refreshTokenRepository) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	now := time.Now()
	err := r.db.WithContext(ctx).Unscoped().Model(&domain.RefreshToken{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		Update("revoked_at", now).Error
	if err != nil {
		return apperrors.WrapInternal(err)
	}
	return nil
}

// MED-004: FindFamilyTokens finds all tokens in a token family.
// Uses Unscoped() because family lookup must include soft-deleted tokens.
func (r *refreshTokenRepository) FindFamilyTokens(ctx context.Context, familyID uuid.UUID) ([]*domain.RefreshToken, error) {
	var tokens []*domain.RefreshToken
	if err := r.db.WithContext(ctx).Unscoped().Where("family_id = ?", familyID).Find(&tokens).Error; err != nil {
		return nil, apperrors.WrapInternal(err)
	}
	return tokens, nil
}

// DeleteExpired hard-deletes tokens that are both expired AND soft-deleted past retention.
// retentionDays specifies how many days past soft-delete before hard-deletion.
// Used by SessionReaper for final cleanup after soft-delete retention period.
func (r *refreshTokenRepository) DeleteExpired(ctx context.Context, retentionDays int) error {
	now := time.Now()
	cutoff := now.AddDate(0, 0, -retentionDays)
	if err := r.db.WithContext(ctx).Unscoped().
		Where("expires_at < ? AND deleted_at IS NOT NULL AND deleted_at < ?", now, cutoff).
		Delete(&domain.RefreshToken{}).Error; err != nil {
		return apperrors.WrapInternal(err)
	}
	return nil
}

// RevokeOldestByUser revokes the oldest active session for a user, excluding a specific token.
// Used for max session enforcement — evicts the oldest session when limit is exceeded.
func (r *refreshTokenRepository) RevokeOldestByUser(ctx context.Context, userID uuid.UUID, excludeTokenHash string) error {
	now := time.Now()

	// Find the oldest active session for this user, excluding the current session
	var oldest domain.RefreshToken
	query := r.db.WithContext(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND token_hash != ? AND expires_at > ?", userID, excludeTokenHash, now).
		Order("created_at ASC").
		First(&oldest)

	if query.Error != nil {
		if query.Error == gorm.ErrRecordNotFound {
			// No sessions to evict
			return nil
		}
		return apperrors.WrapInternal(query.Error)
	}

	// Revoke the oldest session
	return r.db.WithContext(ctx).Model(&domain.RefreshToken{}).
		Where("id = ?", oldest.ID).
		Update("revoked_at", now).Error
}
