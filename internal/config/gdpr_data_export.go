package config

import "time"

// GDPRDataExportConfig holds configuration for the GDPR data export feature.
type GDPRDataExportConfig struct {
	FileTTL           time.Duration `mapstructure:"file_ttl"`
	MaxFileSize       int64         `mapstructure:"max_file_size"`
	StuckTimeout      time.Duration `mapstructure:"stuck_timeout"`
	ReaperInterval    time.Duration `mapstructure:"reaper_interval"`
	RetentionDays     int          `mapstructure:"retention_days"`
	DefaultPageSize   int          `mapstructure:"default_page_size"`
	MaxPageSize       int          `mapstructure:"max_page_size"`
}

// DefaultGDPRDataExportConfig returns the default GDPR data export configuration.
func DefaultGDPRDataExportConfig() GDPRDataExportConfig {
	return GDPRDataExportConfig{
		FileTTL:           7 * 24 * time.Hour, // 7 days
		MaxFileSize:       104857600,           // 100MB
		StuckTimeout:      5 * time.Minute,     // 5 minutes
		ReaperInterval:    60 * time.Second,     // 1 minute
		RetentionDays:     90,
		DefaultPageSize:   20,
		MaxPageSize:       100,
	}
}