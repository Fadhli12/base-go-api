package config

import "time"

// SchedulerConfig holds configuration parameters for Scheduled Tasks.
type SchedulerConfig struct {
	// Enabled determines if the background scheduler engine is started.
	Enabled bool `mapstructure:"enabled"`

	// EngineInterval defines how often the scheduler engine ticks to check for due tasks.
	EngineInterval time.Duration `mapstructure:"engine_interval"`

	// DefaultPageSize is the default pagination limit when listing tasks.
	DefaultPageSize int `mapstructure:"default_page_size"`

	// MaxPageSize is the absolute maximum limit when listing tasks.
	MaxPageSize int `mapstructure:"max_page_size"`
}

// DefaultSchedulerConfig returns reasonable defaults for the Scheduler feature.
func DefaultSchedulerConfig() SchedulerConfig {
	return SchedulerConfig{
		Enabled:         true,
		EngineInterval:  time.Minute,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
}
