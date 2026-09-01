package errors

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrCircuitOpen_IsMatch(t *testing.T) {
	err := &CircuitOpenError{
		Err:         ErrCircuitOpen,
		BreakerName: "sendgrid",
		State:       "open",
	}

	assert.True(t, errors.Is(err, ErrCircuitOpen), "CircuitOpenError should match ErrCircuitOpen via errors.Is")
	assert.True(t, errors.Is(err, ErrCircuitOpen), "errors.Is should return true for CircuitOpenError wrapping ErrCircuitOpen")
}

func TestCircuitOpenError_AsMatch(t *testing.T) {
	err := &CircuitOpenError{
		Err:         ErrCircuitOpen,
		BreakerName: "ses",
		State:       "half_open",
	}

	var cerr *CircuitOpenError
	require.True(t, errors.As(err, &cerr), "errors.As should extract CircuitOpenError")
	assert.Equal(t, "ses", cerr.BreakerName)
	assert.Equal(t, "half_open", cerr.State)
}

func TestCircuitOpenError_Unwrap(t *testing.T) {
	err := &CircuitOpenError{
		Err:         ErrCircuitOpen,
		BreakerName: "webhook",
		State:       "open",
	}

	unwrapped := errors.Unwrap(err)
	require.NotNil(t, unwrapped, "Unwrap should return the wrapped error")
	assert.True(t, errors.Is(unwrapped, ErrCircuitOpen), "Unwrapped error should be ErrCircuitOpen")
}

func TestCircuitOpenError_ErrorMessage(t *testing.T) {
	err := &CircuitOpenError{
		Err:         ErrCircuitOpen,
		BreakerName: "s3",
		State:       "open",
	}

	assert.Equal(t, ErrCircuitOpen.Error(), err.Error(), "CircuitOpenError.Error() should return the wrapped AppError message")
	assert.Equal(t, "Circuit breaker is open", err.Error())
}

func TestCircuitOpenError_Fields(t *testing.T) {
	cerr := &CircuitOpenError{
		Err:         ErrCircuitOpen,
		BreakerName: "sendgrid",
		State:       "closed",
	}

	assert.Equal(t, "sendgrid", cerr.BreakerName, "BreakerName should be set correctly")
	assert.Equal(t, "closed", cerr.State, "State should be set correctly")
	assert.Equal(t, ErrCircuitOpen, cerr.Err, "Err field should be ErrCircuitOpen")
}

func TestErrCircuitOpen_AppErrorProperties(t *testing.T) {
	assert.Equal(t, "CIRCUIT_OPEN", ErrCircuitOpen.Code, "ErrCircuitOpen code should be CIRCUIT_OPEN")
	assert.Equal(t, "Circuit breaker is open", ErrCircuitOpen.Message, "ErrCircuitOpen message should be descriptive")
	assert.Equal(t, 503, ErrCircuitOpen.HTTPStatus, "ErrCircuitOpen HTTP status should be 503 Service Unavailable")
}
