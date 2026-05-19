// Package config provides application configuration management.
package config

// RateLimitPlanConfig holds rate limit plan configuration.
type RateLimitPlanConfig struct {
	CacheTTL                   int    `mapstructure:"cache_ttl"`                      // seconds, default 300
	DefaultPlanID              string `mapstructure:"default_plan_id"`                // UUID of seeded "free" plan
	GlobalAuthenticatedLimit   int    `mapstructure:"global_authenticated_limit"`     // requests/min for authenticated users
	GlobalUnauthenticatedLimit int   `mapstructure:"global_unauthenticated_limit"`   // requests/min for unauthenticated users
	DefaultPageSize            int    `mapstructure:"default_page_size"`
	MaxPageSize                int    `mapstructure:"max_page_size"`
}

// DefaultRateLimitPlanConfig returns a RateLimitPlanConfig with sensible defaults.
func DefaultRateLimitPlanConfig() RateLimitPlanConfig {
	return RateLimitPlanConfig{
		CacheTTL:                   300,
		DefaultPlanID:              "a0000000-0000-0000-0000-000000000001",
		GlobalAuthenticatedLimit:   10000,
		GlobalUnauthenticatedLimit: 100,
		DefaultPageSize:            20,
		MaxPageSize:                100,
	}
}