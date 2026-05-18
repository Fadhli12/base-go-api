package service

import (
	"context"
	"log/slog"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/repository"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
)

// SessionService handles session management operations.
// Sessions are modeled as refresh tokens with device metadata.
type SessionService struct {
	tokenRepo    repository.RefreshTokenRepository
	auditService *AuditService
	enforcer     *permission.Enforcer
	logger       *slog.Logger
	config       config.SessionConfig
	eventBus     *domain.EventBus
}

// NewSessionService creates a new SessionService instance.
func NewSessionService(
	tokenRepo repository.RefreshTokenRepository,
	auditService *AuditService,
	enforcer *permission.Enforcer,
	logger *slog.Logger,
	config config.SessionConfig,
	eventBus *domain.EventBus,
) *SessionService {
	return &SessionService{
		tokenRepo:    tokenRepo,
		auditService:  auditService,
		enforcer:      enforcer,
		logger:        logger,
		config:        config,
		eventBus:      eventBus,
	}
}

// ListSessions returns all active sessions for a user.
func (s *SessionService) ListSessions(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error) {
	tokens, err := s.tokenRepo.FindActiveByUserID(ctx, userID)
	if err != nil {
		return nil, apperrors.WrapInternal(err)
	}
	return tokens, nil
}

// ListSessionsPaginated returns paginated active sessions for a user.
func (s *SessionService) ListSessionsPaginated(ctx context.Context, userID uuid.UUID, page, pageSize int) ([]*domain.RefreshToken, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = s.config.DefaultPageSize
	}
	if pageSize > s.config.MaxPageSize {
		pageSize = s.config.MaxPageSize
	}

	offset := (page - 1) * pageSize

	tokens, err := s.tokenRepo.FindActiveByUserIDPaginated(ctx, userID, pageSize, offset)
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err)
	}

	count, err := s.tokenRepo.CountActiveByUserID(ctx, userID)
	if err != nil {
		return nil, 0, apperrors.WrapInternal(err)
	}

	return tokens, count, nil
}

// RevokeSession revokes a specific session by ID.
// Returns an error if the session doesn't belong to the user or is the current session.
func (s *SessionService) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID, currentJTI string) error {
	token, err := s.tokenRepo.FindByID(ctx, sessionID)
	if err != nil {
		return apperrors.ErrNotFound
	}

	// Verify ownership
	if token.UserID != userID {
		return apperrors.NewAppError("FORBIDDEN", "Session does not belong to user", 403)
	}

	// Prevent revoking current session
	if token.AccessTokenJTI == currentJTI {
		return apperrors.NewAppError("BAD_REQUEST", "Cannot revoke current session. Use logout instead.", 400)
	}

	// Check if already revoked
	if token.IsRevoked() {
		return apperrors.ErrNotFound
	}

	// Revoke the token
	if err := s.tokenRepo.MarkRevoked(ctx, token.TokenHash); err != nil {
		return apperrors.WrapInternal(err)
	}

	// Emit event
	s.emitSessionRevokedEvent(userID, sessionID)

	// Audit log
	s.logAudit(ctx, userID, "session.revoke", "session", sessionID.String())

	s.logger.Info("session revoked",
		slog.String("user_id", userID.String()),
		slog.String("session_id", sessionID.String()),
	)

	return nil
}

// RevokeAllOtherSessions revokes all sessions for a user except the current one.
// If currentJTI is empty, revokes ALL sessions (use uuid.Nil from handler when JTI unavailable).
// Returns the number of sessions revoked.
func (s *SessionService) RevokeAllOtherSessions(ctx context.Context, userID uuid.UUID, currentJTI string) (int, error) {
	tokens, err := s.tokenRepo.FindActiveByUserID(ctx, userID)
	if err != nil {
		return 0, apperrors.WrapInternal(err)
	}

	revokedCount := 0
	for _, token := range tokens {
		// Skip current session — compare by AccessTokenJTI or by empty JTI meaning "revoke all"
		if currentJTI != "" && token.AccessTokenJTI == currentJTI {
			continue
		}

		if err := s.tokenRepo.MarkRevoked(ctx, token.TokenHash); err != nil {
			s.logger.Error("failed to revoke session",
				slog.String("session_id", token.ID.String()),
				slog.String("error", err.Error()),
			)
			continue
		}
		revokedCount++

		s.emitSessionRevokedEvent(userID, token.ID)
	}

	// Audit log
	s.logAudit(ctx, userID, "session.revoke_all", "session", userID.String())

	s.logger.Info("revoked all other sessions",
		slog.String("user_id", userID.String()),
		slog.Int("revoked_count", revokedCount),
	)

	return revokedCount, nil
}

