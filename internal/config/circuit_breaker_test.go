package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCircuitBreakerConfig_Defaults(t *testing.T) {
	cfg := DefaultCircuitBreakerConfig()

	assert.True(t, cfg.Enabled, "Default Enabled should be true")
	assert.Equal(t, int64(5), cfg.MaxFailures, "Default MaxFailures should be 5")
	assert.Equal(t, 30*time.Second, cfg.Timeout, "Default Timeout should be 30s")
	assert.Equal(t, int64(3), cfg.HalfOpenMax, "Default HalfOpenMax should be 3")
	assert.Equal(t, int64(3), cfg.SuccessThreshold, "Default SuccessThreshold should be 3")
	assert.Equal(t, 30, cfg.StateTTLSec, "Default StateTTLSec should be 30")
	assert.Equal(t, 10*time.Second, cfg.HTTPTimeout, "Default HTTPTimeout should be 10s")
	assert.Equal(t, 20, cfg.DefaultPageSize, "Default DefaultPageSize should be 20")
	assert.Equal(t, 100, cfg.MaxPageSize, "Default MaxPageSize should be 100")
}

func TestCircuitBreakerConfig_NamesParsing(t *testing.T) {
	cfg := DefaultCircuitBreakerConfig()

	assert.Len(t, cfg.Names, 4, "Default should have 4 breakers")
	assert.Contains(t, cfg.Names, "sendgrid", "sendgrid should be in default names")
	assert.Contains(t, cfg.Names, "ses", "ses should be in default names")
	assert.Contains(t, cfg.Names, "s3", "s3 should be in default names")
	assert.Contains(t, cfg.Names, "webhook", "webhook should be in default names")
}

func TestCircuitBreakerConfig_CustomValues(t *testing.T) {
	cfg := CircuitBreakerConfig{
		Enabled:          false,
		MaxFailures:      10,
		Timeout:          60 * time.Second,
		HalfOpenMax:      5,
		SuccessThreshold: 2,
		StateTTLSec:      60,
		Names:            []string{"custom1", "custom2"},
		HTTPTimeout:      30 * time.Second,
		DefaultPageSize:  50,
		MaxPageSize:      200,
	}

	assert.False(t, cfg.Enabled)
	assert.Equal(t, int64(10), cfg.MaxFailures)
	assert.Equal(t, 60*time.Second, cfg.Timeout)
	assert.Equal(t, int64(5), cfg.HalfOpenMax)
	assert.Equal(t, int64(2), cfg.SuccessThreshold)
	assert.Equal(t, 60, cfg.StateTTLSec)
	assert.Equal(t, []string{"custom1", "custom2"}, cfg.Names)
	assert.Equal(t, 30*time.Second, cfg.HTTPTimeout)
	assert.Equal(t, 50, cfg.DefaultPageSize)
	assert.Equal(t, 200, cfg.MaxPageSize)
}
