package middleware

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	"github.com/example/go-api-base/internal/webhook/sigverify"
	apperrors "github.com/example/go-api-base/pkg/errors"
	"github.com/labstack/echo/v4"
)

// InboundWebhookVerifyResult holds the result of signature verification.
type InboundWebhookVerifyResult struct {
	Config       *domain.InboundWebhookConfig
	Body         []byte
	Signature    string
	Timestamp    string
	Provider     string
	EventType    string
	Headers      map[string]string
}

// InboundWebhookVerifyConfig holds configuration for signature verification middleware.
type InboundWebhookVerifyConfig struct {
	// Skipper defines a function to skip middleware.
	Skipper func(c echo.Context) bool
	// ConfigRepo is used to look up webhook configs by path.
	ConfigRepo repository.InboundWebhookConfigRepository
	// ToleranceSeconds is the replay protection window.
	ToleranceSeconds int64
	// GracePeriod is the secret rotation grace period.
	GracePeriod time.Duration
	// MaxPayloadSize is the maximum allowed payload size.
	MaxPayloadSize int64
}

// DefaultInboundWebhookVerifyConfig returns the default configuration.
func DefaultInboundWebhookVerifyConfig() InboundWebhookVerifyConfig {
	return InboundWebhookVerifyConfig{
		Skipper: func(c echo.Context) bool {
			return false
		},
		ToleranceSeconds: 300, // 5 minutes
		GracePeriod:      24 * time.Hour,
		MaxPayloadSize:   1024 * 1024, // 1MB
	}
}



// InboundWebhookVerify creates a signature verification middleware for public ingestion endpoint.
// CRIT-1: All signature comparisons use hmac.Equal for constant-time execution.
// CRIT-2: Secret is used as-is (plaintext) - HMAC requires raw secret.
// CRIT-3: Body is buffered once and reused for verification and storage.
// CRIT-4: Content-Length is not trusted - io.LimitReader enforces max size.
func InboundWebhookVerify(config InboundWebhookVerifyConfig) echo.MiddlewareFunc {
	if config.Skipper == nil {
		config.Skipper = DefaultInboundWebhookVerifyConfig().Skipper
	}
	if config.ToleranceSeconds == 0 {
		config.ToleranceSeconds = DefaultInboundWebhookVerifyConfig().ToleranceSeconds
	}
	if config.GracePeriod == 0 {
		config.GracePeriod = DefaultInboundWebhookVerifyConfig().GracePeriod
	}
	if config.MaxPayloadSize == 0 {
		config.MaxPayloadSize = DefaultInboundWebhookVerifyConfig().MaxPayloadSize
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if config.Skipper(c) {
				return next(c)
			}

			if config.ConfigRepo == nil {
				return echo.NewHTTPError(http.StatusInternalServerError, "ConfigRepo not configured")
			}

			// Extract path parameter
			path := c.Param("path")
			if path == "" {
				return echo.NewHTTPError(http.StatusBadRequest, "Missing path parameter")
			}

			// CRIT-3, CRIT-4: Buffer body once with size limit
			limitedReader := io.LimitReader(c.Request().Body, config.MaxPayloadSize+1)
			body, err := io.ReadAll(limitedReader)
			if err != nil {
				return echo.NewHTTPError(http.StatusInternalServerError, "Failed to read body")
			}

			// Check if body exceeded limit
			if int64(len(body)) > config.MaxPayloadSize {
				return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "Payload exceeds maximum size")
			}

			// Find config by path
			cfg, err := config.ConfigRepo.FindByPath(c.Request().Context(), path)
			if err != nil {
				if errors.Is(err, apperrors.ErrNotFound) {
					return echo.NewHTTPError(http.StatusNotFound, "Webhook endpoint not found")
				}
				return echo.NewHTTPError(http.StatusInternalServerError, "Failed to lookup config")
			}

			// Check if config is active
			if !cfg.IsActiveAndNotDeleted() {
				return echo.NewHTTPError(http.StatusNotFound, "Webhook endpoint not found")
			}

			// Get provider-specific signature header
			sigHeaderName := getSignatureHeaderName(cfg.Provider, cfg.SignatureHeader)
			sigHeader := c.Request().Header.Get(sigHeaderName)
			if sigHeader == "" {
				return echo.NewHTTPError(http.StatusUnauthorized, "Missing signature header")
			}

			// Get timestamp header (for Slack)
			timestampHeader := c.Request().Header.Get(getTimestampHeaderName(cfg.Provider))

			// Verify signature with rotation support (HIGH-3)
			err = verifyWithRotationLocal(
				cfg.Provider,
				cfg.Secret,
				cfg.PreviousSecret,
				sigHeader,
				timestampHeader,
				body,
				config.ToleranceSeconds,
				config.GracePeriod,
				cfg.SecretRotatedAt,
			)
			if err != nil {
				return echo.NewHTTPError(http.StatusUnauthorized, "Invalid signature")
			}

			// Extract event type using provider-specific extractor (MED-1)
			extractor := domain.GetEventTypeExtractor(cfg.Provider, cfg.SignatureHeader)
			eventType := extractor.ExtractEventType(c.Request().Header, body)

			// Filter headers for storage (MED-2)
			headers := filterHeadersForStorage(c.Request().Header)

			// Store result in context for handler
			result := &InboundWebhookVerifyResult{
				Config:       cfg,
				Body:         body,
				Signature:    sigHeader,
				Timestamp:    timestampHeader,
				Provider:     cfg.Provider,
				EventType:    eventType,
				Headers:      headers,
			}
			c.Set("inbound_webhook_result", result)

			return next(c)
		}
	}
}

