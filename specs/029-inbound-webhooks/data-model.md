# Data Model: Inbound Webhook Processing

**Date**: 2026-07-06 | **Feature**: 029-inbound-webhooks | **Status**: Complete

## Overview

This document defines the data entities, relationships, and database schema for inbound webhook processing. Two entities: `InboundWebhookConfig` (soft-deleted, mutable) and `InboundWebhookDelivery` (immutable, hard-deleted by retention reaper).

---

## Entity Relationship Diagram

```
┌─────────────────────────┐         ┌─────────────────────────┐
│  InboundWebhookConfig   │         │  InboundWebhookDelivery │
├─────────────────────────┤         ├─────────────────────────┤
│ ID (UUID, PK)           │◄───────┐│ ID (UUID, PK)           │
│ OrganizationID (UUID?)  │        ││ ConfigID (UUID, FK)     │
│ Name (string)           │        ││ Provider (string)       │
│ Provider (string)       │        ││ EventType (string)      │
│ Secret (string)         │        ││ Payload (JSONB)         │
│ PreviousSecret (string) │        ││ Headers (JSONB)         │
│ SecretRotatedAt (time?) │        ││ Status (string)         │
│ SignatureHeader (string)│        ││ Attempts (int)          │
│ Events (JSONB)          │        ││ Error (string)          │
│ Active (bool)           │        ││ NextRetryAt (time?)     │
│ CreatedAt (time)        │        ││ ProcessedAt (time?)     │
│ UpdatedAt (time)        │        ││ CreatedAt (time)        │
│ DeletedAt (time?)       │        │└─────────────────────────┘
└─────────────────────────┘        
         │                         
         │ OrganizationID          
         ▼                         
    (optional org scoping)         
```

**Relationships**:
- `InboundWebhookConfig` 1:∞ `InboundWebhookDelivery` (one config, many deliveries)
- `OrganizationID` on config is optional (NULL = global scope)
- Deliveries inherit config's org scope for EventBus event propagation

---

## Entity: InboundWebhookConfig

**Purpose**: Configuration for an inbound webhook endpoint. Defines the provider, secret, and which events to accept.

**Table**: `inbound_webhook_configs`

| Column | Type | Constraints | Default | Description |
|--------|------|-------------|---------|-------------|
| `id` | UUID | PRIMARY KEY | `gen_random_uuid()` | Unique identifier |
| `organization_id` | UUID | NULLABLE | NULL | Organization scope (NULL = global) |
| `name` | VARCHAR(255) | NOT NULL | — | Human-readable name |
| `provider` | VARCHAR(50) | NOT NULL | — | Provider: `stripe`, `github`, `slack`, `custom` |
| `secret` | VARCHAR(255) | NOT NULL | — | Webhook secret (plaintext, `whsec_<hex>`) |
| `previous_secret` | VARCHAR(255) | NULLABLE | NULL | Previous secret for rotation grace period |
| `secret_rotated_at` | TIMESTAMPTZ | NULLABLE | NULL | When secret was last rotated |
| `signature_header` | VARCHAR(100) | NULLABLE | NULL | Custom provider header name (e.g., `X-Signature`) |
| `events` | JSONB | NOT NULL | `[]` | Event types to accept (empty = all) |
| `active` | BOOLEAN | NOT NULL | `true` | Whether endpoint accepts webhooks |
| `endpoint_path` | VARCHAR(100) | NOT NULL UNIQUE | — | URL path segment (e.g., `stripe-payments`) |
| `created_at` | TIMESTAMPTZ | NOT NULL | `NOW()` | Creation timestamp |
| `updated_at` | TIMESTAMPTZ | NOT NULL | `NOW()` | Last update timestamp |
| `deleted_at` | TIMESTAMPTZ | NULLABLE | NULL | Soft delete timestamp |

**Indexes**:
- `idx_inbound_webhook_configs_endpoint_path` (UNIQUE, `endpoint_path`) — fast lookup by path
- `idx_inbound_webhook_configs_organization_id` (`organization_id`) — org-scoped queries
- `idx_inbound_webhook_configs_active` (`active`) — filter active configs
- `idx_inbound_webhook_configs_deleted_at` (`deleted_at`) — soft delete scoping

