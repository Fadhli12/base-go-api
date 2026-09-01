package request

// CircuitBreakerNameParams represents path parameters for circuit breaker endpoints.
type CircuitBreakerNameParams struct {
	Name string `param:"name" validate:"required,alphanum"`
}
