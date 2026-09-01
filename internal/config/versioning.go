// Package config provides application configuration management.
package config

import (
	"strings"
	"time"
)

// VersioningConfig holds API versioning configuration.
// Controls URL-based API versioning, RFC 8594 deprecation headers,
// sunset enforcement, and version context middleware behavior.
type VersioningConfig struct {
	CurrentVersion      string    `mapstructure:"api_current_version"`
	DeprecatedVersions  []string  `mapstructure:"api_deprecated_versions"`
	SunsetDate          time.Time `mapstructure:"api_sunset_date"`
	SunsetEnforce       bool      `mapstructure:"api_sunset_enforce"`
	MigrationURL        string    `mapstructure:"api_migration_url"`
	EnableVersionHeader bool      `mapstructure:"api_version_header"`
}

// DefaultVersioningConfig returns a VersioningConfig with sensible defaults.
func DefaultVersioningConfig() VersioningConfig {
	return VersioningConfig{
		CurrentVersion:      "v1",
		DeprecatedVersions:  []string{},
		SunsetEnforce:       false,
		EnableVersionHeader: true,
	}
}

// IsDeprecated checks if a given version is in the deprecated versions list.
func (c VersioningConfig) IsDeprecated(version string) bool {
	for _, v := range c.DeprecatedVersions {
		if strings.EqualFold(strings.TrimSpace(v), strings.TrimSpace(version)) {
			return true
		}
	}
	return false
}

// GetDeprecatedAt returns the deprecation timestamp for a version.
// Currently returns the SunsetDate (single date for all deprecated versions).
// Future: per-version deprecation dates could be supported.
func (c VersioningConfig) GetDeprecatedAt(version string) time.Time {
	if c.IsDeprecated(version) {
		// Use SunsetDate as the deprecation timestamp if available,
		// otherwise use the current time as a fallback (deprecation is effective immediately).
		if !c.SunsetDate.IsZero() {
			return c.SunsetDate
		}
		return time.Now()
	}
	return time.Time{}
}
