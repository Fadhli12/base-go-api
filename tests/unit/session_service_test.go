package unit

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/service"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type MockRefreshTokenRepositorySession struct {
	mock.Mock
}

func (m *MockRefreshTokenRepositorySession) Create(ctx context.Context, token *domain.RefreshToken) error {
	args := m.Called(ctx, token)
	return args.Error(0)
}

func (m *MockRefreshTokenRepositorySession) FindByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	args := m.Called(ctx, hash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) FindByID(ctx context.Context, id uuid.UUID) (*domain.RefreshToken, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) FindByIDUnscoped(ctx context.Context, id uuid.UUID) (*domain.RefreshToken, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) MarkRevoked(ctx context.Context, hash string) error {
	args := m.Called(ctx, hash)
	return args.Error(0)
}

func (m *MockRefreshTokenRepositorySession) RevokeAllByUser(ctx context.Context, userID uuid.UUID) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

func (m *MockRefreshTokenRepositorySession) CleanupExpired(ctx context.Context, retentionDays int) (int64, error) {
	args := m.Called(ctx, retentionDays)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) FindActiveByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) FindActiveByUserIDPaginated(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*domain.RefreshToken, error) {
	args := m.Called(ctx, userID, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) CountActiveByUserID(ctx context.Context, userID uuid.UUID) (int64, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) FindByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) UpdateLastActive(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockRefreshTokenRepositorySession) FindByAccessTokenJTI(ctx context.Context, jti string) (*domain.RefreshToken, error) {
	args := m.Called(ctx, jti)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) SoftDeleteByID(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockRefreshTokenRepositorySession) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	args := m.Called(ctx, familyID)
	return args.Error(0)
}

func (m *MockRefreshTokenRepositorySession) FindFamilyTokens(ctx context.Context, familyID uuid.UUID) ([]*domain.RefreshToken, error) {
	args := m.Called(ctx, familyID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*domain.RefreshToken), args.Error(1)
}

func (m *MockRefreshTokenRepositorySession) DeleteExpired(ctx context.Context, retentionDays int) error {
	args := m.Called(ctx, retentionDays)
	return args.Error(0)
}

func (m *MockRefreshTokenRepositorySession) RevokeOldestByUser(ctx context.Context, userID uuid.UUID, excludeTokenHash string) error {
	args := m.Called(ctx, userID, excludeTokenHash)
	return args.Error(0)
}

type MockAuditLogForSession struct {
	mock.Mock
}

func (m *MockAuditLogForSession) Create(ctx context.Context, auditLog *domain.AuditLog) error {
	args := m.Called(ctx, auditLog)
	return args.Error(0)
}

