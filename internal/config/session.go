package config

import "time"

// SessionConfig holds configuration for the session management feature.
type SessionConfig struct {
	MaxSessions     int           `mapstructure:"max_sessions"`
	ReaperInterval  time.Duration `mapstructure:"reaper_interval"`
	RetentionDays   int           `mapstructure:"retention_days"`
	DefaultPageSize int           `mapstructure:"default_page_size"`
	MaxPageSize     int           `mapstructure:"max_page_size"`
}

// DefaultSessionConfig returns the default session management configuration.
func DefaultSessionConfig() SessionConfig {
	return SessionConfig{
		MaxSessions:     10,
		ReaperInterval:  60 * time.Minute,
		RetentionDays:   90,
		DefaultPageSize: 20,
		MaxPageSize:     100,
	}
}
