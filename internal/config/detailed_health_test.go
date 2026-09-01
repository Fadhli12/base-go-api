package config

import (
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestDefaultDetailedHealthConfig(t *testing.T) {
	c := DefaultDetailedHealthConfig()
	assert.True(t, c.Enabled)
	assert.Equal(t, 5*time.Second, c.OverallTimeout)
	assert.Equal(t, 2*time.Second, c.ComponentTimeout)
	assert.Equal(t, 200*time.Millisecond, c.DBDegradedThreshold)
	assert.Equal(t, 100*time.Millisecond, c.CacheDegradedThreshold)
	assert.Equal(t, 500*time.Millisecond, c.StorageDegradedThreshold)
	assert.Equal(t, 1*time.Second, c.EmailDegradedThreshold)
	assert.Equal(t, 60*time.Second, c.WorkerStaleThreshold)
}

func TestParseDetailedHealthConfig_EnvOverrides(t *testing.T) {
	t.Setenv("DETAILED_HEALTH_ENABLED", "false")
	t.Setenv("DETAILED_HEALTH_OVERALL_TIMEOUT", "10s")
	t.Setenv("DETAILED_HEALTH_COMPONENT_TIMEOUT", "3s")
	t.Setenv("DETAILED_HEALTH_DB_DEGRADED_THRESHOLD", "500ms")
	t.Setenv("DETAILED_HEALTH_CACHE_DEGRADED_THRESHOLD", "50ms")
	t.Setenv("DETAILED_HEALTH_STORAGE_DEGRADED_THRESHOLD", "1s")
	t.Setenv("DETAILED_HEALTH_EMAIL_DEGRADED_THRESHOLD", "2s")
	t.Setenv("DETAILED_HEALTH_WORKER_STALE_THRESHOLD", "120s")

	v := viper.New()
	cfg := &Config{}
	err := parseDetailedHealthConfig(v, cfg)
	assert.NoError(t, err)
	assert.False(t, cfg.DetailedHealth.Enabled)
	assert.Equal(t, 10*time.Second, cfg.DetailedHealth.OverallTimeout)
	assert.Equal(t, 3*time.Second, cfg.DetailedHealth.ComponentTimeout)
	assert.Equal(t, 500*time.Millisecond, cfg.DetailedHealth.DBDegradedThreshold)
	assert.Equal(t, 50*time.Millisecond, cfg.DetailedHealth.CacheDegradedThreshold)
	assert.Equal(t, 1*time.Second, cfg.DetailedHealth.StorageDegradedThreshold)
	assert.Equal(t, 2*time.Second, cfg.DetailedHealth.EmailDegradedThreshold)
	assert.Equal(t, 120*time.Second, cfg.DetailedHealth.WorkerStaleThreshold)
}

func TestParseDetailedHealthConfig_InvalidDuration(t *testing.T) {
	t.Setenv("DETAILED_HEALTH_OVERALL_TIMEOUT", "not-a-duration")
	v := viper.New()
	cfg := &Config{}
	err := parseDetailedHealthConfig(v, cfg)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "DETAILED_HEALTH_OVERALL_TIMEOUT")
}