func (m *MockAuditLogForSession) FindByActorID(ctx context.Context, actorID uuid.UUID, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, actorID, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

func (m *MockAuditLogForSession) FindByResource(ctx context.Context, resource, resourceID string, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, resource, resourceID, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

func (m *MockAuditLogForSession) FindAll(ctx context.Context, limit, offset int) ([]domain.AuditLog, error) {
	args := m.Called(ctx, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.AuditLog), args.Error(1)
}

func newTestSessionConfig() config.SessionConfig {
	return config.SessionConfig{
		MaxSessions:     10,
		ReaperInterval:  60 * time.Minute,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
}

func newTestSessionService(
	repo *MockRefreshTokenRepositorySession,
	enforcer *permission.Enforcer,
	auditRepo *MockAuditLogForSession,
	cfg config.SessionConfig,
	eventBus *domain.EventBus,
) *service.SessionService {
	auditSvc := service.NewAuditService(auditRepo, service.AuditServiceConfig{BufferSize: 10})
	logger := slog.Default()
	return service.NewSessionService(repo, auditSvc, enforcer, logger, cfg, eventBus)
}

func makeRefreshToken(userID uuid.UUID, tokenHash string, accessTokenJTI string) *domain.RefreshToken {
	now := time.Now()
	return &domain.RefreshToken{
		ID:             uuid.New(),
		UserID:         userID,
		TokenHash:      tokenHash,
		FamilyID:       uuid.New(),
		AccessTokenJTI: accessTokenJTI,
		ExpiresAt:      now.Add(24 * time.Hour),
		CreatedAt:      now,
		UserAgent:      "Test/1.0",
		IPAddress:      "127.0.0.1",
		Browser:        "Chrome",
		OS:             "Linux",
	}
}

func makeRevokedRefreshToken(userID uuid.UUID, tokenHash string, accessTokenJTI string) *domain.RefreshToken {
	token := makeRefreshToken(userID, tokenHash, accessTokenJTI)
	now := time.Now()
	token.RevokedAt = &now
	return token
}

func newTestSessionEnforcer(t *testing.T) *permission.Enforcer {
	t.Helper()
	enforcer, err := permission.NewTestEnforcer()
	require.NoError(t, err)
	return enforcer
}

func grantSessionPermission(t *testing.T, enforcer *permission.Enforcer, userID uuid.UUID, action string) {
	t.Helper()
	require.NoError(t, enforcer.AddPolicy("admin", "default", "session", action))
	require.NoError(t, enforcer.AddRoleForUser(userID.String(), "admin", "default"))
}

func TestNewSessionService(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)

	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	require.NotNil(t, svc)
}

func TestSessionService_ListSessions_Success(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	token1 := makeRefreshToken(userID, "hash1", "jti1")
	token2 := makeRefreshToken(userID, "hash2", "jti2")
	tokens := []*domain.RefreshToken{token1, token2}

	repo.On("FindActiveByUserID", mock.Anything, userID).Return(tokens, nil)

	result, err := svc.ListSessions(context.Background(), userID)

	require.NoError(t, err)
	assert.Len(t, result, 2)
	assert.Equal(t, token1.ID, result[0].ID)
	assert.Equal(t, token2.ID, result[1].ID)
	repo.AssertExpectations(t)
}

func TestSessionService_ListSessions_Empty(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("FindActiveByUserID", mock.Anything, userID).Return([]*domain.RefreshToken{}, nil)

	result, err := svc.ListSessions(context.Background(), userID)

	require.NoError(t, err)
	assert.Len(t, result, 0)
	repo.AssertExpectations(t)
}

func TestSessionService_ListSessions_RepositoryError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	dbErr := errors.New("database connection failed")

	repo.On("FindActiveByUserID", mock.Anything, userID).Return(nil, dbErr)

	result, err := svc.ListSessions(context.Background(), userID)

	assert.Nil(t, result)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
	repo.AssertExpectations(t)
}

func TestSessionService_ListSessionsPaginated_Success(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	token1 := makeRefreshToken(userID, "hash1", "jti1")
	tokens := []*domain.RefreshToken{token1}

	repo.On("FindActiveByUserIDPaginated", mock.Anything, userID, 20, 0).Return(tokens, nil)
	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(1), nil)

	result, count, err := svc.ListSessionsPaginated(context.Background(), userID, 1, 20)

	require.NoError(t, err)
	assert.Len(t, result, 1)
	assert.Equal(t, int64(1), count)
	repo.AssertExpectations(t)
}

func TestSessionService_ListSessionsPaginated_DefaultPaging(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("FindActiveByUserIDPaginated", mock.Anything, userID, 20, 0).Return([]*domain.RefreshToken{}, nil)
	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(0), nil)

	result, count, err := svc.ListSessionsPaginated(context.Background(), userID, 0, 0)

	require.NoError(t, err)
	assert.Len(t, result, 0)
	assert.Equal(t, int64(0), count)
	repo.AssertCalled(t, "FindActiveByUserIDPaginated", mock.Anything, userID, 20, 0)
	repo.AssertExpectations(t)
}

func TestSessionService_ListSessionsPaginated_MaxPageSize(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("FindActiveByUserIDPaginated", mock.Anything, userID, 100, 0).Return([]*domain.RefreshToken{}, nil)
	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(0), nil)

	result, _, err := svc.ListSessionsPaginated(context.Background(), userID, 1, 200)

	require.NoError(t, err)
	assert.Len(t, result, 0)
	repo.AssertCalled(t, "FindActiveByUserIDPaginated", mock.Anything, userID, 100, 0)
	repo.AssertExpectations(t)
}

func TestSessionService_ListSessionsPaginated_RepoError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	dbErr := errors.New("database error")

	repo.On("FindActiveByUserIDPaginated", mock.Anything, userID, 20, 0).Return(nil, dbErr)

	result, count, err := svc.ListSessionsPaginated(context.Background(), userID, 1, 20)

	assert.Nil(t, result)
	assert.Equal(t, int64(0), count)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
	repo.AssertExpectations(t)
}

