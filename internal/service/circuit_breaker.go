package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/example/go-api-base/internal/cache"
	"github.com/example/go-api-base/internal/config"
	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/logger"
	"github.com/example/go-api-base/internal/permission"
	"github.com/example/go-api-base/internal/ssrf"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/google/uuid"
	"log/slog"
)

// circuitBreaker holds the in-memory state and metrics for a single named breaker.
// Each breaker is independently locked via its own mutex for fine-grained concurrency.
type circuitBreaker struct {
	name    string
	mu      sync.Mutex
	state   domain.State
	metrics domain.CircuitBreakerMetrics
}

// CircuitBreakerService manages named circuit breakers with Redis persistence,
// state-machine transitions, and event publishing.
type CircuitBreakerService struct {
	breakers     map[string]*circuitBreaker
	mu           sync.RWMutex
	cache        cache.Driver
	enforcer     *permission.Enforcer
	auditService *AuditService
	eventBus     *domain.EventBus
	cfg          config.CircuitBreakerConfig
	logger       logger.Logger
}

// NewCircuitBreakerService creates a new CircuitBreakerService.
// Breakers are initialized from cfg.Names, each starting in StateClosed with zero metrics.
func NewCircuitBreakerService(
	cacheDriver cache.Driver,
	enforcer *permission.Enforcer,
	auditService *AuditService,
	cfg config.CircuitBreakerConfig,
	lg logger.Logger,
) *CircuitBreakerService {
	if lg == nil {
		lg = logger.FromContext(context.Background())
	}

	breakers := make(map[string]*circuitBreaker, len(cfg.Names))
	for _, name := range cfg.Names {
		breakers[name] = &circuitBreaker{
			name:    name,
			state:   domain.StateClosed,
			metrics: domain.CircuitBreakerMetrics{},
		}
	}

	return &CircuitBreakerService{
		breakers:     breakers,
		cache:        cacheDriver,
		enforcer:     enforcer,
		auditService: auditService,
		cfg:          cfg,
		logger:       lg,
	}
}

// SetEventBus stores the event bus reference for publishing state change events.
func (s *CircuitBreakerService) SetEventBus(eb *domain.EventBus) {
	s.eventBus = eb
}

