package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/storage"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

type ComponentStatus string

const (
	StatusOk            ComponentStatus = "ok"
	StatusDegraded      ComponentStatus = "degraded"
	StatusUnhealthy     ComponentStatus = "unhealthy"
	StatusNotConfigured ComponentStatus = "not_configured"
	StatusUnknown       ComponentStatus = "unknown"
)

type ComponentCheckResult struct {
	Name      string            `json:"name"`
	Status    ComponentStatus   `json:"status"`
	LatencyMs int64             `json:"latency_ms"`
	Error     string            `json:"error,omitempty"`
	Metadata  map[string]any    `json:"metadata,omitempty"`
}

type DetailedHealthReport struct {
	Status     ComponentStatus                `json:"status"`
	Timestamp  string                         `json:"timestamp"`
	Components map[string]ComponentCheckResult `json:"components"`
	Version    string                         `json:"version,omitempty"`
}

type componentCheck func(ctx context.Context) ComponentCheckResult

type DetailedHealthService struct {
	db            *gorm.DB
	redis         *redis.Client
	storage       storage.Driver
	emailProvider EmailProvider
	workers       []WorkerHealth
	cfg           config.DetailedHealthConfig
	log           logger.Logger
}

func NewDetailedHealthService(
	db *gorm.DB,
	redisClient *redis.Client,
	storageDriver storage.Driver,
	emailProvider EmailProvider,
	workers []WorkerHealth,
	cfg config.DetailedHealthConfig,
	log logger.Logger,
) *DetailedHealthService {
	return &DetailedHealthService{
		db:            db,
		redis:         redisClient,
		storage:       storageDriver,
		emailProvider: emailProvider,
		workers:       workers,
		cfg:           cfg,
		log:           log,
	}
}