func TestSessionService_RevokeSession_Success(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	sessionID := uuid.New()
	token := makeRefreshToken(userID, "hash1", "jti-other")
	token.ID = sessionID

	repo.On("FindByID", mock.Anything, sessionID).Return(token, nil)
	repo.On("MarkRevoked", mock.Anything, "hash1").Return(nil)
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	err := svc.RevokeSession(context.Background(), userID, sessionID, "current-jti")

	require.NoError(t, err)
	repo.AssertExpectations(t)
}

func TestSessionService_RevokeSession_NotFound(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	sessionID := uuid.New()

	repo.On("FindByID", mock.Anything, sessionID).Return(nil, apperrors.ErrNotFound)

	err := svc.RevokeSession(context.Background(), userID, sessionID, "current-jti")

	require.Error(t, err)
	assert.True(t, errors.Is(err, apperrors.ErrNotFound))
	repo.AssertExpectations(t)
}

func TestSessionService_RevokeSession_WrongUser(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	otherUserID := uuid.New()
	sessionID := uuid.New()
	token := makeRefreshToken(otherUserID, "hash1", "jti-other")
	token.ID = sessionID

	repo.On("FindByID", mock.Anything, sessionID).Return(token, nil)

	err := svc.RevokeSession(context.Background(), userID, sessionID, "current-jti")

	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 403, appErr.HTTPStatus)
	assert.Equal(t, "FORBIDDEN", appErr.Code)
}

func TestSessionService_RevokeSession_CurrentSession(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	sessionID := uuid.New()
	token := makeRefreshToken(userID, "hash1", "my-current-jti")
	token.ID = sessionID

	repo.On("FindByID", mock.Anything, sessionID).Return(token, nil)

	err := svc.RevokeSession(context.Background(), userID, sessionID, "my-current-jti")

	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 400, appErr.HTTPStatus)
	assert.Equal(t, "BAD_REQUEST", appErr.Code)
}

func TestSessionService_RevokeSession_AlreadyRevoked(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	sessionID := uuid.New()
	token := makeRevokedRefreshToken(userID, "hash1", "other-jti")
	token.ID = sessionID

	repo.On("FindByID", mock.Anything, sessionID).Return(token, nil)

	err := svc.RevokeSession(context.Background(), userID, sessionID, "current-jti")

	require.Error(t, err)
	assert.True(t, errors.Is(err, apperrors.ErrNotFound))
}

func TestSessionService_RevokeSession_MarkRevokedError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	sessionID := uuid.New()
	token := makeRefreshToken(userID, "hash1", "other-jti")
	token.ID = sessionID
	dbErr := errors.New("database error")

	repo.On("FindByID", mock.Anything, sessionID).Return(token, nil)
	repo.On("MarkRevoked", mock.Anything, "hash1").Return(dbErr)

	err := svc.RevokeSession(context.Background(), userID, sessionID, "current-jti")

	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

func TestSessionService_RevokeAllOtherSessions_Success(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	currentJTI := "current-jti"
	token1 := makeRefreshToken(userID, "hash1", currentJTI)
	token2 := makeRefreshToken(userID, "hash2", "other-jti")
	token3 := makeRefreshToken(userID, "hash3", "another-jti")

	repo.On("FindActiveByUserID", mock.Anything, userID).Return([]*domain.RefreshToken{token1, token2, token3}, nil)
	repo.On("MarkRevoked", mock.Anything, "hash2").Return(nil)
	repo.On("MarkRevoked", mock.Anything, "hash3").Return(nil)
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	count, err := svc.RevokeAllOtherSessions(context.Background(), userID, currentJTI)

	require.NoError(t, err)
	assert.Equal(t, 2, count)
	repo.AssertExpectations(t)
}

func TestSessionService_RevokeAllOtherSessions_SkipsCurrent(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	currentJTI := "current-jti"
	token1 := makeRefreshToken(userID, "hash1", currentJTI)

	repo.On("FindActiveByUserID", mock.Anything, userID).Return([]*domain.RefreshToken{token1}, nil)
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	count, err := svc.RevokeAllOtherSessions(context.Background(), userID, currentJTI)

	require.NoError(t, err)
	assert.Equal(t, 0, count)
	repo.AssertNotCalled(t, "MarkRevoked")
}

func TestSessionService_RevokeAllOtherSessions_RepoError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	dbErr := errors.New("database error")

	repo.On("FindActiveByUserID", mock.Anything, userID).Return(nil, dbErr)

	count, err := svc.RevokeAllOtherSessions(context.Background(), userID, "current-jti")

	assert.Equal(t, 0, count)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

