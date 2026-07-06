package domain

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// InboundWebhookEvent represents an event published to EventBus after successful processing
type InboundWebhookEvent struct {
	Type       string      `json:"type"` // "inbound_webhook.received.<provider>"
	DeliveryID uuid.UUID   `json:"delivery_id"`
	Provider   string      `json:"provider"`
	EventType  string      `json:"event_type"` // Provider-specific (e.g., "invoice.paid")
	Payload    interface{} `json:"payload"`
	OrgID      *uuid.UUID  `json:"org_id,omitempty"`
	Timestamp  time.Time   `json:"timestamp"`
}

// ToWebhookEvent converts to EventBus-compatible format
func (e *InboundWebhookEvent) ToWebhookEvent() WebhookEvent {
	return WebhookEvent{
		Type:      e.Type,
		Payload:   e.Payload,
		OrgID:     e.OrgID,
		Timestamp: e.Timestamp,
	}
}

// ProviderEventTypeExtractor extracts event type from provider-specific formats
type ProviderEventTypeExtractor interface {
	ExtractEventType(headers http.Header, body []byte) string
}

// StripeEventExtractor extracts type from body.type
type StripeEventExtractor struct{}

// ExtractEventType extracts event type from Stripe payload (body.type)
func (e StripeEventExtractor) ExtractEventType(headers http.Header, body []byte) string {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "unknown"
	}
	if t, ok := payload["type"].(string); ok {
		return t
	}
	return "unknown"
}

// GitHubEventExtractor extracts type from X-GitHub-Event header
type GitHubEventExtractor struct{}

// ExtractEventType extracts event type from GitHub header (X-GitHub-Event)
func (e GitHubEventExtractor) ExtractEventType(headers http.Header, body []byte) string {
	if event := headers.Get("X-GitHub-Event"); event != "" {
		return event
	}
	return "unknown"
}

// SlackEventExtractor extracts type from body.type
type SlackEventExtractor struct{}

// ExtractEventType extracts event type from Slack payload (body.type)
func (e SlackEventExtractor) ExtractEventType(headers http.Header, body []byte) string {
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "unknown"
	}
	if t, ok := payload["type"].(string); ok {
		return t
	}
	return "unknown"
}

// CustomEventExtractor extracts type from configurable header or body.type
type CustomEventExtractor struct {
	HeaderName string
}

// ExtractEventType extracts event type from custom provider (header or body.type)
func (e CustomEventExtractor) ExtractEventType(headers http.Header, body []byte) string {
	// Try header first
	if event := headers.Get(e.HeaderName); event != "" {
		return event
	}
	// Fall back to body.type
	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "unknown"
	}
	if t, ok := payload["type"].(string); ok {
		return t
	}
	return "unknown"
}

// GetEventTypeExtractor returns the appropriate extractor for the provider
func GetEventTypeExtractor(provider string, signatureHeader *string) ProviderEventTypeExtractor {
	switch provider {
	case "stripe":
		return StripeEventExtractor{}
	case "github":
		return GitHubEventExtractor{}
	case "slack":
		return SlackEventExtractor{}
	case "custom":
		headerName := "X-Signature"
		if signatureHeader != nil && *signatureHeader != "" {
			headerName = *signatureHeader
		}
		return CustomEventExtractor{HeaderName: headerName}
	default:
		return StripeEventExtractor{} // Default to Stripe format
	}
}