// Execute runs fn through the circuit breaker identified by name.
// If the breaker is Open, it checks whether the timeout has elapsed to transition
// to HalfOpen. If still within timeout, it returns CircuitOpenError.
// In HalfOpen, only cfg.HalfOpenMax concurrent requests are allowed.
// On success in HalfOpen: transition to Closed after cfg.SuccessThreshold consecutive successes.
// On failure in Closed: transition to Open after cfg.MaxFailures consecutive failures.
// On failure in HalfOpen: immediately transition to Open.
func (s *CircuitBreakerService) Execute(ctx context.Context, name string, fn func() error) error {
	cb, ok := s.getBreaker(name)
	if !ok {
		return apperrors.ErrNotFound
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Load state from Redis (fail-open on error)
	s.loadState(ctx, cb)

	now := time.Now()

	switch cb.state {
	case domain.StateOpen:
		// Check if timeout has elapsed → transition to HalfOpen
		if cb.metrics.LastStateChangeAt != nil && now.Sub(*cb.metrics.LastStateChangeAt) > s.cfg.Timeout {
			cb.transitionTo(domain.StateHalfOpen, now)
			// Fall through to half_open handling below
		} else {
			return &apperrors.CircuitOpenError{
				Err:         apperrors.ErrCircuitOpen,
				BreakerName: name,
				State:       string(domain.StateOpen),
			}
		}
		fallthrough
	case domain.StateHalfOpen:
		// Check half_open concurrency via Redis atomic counter
		if s.cache != nil {
			key := fmt.Sprintf("cb:%s:half_open", name)
			count, err := s.cache.IncrBy(ctx, key, 1, int(s.cfg.Timeout.Seconds()))
			if err != nil {
				// Fail-open: log but allow the request
				s.logger.Warn(ctx, "circuit breaker half_open incrby failed, allowing request",
					logger.Err(err),
					s.logger.String("breaker", name),
				)
			} else if count > s.cfg.HalfOpenMax {
				return &apperrors.CircuitOpenError{
					Err:         apperrors.ErrCircuitOpen,
					BreakerName: name,
					State:       string(domain.StateHalfOpen),
				}
			}
		}

	case domain.StateClosed:
		// Closed state: allow through
	}

	// Execute the function
	err := fn()

	if err != nil {
		// Record failure
		cb.metrics.TotalFailures++
		cb.metrics.ConsecutiveFailures++
		cb.metrics.ConsecutiveSuccesses = 0
		cb.metrics.LastFailureAt = &now

		switch cb.state {
		case domain.StateClosed:
			if cb.metrics.ConsecutiveFailures >= int32(s.cfg.MaxFailures) {
				cb.transitionTo(domain.StateOpen, now)
			}
		case domain.StateHalfOpen:
			// Any failure in half_open transitions back to open
			cb.transitionTo(domain.StateOpen, now)

			// Decrement half_open counter on failure
			if s.cache != nil {
				key := fmt.Sprintf("cb:%s:half_open", name)
				if _, decrErr := s.cache.IncrBy(ctx, key, -1, int(s.cfg.Timeout.Seconds())); decrErr != nil {
					s.logger.Warn(ctx, "circuit breaker half_open decrby failed",
						logger.Err(decrErr),
						s.logger.String("breaker", name),
					)
				}
			}
		}
	} else {
		// Record success
		cb.metrics.TotalSuccesses++
		cb.metrics.ConsecutiveSuccesses++
		cb.metrics.ConsecutiveFailures = 0
		cb.metrics.LastSuccessAt = &now

		switch cb.state {
		case domain.StateHalfOpen:
			if cb.metrics.ConsecutiveSuccesses >= int32(s.cfg.SuccessThreshold) {
				cb.transitionTo(domain.StateClosed, now)
			}

			// Decrement half_open counter on success
			if s.cache != nil {
				key := fmt.Sprintf("cb:%s:half_open", name)
				if _, decrErr := s.cache.IncrBy(ctx, key, -1, int(s.cfg.Timeout.Seconds())); decrErr != nil {
					s.logger.Warn(ctx, "circuit breaker half_open decrby failed",
						logger.Err(decrErr),
						s.logger.String("breaker", name),
					)
				}
			}
		}
	}

	// Persist state to Redis (fire-and-forget with snapshot to avoid deadlock)
	s.persistAsync(cb)

	return err
}

// NewHTTPClient creates an SSRF-safe HTTP client wrapped with circuit breaker protection.
// The client uses the named circuit breaker for fault tolerance.
// If ssrfCfg is nil, a basic client with no SSRF protection is created (not recommended for production).
func (s *CircuitBreakerService) NewHTTPClient(name string, ssrfCfg *ssrf.SSRFConfig) *http.Client {
	baseClient := ssrf.NewClient(ssrfCfg, slog.Default())

	// Wrap the transport with circuit breaker logic
	wrappedTransport := &circuitBreakerRoundTripper{
		inner:   baseClient.Transport,
		service: s,
		name:    name,
		logger:  s.logger,
	}

	return &http.Client{
		Transport:     wrappedTransport,
		CheckRedirect: baseClient.CheckRedirect,
		Jar:           baseClient.Jar,
		Timeout:       s.cfg.HTTPTimeout,
	}
}

// GetBreaker returns the current state and metrics for the named circuit breaker.
// Returns ErrNotFound if the name is not a registered breaker.
func (s *CircuitBreakerService) GetBreaker(ctx context.Context, name string) (*domain.CircuitBreakerResponse, error) {
	cb, ok := s.getBreaker(name)
	if !ok {
		return nil, apperrors.ErrNotFound
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Load state from Redis
	s.loadState(ctx, cb)

	// Touch TTL to keep state fresh
	s.touchTTL(ctx, name)

	return cb.toResponse(), nil
}

// ListBreakers returns the current state and metrics for all registered circuit breakers.
func (s *CircuitBreakerService) ListBreakers(ctx context.Context) ([]*domain.CircuitBreakerResponse, error) {
	s.mu.RLock()
	names := make([]string, 0, len(s.breakers))
	for name := range s.breakers {
		names = append(names, name)
	}
	s.mu.RUnlock()

	results := make([]*domain.CircuitBreakerResponse, 0, len(names))
	for _, name := range names {
		cb, ok := s.getBreaker(name)
		if !ok {
			continue
		}

		cb.mu.Lock()
		s.loadState(ctx, cb)
		s.touchTTL(ctx, name)
		resp := cb.toResponse()
		cb.mu.Unlock()

		results = append(results, resp)
	}

	return results, nil
}

// ResetBreaker resets a circuit breaker to Closed state, clearing all counters.
// Records the previous state for the response and creates an audit log entry.
func (s *CircuitBreakerService) ResetBreaker(ctx context.Context, name string, actorID string) (*domain.CircuitBreakerResetResponse, error) {
	cb, ok := s.getBreaker(name)
	if !ok {
		return nil, apperrors.ErrNotFound
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Load current state from Redis
	s.loadState(ctx, cb)

	previousState := string(cb.state)

	// Reset to Closed state with zero metrics
	cb.state = domain.StateClosed
	cb.metrics = domain.CircuitBreakerMetrics{}
	now := time.Now()
	cb.metrics.LastStateChangeAt = &now

	// Reset half_open counter in Redis
	if s.cache != nil {
		key := fmt.Sprintf("cb:%s:half_open", name)
		_ = s.cache.Set(ctx, key, []byte("0"), int(s.cfg.Timeout.Seconds()))
	}

	// Persist new state to Redis (fire-and-forget with snapshot)
	s.persistAsync(cb)

	// Emit state_changed event via EventBus
	if s.eventBus != nil {
		_ = s.eventBus.Publish(domain.WebhookEvent{
			Type: domain.CircuitBreakerStateChanged,
			Payload: domain.CircuitBreakerStateChangedPayload{
				Name:          name,
				PreviousState: domain.State(previousState),
				NewState:      domain.StateClosed,
				Timestamp:     now,
			},
		})
	}

	// Create audit log entry
	if s.auditService != nil {
		parsedActorID, parseErr := uuid.Parse(actorID)
		if parseErr != nil {
			parsedActorID = uuid.Nil
		}
		_ = s.auditService.LogAction(ctx, parsedActorID, "reset", "circuit_breaker", name,
			map[string]string{"previous_state": previousState},
			map[string]string{"new_state": string(domain.StateClosed)},
			"", "",
		)
	}

	s.logger.Info(ctx, "circuit breaker reset",
		s.logger.String("breaker", name),
		s.logger.String("previous_state", previousState),
		s.logger.String("new_state", string(domain.StateClosed)),
	)

	return &domain.CircuitBreakerResetResponse{
		Name:          name,
		PreviousState: previousState,
		NewState:      string(domain.StateClosed),
		Message:       "Circuit breaker has been reset to closed state",
	}, nil
}

// transitionTo transitions the breaker to a new state, updating lastStateChangeAt
// and resetting consecutive counters. The caller MUST hold cb.mu.
func (cb *circuitBreaker) transitionTo(newState domain.State, now time.Time) {
	cb.state = newState
	cb.metrics.LastStateChangeAt = &now
	// Reset consecutive counters on state change
	cb.metrics.ConsecutiveFailures = 0
	cb.metrics.ConsecutiveSuccesses = 0
}

// toResponse converts the internal circuitBreaker state to a domain response.
// The caller MUST hold cb.mu.
func (cb *circuitBreaker) toResponse() *domain.CircuitBreakerResponse {
	return &domain.CircuitBreakerResponse{
		Name:                 cb.name,
		State:                string(cb.state),
		ConsecutiveFailures:  cb.metrics.ConsecutiveFailures,
		ConsecutiveSuccesses: cb.metrics.ConsecutiveSuccesses,
		TotalFailures:        cb.metrics.TotalFailures,
		TotalSuccesses:       cb.metrics.TotalSuccesses,
		LastFailureAt:        cb.metrics.LastFailureAt,
		LastSuccessAt:        cb.metrics.LastSuccessAt,
		LastStateChangeAt:    cb.metrics.LastStateChangeAt,
	}
}

// getBreaker returns the circuitBreaker for the given name, or false if not registered.
func (s *CircuitBreakerService) getBreaker(name string) (*circuitBreaker, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cb, ok := s.breakers[name]
	return cb, ok
}

// persistAsync captures a snapshot of the breaker state and persists it to Redis
// in a fire-and-forget goroutine. This avoids holding cb.mu during the Redis write
// and prevents deadlocks since the caller already holds cb.mu.
func (s *CircuitBreakerService) persistAsync(cb *circuitBreaker) {
	if s.cache == nil {
		return
	}

	// Snapshot state while holding the lock (caller holds cb.mu)
	state := circuitBreakerState{
		State:   string(cb.state),
		Metrics: cb.metrics,
	}

	go func() {
		bgCtx := context.Background()
		data, err := json.Marshal(state)
		if err != nil {
			s.logger.Error(bgCtx, "circuit breaker failed to marshal state",
				s.logger.String("breaker", cb.name),
				logger.Err(err),
			)
			return
		}

		key := fmt.Sprintf("cb:%s:state", cb.name)
		ttl := s.cfg.StateTTLSec
		if ttl <= 0 {
			ttl = 30 // default 30 seconds
		}

		if err := s.cache.Set(bgCtx, key, data, ttl); err != nil {
			s.logger.Error(bgCtx, "circuit breaker failed to persist state to Redis",
				s.logger.String("breaker", cb.name),
				logger.Err(err),
			)
		} else {
			// Touch TTL to ensure freshness
			_ = s.cache.Touch(bgCtx, key, ttl)
		}
	}()
}

// ---- Redis state persistence ----

// circuitBreakerState is the JSON-serializable form used for Redis persistence.
type circuitBreakerState struct {
	State   string                       `json:"state"`
	Metrics domain.CircuitBreakerMetrics `json:"metrics"`
}

// loadState loads the breaker state from Redis. If Redis is unavailable or the key
// doesn't exist, the in-memory state is used (fail-open). The caller MUST hold cb.mu.
func (s *CircuitBreakerService) loadState(ctx context.Context, cb *circuitBreaker) {
	if s.cache == nil {
		return
	}

	key := fmt.Sprintf("cb:%s:state", cb.name)
	data, err := s.cache.Get(ctx, key)
	if err != nil || data == nil {
		// Fail-open: use in-memory state (default Closed with zero metrics)
		return
	}

	var state circuitBreakerState
	if err := json.Unmarshal(data, &state); err != nil {
		s.logger.Warn(ctx, "circuit breaker failed to unmarshal state from Redis, using in-memory state",
			s.logger.String("breaker", cb.name),
			logger.Err(err),
		)
		return
	}

	cb.state = domain.State(state.State)
	cb.metrics = state.Metrics
}

// touchTTL extends the TTL of the state key in Redis. Fail-open on errors.
func (s *CircuitBreakerService) touchTTL(ctx context.Context, name string) {
	if s.cache == nil {
		return
	}

	key := fmt.Sprintf("cb:%s:state", name)
	ttl := s.cfg.StateTTLSec
	if ttl <= 0 {
		ttl = 30
	}

	_ = s.cache.Touch(ctx, key, ttl)
}