func TestSessionService_RevokeAllOtherSessions_PartialFailure(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	token1 := makeRefreshToken(userID, "hash1", "jti1")
	token2 := makeRefreshToken(userID, "hash2", "jti2")
	token3 := makeRefreshToken(userID, "hash3", "jti3")

	repo.On("FindActiveByUserID", mock.Anything, userID).Return([]*domain.RefreshToken{token1, token2, token3}, nil)
	repo.On("MarkRevoked", mock.Anything, "hash1").Return(nil)
	repo.On("MarkRevoked", mock.Anything, "hash2").Return(errors.New("db error"))
	repo.On("MarkRevoked", mock.Anything, "hash3").Return(nil)
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	count, err := svc.RevokeAllOtherSessions(context.Background(), userID, "current-jti")

	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

func TestSessionService_AdminRevokeAllSessions_Success(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	adminID := uuid.New()
	targetUserID := uuid.New()
	token1 := makeRefreshToken(targetUserID, "hash1", "jti1")
	token2 := makeRefreshToken(targetUserID, "hash2", "jti2")

	repo.On("FindActiveByUserID", mock.Anything, targetUserID).Return([]*domain.RefreshToken{token1, token2}, nil)
	repo.On("MarkRevoked", mock.Anything, "hash1").Return(nil)
	repo.On("MarkRevoked", mock.Anything, "hash2").Return(nil)
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	count, err := svc.AdminRevokeAllSessions(context.Background(), adminID, targetUserID)

	require.NoError(t, err)
	assert.Equal(t, 2, count)
	repo.AssertExpectations(t)
}

func TestSessionService_AdminRevokeAllSessions_RepoError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	adminID := uuid.New()
	targetUserID := uuid.New()
	dbErr := errors.New("database error")

	repo.On("FindActiveByUserID", mock.Anything, targetUserID).Return(nil, dbErr)

	count, err := svc.AdminRevokeAllSessions(context.Background(), adminID, targetUserID)

	assert.Equal(t, 0, count)
	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

func TestSessionService_AdminRevokeAllSessions_PartialFailure(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	adminID := uuid.New()
	targetUserID := uuid.New()
	token1 := makeRefreshToken(targetUserID, "hash1", "jti1")
	token2 := makeRefreshToken(targetUserID, "hash2", "jti2")

	repo.On("FindActiveByUserID", mock.Anything, targetUserID).Return([]*domain.RefreshToken{token1, token2}, nil)
	repo.On("MarkRevoked", mock.Anything, "hash1").Return(nil)
	repo.On("MarkRevoked", mock.Anything, "hash2").Return(errors.New("db error"))
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	count, err := svc.AdminRevokeAllSessions(context.Background(), adminID, targetUserID)

	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestSessionService_AdminRevokeAllSessions_EmptySessions(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	adminID := uuid.New()
	targetUserID := uuid.New()

	repo.On("FindActiveByUserID", mock.Anything, targetUserID).Return([]*domain.RefreshToken{}, nil)
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	count, err := svc.AdminRevokeAllSessions(context.Background(), adminID, targetUserID)

	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestSessionService_EnforceMaxSessions_UnderLimit(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(5), nil)

	err := svc.EnforceMaxSessions(context.Background(), userID, "current-hash")

	require.NoError(t, err)
	repo.AssertNotCalled(t, "RevokeOldestByUser")
}

func TestSessionService_EnforceMaxSessions_AtLimit(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(10), nil)
	repo.On("RevokeOldestByUser", mock.Anything, userID, "current-hash").Return(nil)

	err := svc.EnforceMaxSessions(context.Background(), userID, "current-hash")

	require.NoError(t, err)
	repo.AssertCalled(t, "RevokeOldestByUser", mock.Anything, userID, "current-hash")
}

func TestSessionService_EnforceMaxSessions_FailOpenOnError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(10), nil)
	repo.On("RevokeOldestByUser", mock.Anything, userID, "current-hash").Return(errors.New("db error"))

	err := svc.EnforceMaxSessions(context.Background(), userID, "current-hash")

	require.NoError(t, err)
}

