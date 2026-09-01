package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/repository"
)

// SessionReaper is a background goroutine that soft-deletes expired refresh tokens
// (session records) based on the configured retention period.
// Follows the ActivityReaper/AnalyticsReaper pattern.
type SessionReaper struct {
	repo   repository.RefreshTokenRepository
	config config.SessionConfig
	logger *slog.Logger
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewSessionReaper creates a new SessionReaper instance.
func NewSessionReaper(
	repo repository.RefreshTokenRepository,
	config config.SessionConfig,
	logger *slog.Logger,
) *SessionReaper {
	return &SessionReaper{
		repo:   repo,
		config: config,
		logger: logger,
	}
}

// Start begins the reaper goroutine, which runs on a ticker interval.
func (r *SessionReaper) Start(ctx context.Context) {
	r.ctx, r.cancel = context.WithCancel(ctx)

	interval := r.config.ReaperInterval
	if interval == 0 {
		interval = 60 * time.Minute
	}

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		r.logger.Info("session reaper started",
			slog.Duration("interval", interval),
			slog.Int("retention_days", r.config.RetentionDays),
		)

		for {
			select {
			case <-r.ctx.Done():
				r.logger.Info("session reaper stopped")
				return
			case <-ticker.C:
				r.run()
			}
		}
	}()
}

func (r *SessionReaper) Stop() {
	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()
	r.logger.Info("session reaper shutdown complete")
}

// run executes a single cleanup pass for expired sessions.
// Phase 1: soft-delete expired tokens past the retention period.
// Phase 2: hard-delete tokens that were soft-deleted more than retentionDays ago.
func (r *SessionReaper) run() {
	retentionDays := r.config.RetentionDays
	if retentionDays <= 0 {
		retentionDays = 90
	}

	// Phase 1: Soft-delete expired tokens past retention period
	count, err := r.repo.CleanupExpired(r.ctx, retentionDays)
	if err != nil {
		r.logger.Error("session reaper soft-delete failed",
			slog.String("error", err.Error()),
		)
		return
	}

	if count > 0 {
		r.logger.Info("session reaper soft-deleted expired tokens",
			slog.Int64("count", count),
			slog.Int("retention_days", retentionDays),
		)
	}

	// Phase 2: Hard-delete tokens soft-deleted more than retentionDays ago
	if err := r.repo.DeleteExpired(r.ctx, retentionDays); err != nil {
		r.logger.Error("session reaper hard-delete failed",
			slog.String("error", err.Error()),
		)
	}
}