func (s *DetailedHealthService) Check(ctx context.Context) (*DetailedHealthReport, error) {
	overallCtx, cancel := context.WithTimeout(ctx, s.cfg.OverallTimeout)
	defer cancel()

	checks := []struct {
		name string
		fn   componentCheck
	}{
		{"database", s.checkDB},
		{"cache", s.checkCache},
		{"storage", s.checkStorage},
		{"email", s.checkEmail},
		{"workers", s.checkWorkers},
	}

	results := make(map[string]ComponentCheckResult, len(checks))
	var mu sync.Mutex

	g, gctx := errgroup.WithContext(overallCtx)
	g.SetLimit(len(checks))

	for _, c := range checks {
		c := c
		g.Go(func() error {
			checkCtx, checkCancel := context.WithTimeout(gctx, s.cfg.ComponentTimeout)
			defer checkCancel()

			result := s.runCheckSafe(checkCtx, c.name, c.fn)

			mu.Lock()
			results[c.name] = result
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()

	overall := s.aggregate(results)
	report := &DetailedHealthReport{
		Status:     overall,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		Components: results,
	}

	if s.log != nil {
		s.log.Info(ctx, "detailed health check completed",
			logger.String("status", string(overall)),
		)
	}

	return report, nil
}

func (s *DetailedHealthService) runCheckSafe(ctx context.Context, name string, check componentCheck) (result ComponentCheckResult) {
	defer func() {
		if r := recover(); r != nil {
			result = ComponentCheckResult{
				Name:   name,
				Status: StatusUnhealthy,
				Error:  "internal check error",
			}
		}
	}()

	return check(ctx)
}

func (s *DetailedHealthService) checkDB(ctx context.Context) ComponentCheckResult {
	if s.db == nil {
		return ComponentCheckResult{Name: "database", Status: StatusNotConfigured}
	}

	start := time.Now()
	sqlDB, err := s.db.DB()
	if err != nil {
		return ComponentCheckResult{
			Name:   "database",
			Status: StatusUnhealthy,
			Error:  sanitizeErrorMessage(err),
		}
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return ComponentCheckResult{
			Name:   "database",
			Status: StatusUnhealthy,
			Error:  sanitizeErrorMessage(err),
		}
	}

	latency := time.Since(start)
	status := StatusOk
	if latency > s.cfg.DBDegradedThreshold {
		status = StatusDegraded
	}

	return ComponentCheckResult{
		Name:      "database",
		Status:    status,
		LatencyMs: latency.Milliseconds(),
	}
}

func (s *DetailedHealthService) checkCache(ctx context.Context) ComponentCheckResult {
	if s.redis == nil {
		return ComponentCheckResult{Name: "cache", Status: StatusNotConfigured}
	}

	start := time.Now()
	if err := s.redis.Ping(ctx).Err(); err != nil {
		return ComponentCheckResult{
			Name:   "cache",
			Status: StatusUnhealthy,
			Error:  sanitizeErrorMessage(err),
		}
	}

	latency := time.Since(start)
	status := StatusOk
	if latency > s.cfg.CacheDegradedThreshold {
		status = StatusDegraded
	}

	return ComponentCheckResult{
		Name:      "cache",
		Status:    status,
		LatencyMs: latency.Milliseconds(),
	}
}

func (s *DetailedHealthService) checkStorage(ctx context.Context) ComponentCheckResult {
	if s.storage == nil {
		return ComponentCheckResult{Name: "storage", Status: StatusNotConfigured}
	}

	start := time.Now()
	_, err := s.storage.Exists(ctx, ".health-check-probe")
	if err != nil {
		return ComponentCheckResult{
			Name:   "storage",
			Status: StatusUnhealthy,
			Error:  sanitizeErrorMessage(err),
		}
	}

	latency := time.Since(start)
	status := StatusOk
	if latency > s.cfg.StorageDegradedThreshold {
		status = StatusDegraded
	}

	return ComponentCheckResult{
		Name:      "storage",
		Status:    status,
		LatencyMs: latency.Milliseconds(),
	}
}

func (s *DetailedHealthService) checkEmail(ctx context.Context) ComponentCheckResult {
	if s.emailProvider == nil {
		return ComponentCheckResult{Name: "email", Status: StatusNotConfigured}
	}

	start := time.Now()
	err := s.emailProvider.HealthCheck(ctx)
	if err != nil {
		if errors.Is(err, ErrNotConfigured) {
			return ComponentCheckResult{Name: "email", Status: StatusNotConfigured}
		}
		return ComponentCheckResult{
			Name:   "email",
			Status: StatusUnhealthy,
			Error:  sanitizeErrorMessage(err),
		}
	}

	latency := time.Since(start)
	status := StatusOk
	if latency > s.cfg.EmailDegradedThreshold {
		status = StatusDegraded
	}

	return ComponentCheckResult{
		Name:      "email",
		Status:    status,
		LatencyMs: latency.Milliseconds(),
	}
}

func (s *DetailedHealthService) checkWorkers(ctx context.Context) ComponentCheckResult {
	if len(s.workers) == 0 {
		return ComponentCheckResult{Name: "workers", Status: StatusUnknown}
	}

	workerDetails := make(map[string]any, len(s.workers))
	hasUnhealthy := false
	hasDegraded := false

	for _, w := range s.workers {
		alive := w.IsAlive()
		lastProcessed := w.LastProcessedAt()
		var queueDepth any = nil
		qd, err := w.QueueDepth()
		if err == nil {
			queueDepth = qd
		}

		workerStatus := StatusOk
		if !alive {
			workerStatus = StatusUnhealthy
			hasUnhealthy = true
		} else if !lastProcessed.IsZero() && time.Since(lastProcessed) > s.cfg.WorkerStaleThreshold {
			workerStatus = StatusDegraded
			hasDegraded = true
		}

		workerDetails[w.Name()] = map[string]any{
			"alive":              alive,
			"queue_depth":        queueDepth,
			"last_processed_at":  lastProcessed.UTC().Format(time.RFC3339),
			"status":             string(workerStatus),
		}
	}

	overall := StatusOk
	if hasUnhealthy {
		overall = StatusUnhealthy
	} else if hasDegraded {
		overall = StatusDegraded
	}

	return ComponentCheckResult{
		Name:     "workers",
		Status:   overall,
		Metadata: workerDetails,
	}
}

func (s *DetailedHealthService) aggregate(results map[string]ComponentCheckResult) ComponentStatus {
	hasUnhealthy := false
	hasDegraded := false
	hasUnknown := false

	for _, r := range results {
		switch r.Status {
		case StatusUnhealthy:
			hasUnhealthy = true
		case StatusDegraded:
			hasDegraded = true
		case StatusUnknown:
			hasUnknown = true
		}
	}

	switch {
	case hasUnhealthy:
		return StatusUnhealthy
	case hasDegraded:
		return StatusDegraded
	case hasUnknown:
		return StatusDegraded
	default:
		return StatusOk
	}
}

var errorClassifiers = []struct {
	substring string
	class     string
}{
	{"connection refused", "connection refused"},
	{"no such host", "unreachable"},
	{"no route to host", "unreachable"},
	{"network is unreachable", "unreachable"},
	{"i/o timeout", "timeout"},
	{"deadline exceeded", "timeout"},
	{"timeout", "timeout"},
	{"tls", "tls error"},
	{"certificate", "tls error"},
	{"x509", "tls error"},
	{"authentication failed", "authentication failed"},
	{"authentication required", "authentication failed"},
	{"permission denied", "permission denied"},
	{"access denied", "permission denied"},
	{"dns", "unreachable"},
	{"eof", "connection closed"},
	{"broken pipe", "connection closed"},
	{"reset", "connection reset"},
}

func sanitizeErrorMessage(err error) string {
	if err == nil {
		return ""
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}

	msg := strings.ToLower(err.Error())

	for _, c := range errorClassifiers {
		if strings.Contains(msg, c.substring) {
			return c.class
		}
	}

	return "internal error"
}