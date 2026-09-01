package config

import "time"

// DetailedHealthConfig holds configuration for the enhanced detailed health checks feature.
// All thresholds determine the boundary between "ok" and "degraded" component status.
// Per-component timeouts bound individual check latency; the overall timeout bounds the
// total response. All durations are overridable via DETAILED_HEALTH_* environment variables.
type DetailedHealthConfig struct {
	Enabled                  bool          `mapstructure:"enabled"`
	OverallTimeout           time.Duration `mapstructure:"overall_timeout"`
	ComponentTimeout         time.Duration `mapstructure:"component_timeout"`
	DBDegradedThreshold      time.Duration `mapstructure:"db_degraded_threshold"`
	CacheDegradedThreshold   time.Duration `mapstructure:"cache_degraded_threshold"`
	StorageDegradedThreshold time.Duration `mapstructure:"storage_degraded_threshold"`
	EmailDegradedThreshold   time.Duration `mapstructure:"email_degraded_threshold"`
	WorkerStaleThreshold     time.Duration `mapstructure:"worker_stale_threshold"`
}

// DefaultDetailedHealthConfig returns the default detailed health configuration.
// Defaults reflect typical production SLOs and keep the response under 5s worst-case.
func DefaultDetailedHealthConfig() DetailedHealthConfig {
	return DetailedHealthConfig{
		Enabled:                  true,
		OverallTimeout:           5 * time.Second,
		ComponentTimeout:         2 * time.Second,
		DBDegradedThreshold:      200 * time.Millisecond,
		CacheDegradedThreshold:   100 * time.Millisecond,
		StorageDegradedThreshold: 500 * time.Millisecond,
		EmailDegradedThreshold:   1 * time.Second,
		WorkerStaleThreshold:     60 * time.Second,
	}
}
