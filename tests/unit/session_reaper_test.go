package unit

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestSessionReaper_StartStop(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := newTestSessionConfig()
	logger := slog.Default()
	reaper := service.NewSessionReaper(repo, cfg, logger)

	repo.On("CleanupExpired", mock.Anything, mock.AnythingOfType("int")).Return(int64(0), nil)
	repo.On("DeleteExpired", mock.Anything, mock.AnythingOfType("int")).Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaper.Start(ctx)

	time.Sleep(50 * time.Millisecond)

	reaper.Stop()
}

func TestSessionReaper_CleanupCalled(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := config.SessionConfig{
		MaxSessions:     10,
		ReaperInterval:  100 * time.Millisecond,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
	logger := slog.Default()
	reaper := service.NewSessionReaper(repo, cfg, logger)

	repo.On("CleanupExpired", mock.Anything, mock.AnythingOfType("int")).Return(int64(5), nil)
	repo.On("DeleteExpired", mock.Anything, mock.AnythingOfType("int")).Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaper.Start(ctx)

	time.Sleep(250 * time.Millisecond)

	reaper.Stop()

	repo.AssertCalled(t, "CleanupExpired", mock.Anything, mock.AnythingOfType("int"))
}

func TestSessionReaper_DefaultInterval(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := config.SessionConfig{
		MaxSessions:     10,
		ReaperInterval:  0,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
	logger := slog.Default()
	reaper := service.NewSessionReaper(repo, cfg, logger)

	repo.On("CleanupExpired", mock.Anything, mock.AnythingOfType("int")).Return(int64(0), nil)
	repo.On("DeleteExpired", mock.Anything, mock.AnythingOfType("int")).Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaper.Start(ctx)

	time.Sleep(50 * time.Millisecond)

	reaper.Stop()
}

func TestSessionReaper_CleanupError(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := config.SessionConfig{
		MaxSessions:     10,
		ReaperInterval:  100 * time.Millisecond,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
	logger := slog.Default()
	reaper := service.NewSessionReaper(repo, cfg, logger)

	repo.On("CleanupExpired", mock.Anything, mock.AnythingOfType("int")).Return(int64(0), assert.AnError)
	repo.On("DeleteExpired", mock.Anything, mock.AnythingOfType("int")).Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaper.Start(ctx)

	time.Sleep(250 * time.Millisecond)

	reaper.Stop()

	repo.AssertCalled(t, "CleanupExpired", mock.Anything, mock.AnythingOfType("int"))
}

func TestSessionReaper_DefaultRetentionDays(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := config.SessionConfig{
		MaxSessions:     10,
		ReaperInterval:  100 * time.Millisecond,
		RetentionDays:   0,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
	logger := slog.Default()
	reaper := service.NewSessionReaper(repo, cfg, logger)

	repo.On("CleanupExpired", mock.Anything, mock.AnythingOfType("int")).Return(int64(2), nil)
	repo.On("DeleteExpired", mock.Anything, mock.AnythingOfType("int")).Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaper.Start(ctx)

	time.Sleep(250 * time.Millisecond)

	reaper.Stop()

	repo.AssertCalled(t, "CleanupExpired", mock.Anything, mock.AnythingOfType("int"))
}

func TestNewSessionReaper(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := newTestSessionConfig()
	logger := slog.Default()

	reaper := service.NewSessionReaper(repo, cfg, logger)

	require.NotNil(t, reaper)
}

func TestSessionReaper_ZeroCleanupCount(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := config.SessionConfig{
		MaxSessions:     10,
		ReaperInterval:  100 * time.Millisecond,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
	logger := slog.Default()
	reaper := service.NewSessionReaper(repo, cfg, logger)

	repo.On("CleanupExpired", mock.Anything, mock.AnythingOfType("int")).Return(int64(0), nil)
	repo.On("DeleteExpired", mock.Anything, mock.AnythingOfType("int")).Return(nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reaper.Start(ctx)

	time.Sleep(250 * time.Millisecond)

	reaper.Stop()

	repo.AssertCalled(t, "CleanupExpired", mock.Anything, mock.AnythingOfType("int"))
}

func TestSessionReaper_StopWithoutStart(t *testing.T) {
	repo := new(MockRefreshTokenRepositorySession)
	cfg := newTestSessionConfig()
	logger := slog.Default()
	reaper := service.NewSessionReaper(repo, cfg, logger)

	assert.NotPanics(t, func() {
		reaper.Stop()
	})
}