// getSignatureHeaderName returns the expected signature header for the provider.
// HIGH-2: Verify ONLY the header matching config's provider.
func getSignatureHeaderName(provider string, customHeader *string) string {
	switch provider {
	case "stripe":
		return "Stripe-Signature"
	case "github":
		return "X-Hub-Signature-256"
	case "slack":
		return "X-Slack-Signature"
	case "custom":
		if customHeader != nil && *customHeader != "" {
			return *customHeader
		}
		return "X-Signature"
	default:
		return "X-Signature"
	}
}

// getTimestampHeaderName returns the timestamp header for the provider.
func getTimestampHeaderName(provider string) string {
	switch provider {
	case "slack":
		return "X-Slack-Request-Timestamp"
	default:
		return ""
	}
}

// filterHeadersForStorage filters headers to only include safe ones for storage.
// MED-2: Header allowlist - NOT Authorization, Cookie, X-Forwarded-For.
var allowedHeaders = map[string]bool{
	"Content-Type":              true,
	"Stripe-Signature":          true,
	"X-Hub-Signature-256":       true,
	"X-GitHub-Delivery":         true,
	"X-GitHub-Event":            true,
	"X-Slack-Signature":         true,
	"X-Slack-Request-Timestamp": true,
	"X-Request-ID":              true,
	"User-Agent":                true,
}

func filterHeadersForStorage(h http.Header) map[string]string {
	result := make(map[string]string)
	for key, values := range h {
		if allowedHeaders[key] && len(values) > 0 {
			result[key] = values[0]
		}
	}
	return result
}

// GetVerifyResultFromContext extracts the verification result from context.
func GetVerifyResultFromContext(c echo.Context) *InboundWebhookVerifyResult {
	if v := c.Get("inbound_webhook_result"); v != nil {
		if result, ok := v.(*InboundWebhookVerifyResult); ok {
			return result
		}
	}
	return nil
}

// verifyWithRotationLocal delegates to the sigverify leaf package to avoid circular import.
func verifyWithRotationLocal(provider, secret, previousSecret, sigHeader, timestampHeader string, body []byte, toleranceSeconds int64, gracePeriod time.Duration, secretRotatedAt *time.Time) error {
	return sigverify.VerifyWithRotation(provider, secret, previousSecret, sigHeader, timestampHeader, body, toleranceSeconds, gracePeriod, secretRotatedAt)
}