**Business Methods**:
```go
type InboundWebhookConfig struct {
    ID              uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
    OrganizationID  *uuid.UUID     `gorm:"type:uuid" json:"organization_id,omitempty"`
    Name            string         `gorm:"size:255;not null" json:"name"`
    Provider        string         `gorm:"size:50;not null" json:"provider"`
    Secret          string         `gorm:"size:255;not null" json:"-"`  // Never serialized
    PreviousSecret  string         `gorm:"size:255" json:"-"`
    SecretRotatedAt *time.Time     `gorm:"type:timestamptz" json:"-"`
    SignatureHeader *string        `gorm:"size:100" json:"signature_header,omitempty"`
    Events          datatypes.JSON `gorm:"type:jsonb;not null;default:'[]'::jsonb" json:"events"`
    Active          bool           `gorm:"not null;default:true" json:"active"`
    EndpointPath    string         `gorm:"size:100;not null;unique" json:"endpoint_path"`
    CreatedAt       time.Time      `gorm:"not null;default:now()" json:"created_at"`
    UpdatedAt       time.Time      `gorm:"not null;default:now()" json:"updated_at"`
    DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

func (InboundWebhookConfig) TableName() string {
    return "inbound_webhook_configs"
}

// ToResponse returns API-safe response (excludes secrets)
func (c *InboundWebhookConfig) ToResponse() InboundWebhookConfigResponse {
    return InboundWebhookConfigResponse{
        ID:              c.ID,
        OrganizationID:  c.OrganizationID,
        Name:            c.Name,
        Provider:        c.Provider,
        EndpointPath:    c.EndpointPath,
        SignatureHeader: c.SignatureHeader,
        Events:          c.Events,
        Active:          c.Active,
        CreatedAt:       c.CreatedAt,
        UpdatedAt:       c.UpdatedAt,
    }
}

// ToCreateResponse includes the generated secret (only on create/rotate)
func (c *InboundWebhookConfig) ToCreateResponse() InboundWebhookConfigCreateResponse {
    return InboundWebhookConfigCreateResponse{
        ID:              c.ID,
        OrganizationID:  c.OrganizationID,
        Name:            c.Name,
        Provider:        c.Provider,
        Secret:          c.Secret,  // Only returned on creation/rotation
        EndpointPath:    c.EndpointPath,
        SignatureHeader: c.SignatureHeader,
        Events:          c.Events,
        Active:          c.Active,
        CreatedAt:       c.CreatedAt,
        UpdatedAt:       c.UpdatedAt,
    }
}

// IsActiveAndNotDeleted returns true only if config is active and not soft-deleted
func (c *InboundWebhookConfig) IsActiveAndNotDeleted() bool {
    return c.Active && c.DeletedAt.IsZero()
}
```

**DTOs**:
```go
type InboundWebhookConfigResponse struct {
    ID              uuid.UUID  `json:"id"`
    OrganizationID  *uuid.UUID `json:"organization_id,omitempty"`
    Name            string     `json:"name"`
    Provider        string     `json:"provider"`
    EndpointPath    string     `json:"endpoint_path"`
    SignatureHeader *string    `json:"signature_header,omitempty"`
    Events          []string   `json:"events"`
    Active          bool       `json:"active"`
    CreatedAt       time.Time  `json:"created_at"`
    UpdatedAt       time.Time  `json:"updated_at"`
}

type InboundWebhookConfigCreateResponse struct {
    ID              uuid.UUID  `json:"id"`
    OrganizationID  *uuid.UUID `json:"organization_id,omitempty"`
    Name            string     `json:"name"`
    Provider        string     `json:"provider"`
    Secret          string     `json:"secret"`  // Only on create/rotate
    EndpointPath    string     `json:"endpoint_path"`
    SignatureHeader *string    `json:"signature_header,omitempty"`
    Events          []string   `json:"events"`
    Active          bool       `json:"active"`
    CreatedAt       time.Time  `json:"created_at"`
    UpdatedAt       time.Time  `json:"updated_at"`
}

type CreateInboundWebhookConfigDTO struct {
    Name            string     `json:"name" validate:"required,min=1,max=255"`
    OrganizationID  *uuid.UUID `json:"organization_id,omitempty"`
    Provider        string     `json:"provider" validate:"required,oneof=stripe github slack custom"`
    Events          []string   `json:"events"`
    Active          *bool      `json:"active,omitempty"`
    SignatureHeader *string    `json:"signature_header,omitempty"`  // For custom provider
}

type UpdateInboundWebhookConfigDTO struct {
    Name            *string    `json:"name,omitempty" validate:"omitempty,min=1,max=255"`
    Events          *[]string  `json:"events,omitempty"`
    Active          *bool      `json:"active,omitempty"`
    SignatureHeader *string    `json:"signature_header,omitempty"`
    // Secret is NOT updatable via DTO - rotated via dedicated endpoint
}
```

