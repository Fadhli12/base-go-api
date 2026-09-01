package service

import (
	"context"
	"errors"

	"github.com/example/go-api-base/internal/domain"
)

// EmailProvider defines the interface for sending emails via different providers.
// Implementations also expose a lightweight HealthCheck for use by the
// DetailedHealthService — the check MUST NOT send any email and MUST be
// bounded by the provided context.
type EmailProvider interface {
	// Send sends an email and returns the provider message ID
	Send(ctx context.Context, email *EmailMessage) (messageID string, err error)

	// Name returns the provider name for identification
	Name() string

	// HealthCheck verifies that the provider is reachable and credentials
	// are valid without sending an email. Returns nil if healthy, an error
	// otherwise. Returns ErrNotConfigured if the provider is not configured
	// (e.g., EMAIL_PROVIDER=none).
	HealthCheck(ctx context.Context) error
}

// ErrNotConfigured indicates that an optional component (e.g., email provider)
// is not configured. Health checks MUST map this to the "not_configured"
// status rather than "unhealthy" so that an absent optional component does
// not affect the overall status.
var ErrNotConfigured = errors.New("component not configured")

// EmailMessage represents an email message to send
type EmailMessage struct {
	To          string                 // Recipient email address
	Subject     string                 // Email subject
	HTMLContent string                 // HTML body (optional)
	TextContent string                 // Plain text body (optional)
	Template    string                 // Template name (optional)
	Data        map[string]interface{} // Template variables
}

// EmailBounceInfo represents bounce information from a provider webhook
type EmailBounceInfo struct {
	Email        string            // Bounced email address
	MessageID    string            // Provider message ID
	BounceType   domain.BounceType // hard, soft, spam, technical
	BounceReason string            // Detailed reason from provider
	Timestamp    int64             // Unix timestamp of bounce event
}