func TestSessionService_EnforceMaxSessions_CountError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	dbErr := errors.New("database error")

	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(0), dbErr)

	err := svc.EnforceMaxSessions(context.Background(), userID, "current-hash")

	require.Error(t, err)
	appErr := apperrors.GetAppError(err)
	assert.Equal(t, 500, appErr.HTTPStatus)
}

func TestSessionService_EnforceMaxSessions_ZeroMaxSessions(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := config.SessionConfig{
		MaxSessions:     0,
		ReaperInterval:  60 * time.Minute,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(5), nil)

	err := svc.EnforceMaxSessions(context.Background(), userID, "current-hash")

	require.NoError(t, err)
	repo.AssertNotCalled(t, "RevokeOldestByUser")
}

func TestSessionService_EnforceMaxSessions_NegativeMaxSessions(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := config.SessionConfig{
		MaxSessions:     -1,
		ReaperInterval:  60 * time.Minute,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	repo.On("CountActiveByUserID", mock.Anything, userID).Return(int64(5), nil)

	err := svc.EnforceMaxSessions(context.Background(), userID, "current-hash")

	require.NoError(t, err)
	repo.AssertNotCalled(t, "RevokeOldestByUser")
}

func TestSessionService_UpdateSessionActivity_Success(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	tokenID := uuid.New()

	repo.On("UpdateLastActive", mock.Anything, tokenID).Return(nil)

	err := svc.UpdateSessionActivity(context.Background(), tokenID)

	require.NoError(t, err)
	repo.AssertExpectations(t)
}

func TestSessionService_UpdateSessionActivity_Error(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	tokenID := uuid.New()
	dbErr := errors.New("database error")

	repo.On("UpdateLastActive", mock.Anything, tokenID).Return(dbErr)

	err := svc.UpdateSessionActivity(context.Background(), tokenID)

	require.Error(t, err)
}

func TestSessionService_EmitSessionCreated(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()

	var mu sync.Mutex
	var receivedEvent domain.WebhookEvent
	eventBus.Subscribe(func(event domain.WebhookEvent) {
		mu.Lock()
		defer mu.Unlock()
		receivedEvent = event
	})

	svc.EmitSessionCreated(context.Background(), userID)

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return receivedEvent.Type != ""
	}, 2*time.Second, 50*time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, domain.EventSessionCreated, receivedEvent.Type)
	payload, ok := receivedEvent.Payload.(domain.SessionEvent)
	require.True(t, ok)
	assert.Equal(t, userID, payload.UserID)
}

func TestSessionService_EmitSessionCreated_NilEventBus(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	cfg := newTestSessionConfig()
	svc := service.NewSessionService(repo, nil, enforcer, slog.Default(), cfg, nil)

	userID := uuid.New()

	assert.NotPanics(t, func() {
		svc.EmitSessionCreated(context.Background(), userID)
	})
}

func TestSessionService_SetEventBus(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	cfg := newTestSessionConfig()
	svc := service.NewSessionService(repo, nil, enforcer, slog.Default(), cfg, nil)

	eventBus := domain.NewEventBus(256)
	svc.SetEventBus(eventBus)

	assert.NotNil(t, svc)
}

func TestSessionService_SubscribeToEventBus_NoOp(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	assert.NotPanics(t, func() {
		svc.SubscribeToEventBus(eventBus)
	})
}

func TestSessionService_RevokeAllOtherSessions_EmptyJTI(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	enforcer := newTestSessionEnforcer(t)
	auditRepo := new(MockAuditLogForSession)
	cfg := newTestSessionConfig()
	eventBus := domain.NewEventBus(256)
	eventBus.Start(context.Background())
	defer eventBus.Stop()
	svc := newTestSessionService(repo, enforcer, auditRepo, cfg, eventBus)

	userID := uuid.New()
	token1 := makeRefreshToken(userID, "hash1", "jti1")
	token2 := makeRefreshToken(userID, "hash2", "jti2")

	repo.On("FindActiveByUserID", mock.Anything, userID).Return([]*domain.RefreshToken{token1, token2}, nil)
	repo.On("MarkRevoked", mock.Anything, "hash1").Return(nil)
	repo.On("MarkRevoked", mock.Anything, "hash2").Return(nil)
	auditRepo.On("Create", mock.Anything, mock.AnythingOfType("*domain.AuditLog")).Return(nil)

	count, err := svc.RevokeAllOtherSessions(context.Background(), userID, "")

	require.NoError(t, err)
	assert.Equal(t, 2, count)
}