---

## Entity: InboundWebhookDelivery

**Purpose**: Immutable record of a received inbound webhook. Stores the raw payload, headers, and processing status.

**Table**: `inbound_webhook_deliveries`

| Column | Type | Constraints | Default | Description |
|--------|------|-------------|---------|-------------|
| `id` | UUID | PRIMARY KEY | `gen_random_uuid()` | Unique identifier |
| `config_id` | UUID | NOT NULL, FK | — | References `inbound_webhook_configs(id)` |
| `provider` | VARCHAR(50) | NOT NULL | — | Provider at time of receipt |
| `event_type` | VARCHAR(255) | NOT NULL | — | Extracted event type |
| `payload` | JSONB | NOT NULL | — | Raw webhook payload |
| `headers` | JSONB | NOT NULL | — | Filtered headers (allowlist) |
| `status` | VARCHAR(20) | NOT NULL | `pending` | `pending`, `processing`, `completed`, `failed` |
| `attempts` | INTEGER | NOT NULL | `0` | Processing attempt count |
| `error` | VARCHAR(512) | NULLABLE | NULL | Sanitized error message |
| `next_retry_at` | TIMESTAMPTZ | NULLABLE | NULL | Next retry timestamp (exponential backoff) |
| `processed_at` | TIMESTAMPTZ | NULLABLE | NULL | Successful processing timestamp |
| `created_at` | TIMESTAMPTZ | NOT NULL | `NOW()` | Receipt timestamp |

**Indexes**:
- `idx_inbound_webhook_deliveries_config_id` (`config_id`) — list deliveries by config
- `idx_inbound_webhook_deliveries_status` (`status`) — queue queries
- `idx_inbound_webhook_deliveries_next_retry_at` (`next_retry_at`) — stuck delivery reaper
- `idx_inbound_webhook_deliveries_created_at` (`created_at`) — retention reaper
- `idx_inbound_webhook_deliveries_config_status` (`config_id`, `status`) — composite for queue queries

**Constraints**:
- NO soft delete — deliveries are immutable audit records
- Hard-deleted by retention reaper after `retention_days`

**Business Methods**:
```go
type InboundWebhookDelivery struct {
    ID          uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
    ConfigID    uuid.UUID      `gorm:"type:uuid;not null" json:"config_id"`
    Provider    string         `gorm:"size:50;not null" json:"provider"`
    EventType   string         `gorm:"size:255;not null" json:"event_type"`
    Payload     datatypes.JSON `gorm:"type:jsonb;not null" json:"payload"`
    Headers     datatypes.JSON `gorm:"type:jsonb;not null" json:"headers"`
    Status      string         `gorm:"size:20;not null;default:'pending'" json:"status"`
    Attempts    int            `gorm:"not null;default:0" json:"attempts"`
    Error       *string        `gorm:"size:512" json:"error,omitempty"`
    NextRetryAt *time.Time     `gorm:"type:timestamptz" json:"next_retry_at,omitempty"`
    ProcessedAt *time.Time     `gorm:"type:timestamptz" json:"processed_at,omitempty"`
    CreatedAt   time.Time      `gorm:"not null;default:now()" json:"created_at"`
}

func (InboundWebhookDelivery) TableName() string {
    return "inbound_webhook_deliveries"
}

// Status constants
const (
    DeliveryStatusPending    = "pending"
    DeliveryStatusProcessing = "processing"
    DeliveryStatusCompleted  = "completed"
    DeliveryStatusFailed     = "failed"
)

// ToResponse returns API-safe response
func (d *InboundWebhookDelivery) ToResponse() InboundWebhookDeliveryResponse {
    return InboundWebhookDeliveryResponse{
        ID:          d.ID,
        ConfigID:    d.ConfigID,
        Provider:    d.Provider,
        EventType:   d.EventType,
        Payload:     d.Payload,
        Headers:     d.Headers,
        Status:      d.Status,
        Attempts:    d.Attempts,
        Error:       d.Error,
        NextRetryAt: d.NextRetryAt,
        ProcessedAt: d.ProcessedAt,
        CreatedAt:   d.CreatedAt,
    }
}

// CanRetry returns true if delivery has remaining retry attempts
func (d *InboundWebhookDelivery) CanRetry(maxAttempts int) bool {
    return d.Attempts < maxAttempts
}

// GetBackoffDuration returns exponential backoff duration for current attempt
// 1min -> 5min -> 30min
func (d *InboundWebhookDelivery) GetBackoffDuration() time.Duration {
    switch d.Attempts {
    case 0:
        return 1 * time.Minute
    case 1:
        return 5 * time.Minute
    default:
        return 30 * time.Minute
    }
}
```