// AdminRevokeAllSessions revokes ALL sessions for a target user (admin operation).
func (s *SessionService) AdminRevokeAllSessions(ctx context.Context, adminID, targetUserID uuid.UUID) (int, error) {
	tokens, err := s.tokenRepo.FindActiveByUserID(ctx, targetUserID)
	if err != nil {
		return 0, apperrors.WrapInternal(err)
	}

	revokedCount := 0
	for _, token := range tokens {
		if err := s.tokenRepo.MarkRevoked(ctx, token.TokenHash); err != nil {
			s.logger.Error("failed to revoke session",
				slog.String("session_id", token.ID.String()),
				slog.String("error", err.Error()),
			)
			continue
		}
		revokedCount++

		s.emitSessionRevokedEvent(targetUserID, token.ID)
	}

	// Audit log
	s.logAudit(ctx, adminID, "session.admin_revoke_all", "session", targetUserID.String())

	s.logger.Info("admin revoked all sessions for user",
		slog.String("admin_id", adminID.String()),
		slog.String("target_user_id", targetUserID.String()),
		slog.Int("revoked_count", revokedCount),
	)

	return revokedCount, nil
}

// EnforceMaxSessions checks if the user has reached the session limit and evicts the oldest if needed.
func (s *SessionService) EnforceMaxSessions(ctx context.Context, userID uuid.UUID, currentTokenHash string) error {
	maxSessions := s.config.MaxSessions
	if maxSessions <= 0 {
		maxSessions = 10
	}

	count, err := s.tokenRepo.CountActiveByUserID(ctx, userID)
	if err != nil {
		return apperrors.WrapInternal(err)
	}

	if int(count) >= maxSessions {
		if err := s.tokenRepo.RevokeOldestByUser(ctx, userID, currentTokenHash); err != nil {
			s.logger.Error("failed to evict oldest session",
				slog.String("user_id", userID.String()),
				slog.String("error", err.Error()),
			)
			// Fail-open: don't block new session creation
		} else {
			s.logger.Info("evicted oldest session to enforce max limit",
				slog.String("user_id", userID.String()),
				slog.Int64("active_count", count),
				slog.Int("max_sessions", maxSessions),
			)
		}
	}

	return nil
}

// UpdateSessionActivity updates the last_active_at timestamp for a session.
func (s *SessionService) UpdateSessionActivity(ctx context.Context, tokenID uuid.UUID) error {
	return s.tokenRepo.UpdateLastActive(ctx, tokenID)
}

// SetEventBus allows setting the EventBus after construction.
func (s *SessionService) SetEventBus(eventBus *domain.EventBus) {
	s.eventBus = eventBus
}

// SubscribeToEventBus subscribes the service to EventBus events.
func (s *SessionService) SubscribeToEventBus(eventBus *domain.EventBus) {
	// Session service currently emits events only — no inbound subscriptions needed
}

// EmitSessionCreated publishes a session created event to the EventBus.
// Called from the auth handler after a successful login to notify downstream systems.
func (s *SessionService) EmitSessionCreated(ctx context.Context, userID uuid.UUID) {
	s.emitSessionCreatedEvent(userID, uuid.Nil)
}

// emitSessionCreatedEvent publishes a session created event to the EventBus.
func (s *SessionService) emitSessionCreatedEvent(userID, sessionID uuid.UUID) {
	if s.eventBus == nil {
		return
	}
	s.eventBus.Publish(domain.WebhookEvent{
		Type:    domain.EventSessionCreated,
		Payload: domain.SessionEvent{UserID: userID, SessionID: sessionID},
	})
}

// emitSessionRevokedEvent publishes a session revoked event to the EventBus.
func (s *SessionService) emitSessionRevokedEvent(userID, sessionID uuid.UUID) {
	if s.eventBus == nil {
		return
	}
	s.eventBus.Publish(domain.WebhookEvent{
		Type:    domain.EventSessionRevoked,
		Payload: domain.SessionEvent{UserID: userID, SessionID: sessionID},
	})
}

// logAudit queues an audit log entry asynchronously.
func (s *SessionService) logAudit(ctx context.Context, actorID uuid.UUID, action, resource, resourceID string) {
	if s.auditService == nil {
		return
	}
	if err := s.auditService.LogAction(ctx, actorID, action, resource, resourceID, nil, nil, "", ""); err != nil {
		s.logger.Error("failed to log audit action",
			slog.String("error", err.Error()),
			slog.String("action", action),
		)
	}
}