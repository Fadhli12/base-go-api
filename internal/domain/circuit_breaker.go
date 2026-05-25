package domain

import (
	"time"
)

// State represents the current state of a circuit breaker.
type State string

const (
	// StateClosed indicates the circuit is allowing all requests through.
	StateClosed State = "closed"
	// StateOpen indicates the circuit is blocking all requests due to failures.
	StateOpen State = "open"
	// StateHalfOpen indicates the circuit is allowing a limited number of probe
	// requests to determine whether the underlying dependency has recovered.
	StateHalfOpen State = "half_open"
)

// CircuitBreakerMetrics holds the runtime counters and timestamps tracked
// for a single circuit breaker.
//
// NOTE: HalfOpenRequests is intentionally NOT included here — it is tracked
// via a separate atomic Redis key `cb:{name}:half_open` using IncrBy/DecrBy.
type CircuitBreakerMetrics struct {
	TotalFailures        int64      `json:"total_failures"`
	TotalSuccesses       int64      `json:"total_successes"`
	ConsecutiveFailures  int32      `json:"consecutive_failures"`
	ConsecutiveSuccesses int32      `json:"consecutive_successes"`
	LastFailureAt        *time.Time `json:"last_failure_at,omitempty"`
	LastSuccessAt        *time.Time `json:"last_success_at,omitempty"`
	LastStateChangeAt    *time.Time `json:"last_state_change_at,omitempty"`
}

// Event constants emitted by the circuit breaker via the shared EventBus.
const (
	// CircuitBreakerStateChanged is emitted whenever a circuit breaker
	// transitions between states (closed/open/half_open).
	CircuitBreakerStateChanged = "circuit_breaker.state_changed"
)

// CircuitBreakerStateChangedPayload is the payload carried by a
// CircuitBreakerStateChanged event on the EventBus.
type CircuitBreakerStateChangedPayload struct {
	Name          string    `json:"name"`
	PreviousState State     `json:"previous_state"`
	NewState      State     `json:"new_state"`
	Timestamp     time.Time `json:"timestamp"`
}

// CircuitBreakerResponse is the API response shape for a single circuit
// breaker's current status.
type CircuitBreakerResponse struct {
	Name                 string     `json:"name"`
	State                string     `json:"state"`
	ConsecutiveFailures  int32      `json:"consecutive_failures"`
	ConsecutiveSuccesses int32      `json:"consecutive_successes"`
	TotalFailures        int64      `json:"total_failures"`
	TotalSuccesses       int64      `json:"total_successes"`
	LastFailureAt        *time.Time `json:"last_failure_at,omitempty"`
	LastSuccessAt        *time.Time `json:"last_success_at,omitempty"`
	LastStateChangeAt    *time.Time `json:"last_state_change_at,omitempty"`
}

// CircuitBreakerListResponse is the API response shape for listing all
// registered circuit breakers.
type CircuitBreakerListResponse struct {
	Breakers []CircuitBreakerResponse `json:"breakers"`
}

// CircuitBreakerResetResponse is the API response shape returned after an
// administrator manually resets a circuit breaker.
type CircuitBreakerResetResponse struct {
	Name          string `json:"name"`
	PreviousState string `json:"previous_state"`
	NewState      string `json:"new_state"`
	Message       string `json:"message"`
}
