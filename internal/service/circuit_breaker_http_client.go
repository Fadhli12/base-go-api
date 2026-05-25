package service

import (
	"errors"
	"fmt"
	"net/http"

	apperrors "github.com/example/go-api-base/pkg/errors"

	"github.com/example/go-api-base/internal/logger"
)

// circuitBreakerRoundTripper implements http.RoundTripper, wrapping an inner
// transport with circuit breaker logic. When the circuit is Open, RoundTrip
// returns CircuitOpenError without making an HTTP call. When HalfOpen, it
// allows up to HalfOpenMax concurrent requests.
type circuitBreakerRoundTripper struct {
	inner   http.RoundTripper
	service *CircuitBreakerService
	name    string
	logger  logger.Logger
}

// RoundTrip executes an HTTP request through the circuit breaker.
// If the circuit is Open, it returns CircuitOpenError without making an HTTP call.
// If the circuit is Closed or HalfOpen, it delegates to the inner transport.
// 5xx responses count as failures; 4xx and below count as successes.
func (t *circuitBreakerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	var resp *http.Response

	err := t.service.Execute(req.Context(), t.name, func() error {
		var httpErr error
		resp, httpErr = t.inner.RoundTrip(req)
		if httpErr != nil {
			return httpErr
		}

		// 5xx responses count as circuit breaker failures
		if resp.StatusCode >= 500 {
			return fmt.Errorf("circuit breaker: server returned %d", resp.StatusCode)
		}

		// 4xx and below count as successes (the server responded, even if the request was bad)
		return nil
	})

	if err != nil {
		// Circuit is Open — return CircuitOpenError without the HTTP response
		if errors.Is(err, apperrors.ErrCircuitOpen) {
			t.logger.Warn(req.Context(), "circuit breaker open, rejecting request",
				t.logger.String("breaker_name", t.name),
			)
			return nil, &apperrors.CircuitOpenError{
				Err:         apperrors.ErrCircuitOpen,
				BreakerName: t.name,
				State:       "open",
			}
		}
		// Other error from Execute (failed fn) — resp may or may not be set
		// If we got an HTTP response with a 5xx, return both so the caller can drain the body
		if resp != nil && resp.StatusCode >= 500 {
			return resp, err
		}
		return nil, err
	}

	return resp, nil
}

