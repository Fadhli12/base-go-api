package domain

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RefreshToken represents a refresh token for authentication
// MED-004: Added FamilyID for token family tracking (refresh token rotation detection)
// MED-005: Added session management metadata
// 022: Added AccessTokenJTI, LastActiveAt, Browser, OS, DeletedAt for session management
type RefreshToken struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	TokenHash  string     `gorm:"size:255;uniqueIndex;not null" json:"-"`
	FamilyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"family_id"` // MED-004: Token family for rotation detection
	ExpiresAt  time.Time  `gorm:"not null" json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	// MED-005: Session management metadata
	UserAgent  string `gorm:"size:500" json:"user_agent,omitempty"`  // Browser/client info
	IPAddress  string `gorm:"size:45" json:"ip_address,omitempty"`   // Login IP address
	DeviceName    string `gorm:"size:255" json:"device_name,omitempty"` // User-friendly device name
	Is2FAPending  bool   `gorm:"column:is_2fa_pending;default:false"`
	// 022: Session management fields
	AccessTokenJTI string     `gorm:"size:36;index" json:"-"`                      // Links to JWT jti for IsCurrent comparison
	LastActiveAt   *time.Time `json:"last_active_at,omitempty"`                     // Updated on token refresh
	Browser        string     `gorm:"size:100" json:"browser,omitempty"`            // Parsed browser name/version
	OS             string     `gorm:"size:100" json:"os,omitempty"`                 // Parsed OS name/version
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`                          // Soft delete (reaper)

	// BelongsTo relationship
	User User `gorm:"foreignKey:UserID;references:ID;constraint:OnDelete:CASCADE" json:"user,omitempty"`
}

// TableName returns the table name for the RefreshToken model
func (RefreshToken) TableName() string {
	return "refresh_tokens"
}

// IsRevoked checks if the token has been revoked
func (rt *RefreshToken) IsRevoked() bool {
	return rt.RevokedAt != nil
}

// IsValid checks if the token is valid (not expired and not revoked)
func (rt *RefreshToken) IsValid() bool {
	if rt.IsRevoked() {
		return false
	}
	return time.Now().Before(rt.ExpiresAt)
}

// IsInFamily checks if a token belongs to a specific family
func (rt *RefreshToken) IsInFamily(familyID uuid.UUID) bool {
	return rt.FamilyID == familyID
}

// IsSessionActive checks if a token represents an active session (not expired, not revoked, not soft-deleted)
func (rt *RefreshToken) IsSessionActive() bool {
	if rt.IsRevoked() {
		return false
	}
	if rt.DeletedAt.Valid {
		return false
	}
	return time.Now().Before(rt.ExpiresAt)
}

// ToSessionResponse converts a RefreshToken to a SessionResponse DTO
func (rt *RefreshToken) ToSessionResponse(isCurrent bool) SessionResponse {
	browser := rt.Browser
	if browser == "" {
		browser = "Unknown"
	}
	os := rt.OS
	if os == "" {
		os = "Unknown"
	}
	deviceName := rt.DeviceName
	if deviceName == "" && rt.UserAgent != "" {
		deviceName = "Unknown Device"
	}

	lastActive := rt.CreatedAt
	if rt.LastActiveAt != nil {
		lastActive = *rt.LastActiveAt
	}

	return SessionResponse{
		ID:          rt.ID,
		DeviceName:  deviceName,
		UserAgent:   rt.UserAgent,
		IPAddress:   rt.IPAddress,
		Browser:     browser,
		OS:          os,
		CreatedAt:   rt.CreatedAt,
		LastActiveAt: lastActive,
		ExpiresAt:   rt.ExpiresAt,
		IsCurrent:   isCurrent,
	}
}

// SessionResponse represents an active user session
type SessionResponse struct {
	ID           uuid.UUID `json:"id"`
	DeviceName   string    `json:"device_name,omitempty"`
	UserAgent    string    `json:"user_agent,omitempty"`
	IPAddress    string    `json:"ip_address,omitempty"`
	Browser      string    `json:"browser"`
	OS           string    `json:"os"`
	CreatedAt    time.Time `json:"created_at"`
	LastActiveAt time.Time `json:"last_active_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	IsCurrent    bool      `json:"is_current"`
}
