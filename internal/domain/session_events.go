package domain

import "github.com/google/uuid"

// Session event types for EventBus
const (
	EventSessionCreated = "auth.session.created"
	EventSessionRevoked = "auth.session.revoked"
)

// SessionEvent represents a session lifecycle event published to the EventBus.
type SessionEvent struct {
	UserID    uuid.UUID `json:"user_id"`
	SessionID uuid.UUID `json:"session_id"`
	JTI       string    `json:"jti,omitempty"`
	OrgID     uuid.UUID `json:"org_id,omitempty"`
}