**DTOs**:
```go
type InboundWebhookDeliveryResponse struct {
    ID          uuid.UUID      `json:"id"`
    ConfigID    uuid.UUID      `json:"config_id"`
    Provider    string         `json:"provider"`
    EventType   string         `json:"event_type"`
    Payload     map[string]interface{} `json:"payload,omitempty"`
    Headers     map[string]string      `json:"headers,omitempty"`
    Status      string         `json:"status"`
    Attempts    int            `json:"attempts"`
    Error       *string        `json:"error,omitempty"`
    NextRetryAt *time.Time     `json:"next_retry_at,omitempty"`
    ProcessedAt *time.Time     `json:"processed_at,omitempty"`
    CreatedAt   time.Time      `json:"created_at"`
}

type ListInboundWebhookDeliveriesQuery struct {
    ConfigID  uuid.UUID `query:"config_id" validate:"required"`
    Status    *string   `query:"status" validate:"omitempty,oneof=pending processing completed failed"`
    Page      *int      `query:"page" validate:"omitempty,min=1"`
    PageSize  *int      `query:"page_size" validate:"omitempty,min=1,max=100"`
}
```

---

## Entity: InboundWebhookEvent (Bus Event)

**Purpose**: Typed event struct for EventBus publication after successful processing.

**Not persisted** — in-memory struct for event propagation.

```go
type InboundWebhookEvent struct {
    Type       string         `json:"type"`  // "inbound_webhook.received.<provider>"
    DeliveryID uuid.UUID      `json:"delivery_id"`
    Provider   string         `json:"provider"`
    EventType  string         `json:"event_type"`  // Provider-specific (e.g., "invoice.paid")
    Payload    interface{}    `json:"payload"`
    OrgID      *uuid.UUID     `json:"org_id,omitempty"`
    Timestamp  time.Time      `json:"timestamp"`
}

// ToWebhookEvent converts to EventBus-compatible format
func (e *InboundWebhookEvent) ToWebhookEvent() domain.WebhookEvent {
    return domain.WebhookEvent{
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
func (e GitHubEventExtractor) ExtractEventType(headers http.Header, body []byte) string {
    if event := headers.Get("X-GitHub-Event"); event != "" {
        return event
    }
    return "unknown"
}

// SlackEventExtractor extracts type from body.type
type SlackEventExtractor struct{}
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
func (e CustomEventExtractor) ExtractEventType(headers http.Header, body []byte) string {
    if event := headers.Get(e.HeaderName); event != "" {
        return event
    }
    var payload map[string]interface{}
    if err := json.Unmarshal(body, &payload); err != nil {
        return "unknown"
    }
    if t, ok := payload["type"].(string); ok {
        return t
    }
    return "unknown"
}
```

---

## Migration: 000035_inbound_webhooks.up.sql

