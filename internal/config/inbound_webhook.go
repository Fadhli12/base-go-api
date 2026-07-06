package config

import (
	"time"

	"github.com/spf13/viper"
)

// InboundWebhookConfig holds configuration for inbound webhook processing
type InboundWebhookConfig struct {
	MaxPayloadSize     int           `mapstructure:"max_payload_size"`      // Maximum payload size in bytes (default: 1MB)
	RetryMax           int           `mapstructure:"retry_max"`             // Maximum retry attempts (default: 3)
	RateLimit          int           `mapstructure:"rate_limit"`            // Max requests per minute per IP (default: 100)
	RateLimitWindow    time.Duration `mapstructure:"rate_limit_window"`     // Rate limit window (default: 1 minute)
	RetentionDays      int           `mapstructure:"retention_days"`        // Days to retain deliveries (default: 90)
	StuckTimeout       time.Duration `mapstructure:"stuck_timeout"`         // Timeout before stuck reaper resets (default: 5 minutes)
	ReplayTolerance    time.Duration `mapstructure:"replay_tolerance"`      // Timestamp tolerance for replay protection (default: 5 minutes)
	GracePeriod        time.Duration `mapstructure:"grace_period"`          // Secret rotation grace period (default: 24 hours)
	WorkerConcurrency  int           `mapstructure:"worker_concurrency"`    // Number of concurrent workers (default: 5)
	Enabled            bool          `mapstructure:"enabled"`               // Enable/disable inbound webhook processing
}

// DefaultInboundWebhookConfig returns the default inbound webhook configuration
func DefaultInboundWebhookConfig() *InboundWebhookConfig {
	return &InboundWebhookConfig{
		MaxPayloadSize:    1024 * 1024, // 1MB
		RetryMax:          3,
		RateLimit:         100,
		RateLimitWindow:   1 * time.Minute,
		RetentionDays:     90,
		StuckTimeout:      5 * time.Minute,
		ReplayTolerance:   5 * time.Minute,
		GracePeriod:       24 * time.Hour,
		WorkerConcurrency: 5,
		Enabled:           true,
	}
}

// ParseInboundWebhookConfig parses inbound webhook configuration from viper
func ParseInboundWebhookConfig() *InboundWebhookConfig {
	cfg := DefaultInboundWebhookConfig()

	// Bind environment variables with INBOUND_WEBHOOK_ prefix
	viper.SetDefault("inbound_webhook.max_payload_size", cfg.MaxPayloadSize)
	viper.SetDefault("inbound_webhook.retry_max", cfg.RetryMax)
	viper.SetDefault("inbound_webhook.rate_limit", cfg.RateLimit)
	viper.SetDefault("inbound_webhook.rate_limit_window", int(cfg.RateLimitWindow.Seconds()))
	viper.SetDefault("inbound_webhook.retention_days", cfg.RetentionDays)
	viper.SetDefault("inbound_webhook.stuck_timeout", int(cfg.StuckTimeout.Seconds()))
	viper.SetDefault("inbound_webhook.replay_tolerance", int(cfg.ReplayTolerance.Seconds()))
	viper.SetDefault("inbound_webhook.grace_period", int(cfg.GracePeriod.Hours()))
	viper.SetDefault("inbound_webhook.worker_concurrency", cfg.WorkerConcurrency)
	viper.SetDefault("inbound_webhook.enabled", cfg.Enabled)

	cfg.MaxPayloadSize = viper.GetInt("inbound_webhook.max_payload_size")
	cfg.RetryMax = viper.GetInt("inbound_webhook.retry_max")
	cfg.RateLimit = viper.GetInt("inbound_webhook.rate_limit")
	cfg.RateLimitWindow = time.Duration(viper.GetInt("inbound_webhook.rate_limit_window")) * time.Second
	cfg.RetentionDays = viper.GetInt("inbound_webhook.retention_days")
	cfg.StuckTimeout = time.Duration(viper.GetInt("inbound_webhook.stuck_timeout")) * time.Second
	cfg.ReplayTolerance = time.Duration(viper.GetInt("inbound_webhook.replay_tolerance")) * time.Second
	cfg.GracePeriod = time.Duration(viper.GetInt("inbound_webhook.grace_period")) * time.Hour
	cfg.WorkerConcurrency = viper.GetInt("inbound_webhook.worker_concurrency")
	cfg.Enabled = viper.GetBool("inbound_webhook.enabled")

	return cfg
}
