package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestState_Constants(t *testing.T) {
	assert.Equal(t, State("closed"), StateClosed, "StateClosed should be 'closed'")
	assert.Equal(t, State("open"), StateOpen, "StateOpen should be 'open'")
	assert.Equal(t, State("half_open"), StateHalfOpen, "StateHalfOpen should be 'half_open'")
}

func TestCircuitBreakerMetrics_FieldsSet(t *testing.T) {
	now := time.Now()
	m := CircuitBreakerMetrics{
		TotalFailures:        10,
		TotalSuccesses:       25,
		ConsecutiveFailures:  3,
		ConsecutiveSuccesses: 5,
		LastFailureAt:        &now,
		LastSuccessAt:        &now,
		LastStateChangeAt:    &now,
	}

	assert.Equal(t, int64(10), m.TotalFailures)
	assert.Equal(t, int64(25), m.TotalSuccesses)
	assert.Equal(t, int32(3), m.ConsecutiveFailures)
	assert.Equal(t, int32(5), m.ConsecutiveSuccesses)
	assert.Equal(t, &now, m.LastFailureAt)
	assert.Equal(t, &now, m.LastSuccessAt)
	assert.Equal(t, &now, m.LastStateChangeAt)
}

func TestCircuitBreakerResponse_ToResponse(t *testing.T) {
	now := time.Now()
	resp := CircuitBreakerResponse{
		Name:                 "sendgrid",
		State:                "closed",
		ConsecutiveFailures:  2,
		ConsecutiveSuccesses: 0,
		TotalFailures:        5,
		TotalSuccesses:       100,
		LastFailureAt:        &now,
		LastSuccessAt:        &now,
		LastStateChangeAt:    &now,
	}

	assert.Equal(t, "sendgrid", resp.Name)
	assert.Equal(t, "closed", resp.State)
	assert.Equal(t, int32(2), resp.ConsecutiveFailures)
	assert.Equal(t, int32(0), resp.ConsecutiveSuccesses)
	assert.Equal(t, int64(5), resp.TotalFailures)
	assert.Equal(t, int64(100), resp.TotalSuccesses)
	assert.NotNil(t, resp.LastFailureAt)
	assert.NotNil(t, resp.LastSuccessAt)
	assert.NotNil(t, resp.LastStateChangeAt)
}

func TestCircuitBreakerStateChangedPayload_EventType(t *testing.T) {
	assert.Equal(t, "circuit_breaker.state_changed", CircuitBreakerStateChanged,
		"Event type constant should be 'circuit_breaker.state_changed'")
}

func TestCircuitBreakerListResponse(t *testing.T) {
	list := CircuitBreakerListResponse{
		Breakers: []CircuitBreakerResponse{
			{Name: "sendgrid", State: "closed"},
			{Name: "ses", State: "open"},
		},
	}

	assert.Len(t, list.Breakers, 2)
	assert.Equal(t, "sendgrid", list.Breakers[0].Name)
	assert.Equal(t, "ses", list.Breakers[1].Name)
}

func TestCircuitBreakerResetResponse(t *testing.T) {
	resp := CircuitBreakerResetResponse{
		Name:          "webhook",
		PreviousState: "open",
		NewState:      "closed",
		Message:       "Circuit breaker has been reset to closed state",
	}

	assert.Equal(t, "webhook", resp.Name)
	assert.Equal(t, "open", resp.PreviousState)
	assert.Equal(t, "closed", resp.NewState)
	assert.Contains(t, resp.Message, "reset")
}