```sql
-- Inbound Webhook Configs
CREATE TABLE inbound_webhook_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NULL,
    name VARCHAR(255) NOT NULL,
    provider VARCHAR(50) NOT NULL CHECK (provider IN ('stripe', 'github', 'slack', 'custom')),
    secret VARCHAR(255) NOT NULL,
    previous_secret VARCHAR(255) NULL,
    secret_rotated_at TIMESTAMPTZ NULL,
    signature_header VARCHAR(100) NULL,
    events JSONB NOT NULL DEFAULT '[]'::jsonb,
    active BOOLEAN NOT NULL DEFAULT true,
    endpoint_path VARCHAR(100) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_inbound_webhook_configs_organization_id ON inbound_webhook_configs(organization_id);
CREATE INDEX idx_inbound_webhook_configs_active ON inbound_webhook_configs(active);
CREATE INDEX idx_inbound_webhook_configs_deleted_at ON inbound_webhook_configs(deleted_at);

-- Inbound Webhook Deliveries
CREATE TABLE inbound_webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    config_id UUID NOT NULL REFERENCES inbound_webhook_configs(id) ON DELETE CASCADE,
    provider VARCHAR(50) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    payload JSONB NOT NULL,
    headers JSONB NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'completed', 'failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    error VARCHAR(512) NULL,
    next_retry_at TIMESTAMPTZ NULL,
    processed_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_inbound_webhook_deliveries_config_id ON inbound_webhook_deliveries(config_id);
CREATE INDEX idx_inbound_webhook_deliveries_status ON inbound_webhook_deliveries(status);
CREATE INDEX idx_inbound_webhook_deliveries_next_retry_at ON inbound_webhook_deliveries(next_retry_at);
CREATE INDEX idx_inbound_webhook_deliveries_created_at ON inbound_webhook_deliveries(created_at);
CREATE INDEX idx_inbound_webhook_deliveries_config_status ON inbound_webhook_deliveries(config_id, status);

-- Trigger: auto-update updated_at
CREATE OR REPLACE FUNCTION update_inbound_webhook_config_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_update_inbound_webhook_config_updated_at
    BEFORE UPDATE ON inbound_webhook_configs
    FOR EACH ROW
    EXECUTE FUNCTION update_inbound_webhook_config_updated_at();
```

---

## Migration: 000035_inbound_webhooks.down.sql

```sql
DROP TRIGGER IF EXISTS trigger_update_inbound_webhook_config_updated_at ON inbound_webhook_configs;
DROP FUNCTION IF EXISTS update_inbound_webhook_config_updated_at();
DROP TABLE IF EXISTS inbound_webhook_deliveries;
DROP TABLE IF EXISTS inbound_webhook_configs;
```

---

## Data Access Patterns

### Repository Interface: InboundWebhookConfigRepository

```go
type InboundWebhookConfigRepository interface {
    Create(ctx context.Context, config *InboundWebhookConfig) error
    FindByPath(ctx context.Context, path string) (*InboundWebhookConfig, error)
    FindByID(ctx context.Context, id uuid.UUID) (*InboundWebhookConfig, error)
    List(ctx context.Context, orgID *uuid.UUID, activeOnly bool) ([]InboundWebhookConfig, error)
    Update(ctx context.Context, config *InboundWebhookConfig) error
    SoftDelete(ctx context.Context, id uuid.UUID) error
    FindInactive(ctx context.Context) ([]InboundWebhookConfig, error)
}
```

### Repository Interface: InboundWebhookDeliveryRepository

```go
type InboundWebhookDeliveryRepository interface {
    Create(ctx context.Context, delivery *InboundWebhookDelivery) error
    FindByID(ctx context.Context, id uuid.UUID) (*InboundWebhookDelivery, error)
    FindByConfigID(ctx context.Context, configID uuid.UUID, status *string, limit int) ([]InboundWebhookDelivery, error)
    List(ctx context.Context, configID uuid.UUID, page, pageSize int) ([]InboundWebhookDelivery, int64, error)
    UpdateStatus(ctx context.Context, id uuid.UUID, status string, error *string, processedAt *time.Time) error
    UpdateForRetry(ctx context.Context, id uuid.UUID, attempts int, nextRetryAt time.Time) error
    FindStuck(ctx context.Context, timeout time.Duration) ([]InboundWebhookDelivery, error)
    FindOlderThan(ctx context.Context, age time.Duration) ([]InboundWebhookDelivery, error)
    DeleteHard(ctx context.Context, id uuid.UUID) error
    CountPending(ctx context.Context, configID uuid.UUID) (int64, error)
}
```

---

## Key Design Decisions

1. **Secret in plaintext** — Required for HMAC verification; `json:"-"` tag prevents serialization
2. **PreviousSecret for rotation** — Enables grace period verification (24 hours default)
3. **Immutable deliveries** — No soft delete; hard-deleted by retention reaper
4. **EndpointPath unique** — URL-safe identifier for public ingestion endpoint
5. **Events as JSONB** — Flexible event filtering per config
6. **Status enum via CHECK** — Database-level constraint for valid statuses
7. **Exponential backoff fields** — `NextRetryAt` computed from attempt count
8. **Error sanitization** — Max 512 chars, no raw error messages
9. **Header filtering** — Allowlist applied before storage (not in DB schema)
10. **ON DELETE CASCADE** — Deliveries deleted when config is hard-deleted (retention reaper)
