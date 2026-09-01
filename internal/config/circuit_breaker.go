package config

import "time"

// CircuitBreakerConfig holds configuration for the circuit breaker feature.
type CircuitBreakerConfig struct {
	Enabled          bool          `mapstructure:"enabled"`
	MaxFailures      int64         `mapstructure:"max_failures"`
	Timeout          time.Duration `mapstructure:"timeout"`
	HalfOpenMax      int64         `mapstructure:"half_open_max"`
	SuccessThreshold int64         `mapstructure:"success_threshold"`
	StateTTLSec      int           `mapstructure:"state_ttl_sec"`
	Names            []string      `mapstructure:"names"`
	HTTPTimeout      time.Duration `mapstructure:"http_timeout"`
	DefaultPageSize  int           `mapstructure:"default_page_size"`
	MaxPageSize      int           `mapstructure:"max_page_size"`
}

// DefaultCircuitBreakerConfig returns the default circuit breaker configuration.
func DefaultCircuitBreakerConfig() CircuitBreakerConfig {
	return CircuitBreakerConfig{
		Enabled:          true,
		MaxFailures:      5,
		Timeout:          30 * time.Second,
		HalfOpenMax:      3,
		SuccessThreshold: 3,
		StateTTLSec:      30,
		Names:            []string{"sendgrid", "ses", "s3", "webhook"},
		HTTPTimeout:      10 * time.Second,
		DefaultPageSize:  20,
		MaxPageSize:      100,
	}
}
