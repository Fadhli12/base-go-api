# Research: Inbound Webhook Signature Verification

**Date**: 2026-07-06 | **Feature**: 029-inbound-webhooks | **Status**: Complete

## Overview

This document captures research decisions for per-provider signature verification, resolving all Metis risks (4 CRIT, 4 HIGH, 3 MED, 2 LOW). Each decision includes the problem, options considered, decision rationale, and implementation guidance.

---

## Decision 1: Signature Comparison Method (CRIT-1)

**Problem**: How to compare computed HMAC signatures against provided signatures without timing attack vulnerabilities?

**Options**:
1. `==` operator on strings — fast but vulnerable to timing attacks
2. `strings.EqualFold()` — case-insensitive but still vulnerable to timing attacks
3. `hmac.Equal()` — constant-time comparison, cryptographically secure
4. `subtle.ConstantTimeCompare()` — constant-time but lower-level, more error-prone

**Decision**: **Use `hmac.Equal()` for ALL signature comparisons** (Option 3)

**Rationale**:
- `hmac.Equal()` is specifically designed for comparing HMAC signatures
- Constant-time execution prevents timing attacks where attackers measure response time to deduce correct signatures
- Already used in existing `internal/http/middleware/webhook_signature.go` for outbound webhook verification
- Higher-level than `subtle.ConstantTimeCompare()` with same security guarantees

**Implementation**:
```go
import "crypto/hmac"

// CORRECT - constant-time comparison
if !hmac.Equal(computedSig, providedSig) {
    return errors.New("signature mismatch")
}

// FORBIDDEN - timing attack vulnerable
if computedSig != providedSig {  // NEVER DO THIS
    return errors.New("signature mismatch")
}
```

**Verification**: Grep for all signature comparisons and confirm `hmac.Equal` usage:
```bash
grep -r "hmac.Equal" internal/service/inbound_webhook_signature.go
grep -r "==.*signature" internal/service/  # Should return nothing
```

---

## Decision 2: Secret Storage Format (CRIT-2)

**Problem**: Should `InboundWebhookConfig.Secret` be stored as plaintext or hashed?

**Options**:
1. Plaintext with `json:"-"` tag — required for HMAC verification
2. Hashed (bcrypt/sha256) — secure but breaks HMAC verification
3. Encrypted at rest — adds complexity, still needs decryption for HMAC

**Decision**: **Store secret in plaintext with `json:"-"` tag** (Option 1)

**Rationale**:
- HMAC verification requires the raw secret — cannot compute HMAC against a hash
- `json:"-"` tag ensures secret is never serialized in API responses
- Database access is already restricted (RBAC, network isolation)
- Existing outbound webhook system stores secrets in plaintext (`whsec_<hex>` format)
- Encryption at rest is a DBA concern, not application-layer

**Implementation**:
```go
type InboundWebhookConfig struct {
    ID              uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
    Secret          string    `gorm:"size:255;not null" json:"-"`  // Plaintext, never serialized
    PreviousSecret  string    `gorm:"size:255" json:"-"`           // For rotation grace period
    SecretRotatedAt *time.Time `gorm:"type:timestamptz" json:"-"`
    // ... other fields
}

func (c *InboundWebhookConfig) ToResponse() InboundWebhookConfigResponse {
    return InboundWebhookConfigResponse{
        ID:         c.ID,
        Name:       c.Name,
        Provider:   c.Provider,
        // Secret field OMITTED - never returned
        Active:     c.Active,
        CreatedAt:  c.CreatedAt,
    }
}
```

**Secret Generation**:
```go
func GenerateSecret() string {
    b := make([]byte, 32)  // 256 bits
    if _, err := rand.Read(b); err != nil {
        panic(err)
    }
    return "whsec_" + hex.EncodeToString(b)  // whsec_<64-hex-chars>
}
```

---

## Decision 3: Body Buffering Strategy (CRIT-3, CRIT-4)

**Problem**: How to read request body once and use it for both signature verification and storage without double-consumption or Content-Length spoofing?

**Options**:
1. Read body twice via `io.ReadAll(c.Request().Body)` — fails, `io.ReadCloser` is single-pass
2. Buffer into `[]byte` at ingestion, reuse for verification + storage
3. TeeReader to split stream — complex, unnecessary for this use case
4. Trust Content-Length header — vulnerable to spoofing attacks

**Decision**: **Buffer body once via `io.LimitReader`, use same `[]byte` for verification and storage** (Option 2)

**Rationale**:
- `io.ReadCloser` is single-pass — cannot read twice
- Buffering into `[]byte` is simple, efficient for payloads < 1MB
- `io.LimitReader` enforces max payload size, prevents Content-Length spoofing (CRIT-4)
- Same `[]byte` used for HMAC computation and storage ensures consistency

**Implementation**:
```go
const MaxPayloadSize = 1024 * 1024  // 1MB

func Ingest(c echo.Context) error {
    // CRIT-4: Never trust Content-Length - use LimitReader
    limitedReader := io.LimitReader(c.Request().Body, MaxPayloadSize+1)
    
    // CRIT-3: Buffer once, use for both verification and storage
    body, err := io.ReadAll(limitedReader)
    if err != nil {
        return echo.NewHTTPError(http.StatusInternalServerError, "Failed to read body")
    }
    
    // Check if body exceeded limit (LimitReader returns extra bytes)
    if len(body) > MaxPayloadSize {
        return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "Payload exceeds maximum size")
    }
    
    // Use body for signature verification
    if err := service.VerifySignature(config.Secret, signatureHeader, body, timestamp); err != nil {
        return echo.NewHTTPError(http.StatusUnauthorized, "Invalid signature")
    }
    
    // Use same body for storage
    delivery := &InboundWebhookDelivery{
        ConfigID: config.ID,
        Payload:  body,  // Same []byte
        // ...
    }
}
```

---

## Decision 4: Per-Provider Signature Formats

**Problem**: Each provider (Stripe, GitHub, Slack, Custom) uses a different signature header format and signed payload structure. How to handle this without code duplication?

**Provider Formats**:

| Provider | Header | Format | Signed Payload |
|----------|--------|--------|----------------|
| Stripe | `Stripe-Signature` | `t=<unix_ts>,v1=<hex>` | `"{ts}.{body}"` |
| GitHub | `X-Hub-Signature-256` | `sha256=<hex>` | raw body |
| Slack | `X-Slack-Signature` | `v0=<hex>` | `v0:{ts}:{body}` |
| Custom | Configurable (default `X-Signature`) | `sha256=<hex>` | raw body |

**Decision**: **Per-provider verification functions with unified interface**

**Rationale**:
- Each provider has distinct parsing logic — cannot unify without complex abstraction
- Strategy pattern: `VerifySignature(provider, secret, signatureHeader, body, timestamp)` dispatches to provider-specific function
- All providers use HMAC-SHA256 — only the signed payload format differs
- Custom provider uses GitHub-compatible format (simplest to implement)

**Implementation**:
```go
func VerifySignature(provider, secret, signatureHeader string, body []byte, timestamp int64) error {
    switch provider {
    case "stripe":
        return verifyStripeSignature(secret, signatureHeader, body, timestamp)
    case "github":
        return verifyGitHubSignature(secret, signatureHeader, body)
    case "slack":
        return verifySlackSignature(secret, signatureHeader, body, timestamp)
    case "custom":
        return verifyCustomSignature(secret, signatureHeader, body)
    default:
        return errors.New("unknown provider")
    }
}

func verifyStripeSignature(secret, signatureHeader string, body []byte, timestamp int64) error {
    // Parse t=<ts>,v1=<hex>
    parts := strings.Split(signatureHeader, ",")
    var tsStr, v1Hex string
    for _, part := range parts {
        if strings.HasPrefix(part, "t=") {
            tsStr = strings.TrimPrefix(part, "t=")
        } else if strings.HasPrefix(part, "v1=") {
            v1Hex = strings.TrimPrefix(part, "v1=")
        }
    }
    
    // Verify timestamp tolerance
    ts, err := strconv.ParseInt(tsStr, 10, 64)
    if err != nil {
        return errors.New("invalid timestamp")
    }
    if time.Now().Unix()-ts > 300 {  // 5 minutes
        return errors.New("timestamp too old")
    }
    
    // Compute HMAC over "{ts}.{body}"
    payload := fmt.Sprintf("%d.%s", ts, string(body))
    computedSig := computeHMAC(secret, payload)
    
    // CRIT-1: Use hmac.Equal for constant-time comparison
    providedSig, err := hex.DecodeString(v1Hex)
    if err != nil {
        return errors.New("invalid signature format")
    }
    if !hmac.Equal(computedSig, providedSig) {
        return errors.New("signature mismatch")
    }
    return nil
}

func verifyGitHubSignature(secret, signatureHeader string, body []byte) error {
    // Parse sha256=<hex>
    if !strings.HasPrefix(signatureHeader, "sha256=") {
        return errors.New("invalid signature format")
    }
    v1Hex := strings.TrimPrefix(signatureHeader, "sha256=")
    
    // Compute HMAC over raw body
    computedSig := computeHMAC(secret, body)
    
    // CRIT-1: Use hmac.Equal
    providedSig, err := hex.DecodeString(v1Hex)
    if err != nil {
        return errors.New("invalid signature format")
    }
    if !hmac.Equal(computedSig, providedSig) {
        return errors.New("signature mismatch")
    }
    return nil
}

func verifySlackSignature(secret, signatureHeader string, body []byte, timestamp int64) error {
    // Parse v0=<hex>
    if !strings.HasPrefix(signatureHeader, "v0=") {
        return errors.New("invalid signature format")
    }
    v0Hex := strings.TrimPrefix(signatureHeader, "v0=")
    
    // Compute HMAC over "v0:{ts}:{body}"
    payload := fmt.Sprintf("v0:%d:%s", timestamp, string(body))
    computedSig := computeHMAC(secret, payload)
    
    // CRIT-1: Use hmac.Equal
    providedSig, err := hex.DecodeString(v0Hex)
    if err != nil {
        return errors.New("invalid signature format")
    }
    if !hmac.Equal(computedSig, providedSig) {
        return errors.New("signature mismatch")
    }
    return nil
}

func verifyCustomSignature(secret, signatureHeader string, body []byte) error {
    // LOW-1: Custom provider uses sha256=<hex> format (same as GitHub)
    return verifyGitHubSignature(secret, signatureHeader, body)
}

func computeHMAC(secret string, payload interface{}) []byte {
    var data []byte
    switch v := payload.(type) {
    case string:
        data = []byte(v)
    case []byte:
        data = v
    }
    h := hmac.New(sha256.New, []byte(secret))
    h.Write(data)
    return h.Sum(nil)
}
```

---

## Decision 5: Signature Header Validation (HIGH-2)

**Problem**: How to prevent signature header confusion attacks where an attacker sends a request with a signature header for a different provider?

**Options**:
1. Accept any signature header format — vulnerable to confusion attacks
2. Verify ONLY the header matching config's provider — secure, explicit
3. Try all providers until one matches — slow, ambiguous

**Decision**: **Verify ONLY the header matching config's provider; reject if expected header missing** (Option 2)

**Rationale**:
- Each provider expects a specific header name (Stripe: `Stripe-Signature`, GitHub: `X-Hub-Signature-256`, etc.)
- Accepting a different header format could lead to false positives
- Explicit validation makes the contract clear

**Implementation**:
```go
func getExpectedHeader(provider string) string {
    switch provider {
    case "stripe":
        return "Stripe-Signature"
    case "github":
        return "X-Hub-Signature-256"
    case "slack":
        return "X-Slack-Signature"
    case "custom":
        return "X-Signature"  // Configurable, but this is default
    default:
        return ""
    }
}

// In handler:
expectedHeader := getExpectedHeader(config.Provider)
signatureHeader := c.Request().Header.Get(expectedHeader)
if signatureHeader == "" {
    return echo.NewHTTPError(http.StatusUnauthorized, fmt.Sprintf("Missing %s header", expectedHeader))
}
```

---

## Decision 6: Secret Rotation Grace Period (HIGH-3)

**Problem**: How to handle secret rotation without breaking in-flight webhooks or requiring immediate provider-side updates?

**Options**:
1. Immediate swap — breaks existing webhooks until provider updates
2. Store previous_secret + grace period — allows smooth transition
3. Versioned secrets with key_id — complex, overkill for this use case

**Decision**: **Store `PreviousSecret` + `SecretRotatedAt` for grace period verification** (Option 2)

**Rationale**:
- Providers may take time to update their webhook secret configuration
- Grace period (default 24 hours) allows both old and new secrets to work
- After grace period expires, only new secret is valid
- Matches Stripe's secret rotation pattern

**Implementation**:
```go
type InboundWebhookConfig struct {
    Secret          string       `gorm:"size:255;not null" json:"-"`
    PreviousSecret  string       `gorm:"size:255" json:"-"`
    SecretRotatedAt *time.Time   `gorm:"type:timestamptz" json:"-"`
}

func VerifySignatureWithRotation(config *InboundWebhookConfig, signatureHeader, body []byte, timestamp int64) error {
    // Try current secret first
    if err := VerifySignature(config.Provider, config.Secret, signatureHeader, body, timestamp); err == nil {
        return nil
    }
    
    // Try previous secret if within grace period (24 hours)
    if config.PreviousSecret != "" && config.SecretRotatedAt != nil {
        if time.Since(*config.SecretRotatedAt) < 24*time.Hour {
            if err := VerifySignature(config.Provider, config.PreviousSecret, signatureHeader, body, timestamp); err == nil {
                return nil
            }
        }
    }
    
    return errors.New("signature verification failed")
}

// On secret rotation (UpdateConfig):
func UpdateConfig(ctx context.Context, id uuid.UUID, dto UpdateDTO) (*InboundWebhookConfig, error) {
    config, err := repo.FindByID(ctx, id)
    if err != nil {
        return nil, err
    }
    
    // Store old secret as previous
    config.PreviousSecret = config.Secret
    now := time.Now()
    config.SecretRotatedAt = &now
    
    // Generate new secret
    config.Secret = GenerateSecret()
    
    return repo.Update(ctx, config)
}
```

---

## Decision 7: Rate Limiting Strategy (HIGH-1)

**Problem**: How to prevent abuse of the public ingestion endpoint (`POST /webhooks/inbound/:path`) without JWT authentication?

**Options**:
1. No rate limiting — vulnerable to DDoS
2. Per-IP rate limiting via Redis sliding window — fair, scalable
3. Per-path rate limiting — doesn't prevent single-IP abuse
4. Global rate limiting — too restrictive for multi-tenant

**Decision**: **Per-IP rate limiting via Redis sliding window** (Option 2)

**Rationale**:
- Public endpoint has no JWT — IP is the only identifier
- Redis-based sliding window is accurate, scalable across instances
- Existing project uses Redis for rate limiting (reuse infrastructure)
- Default: 100 requests per minute per IP

**Implementation**:
```go
type InboundWebhookRateLimiter struct {
    redis *redis.Client
    limit int64         // Max requests per window
    window time.Duration // Window duration (default 1 minute)
}

func (rl *InboundWebhookRateLimiter) Allow(ip string) (bool, int64, error) {
    key := fmt.Sprintf("ratelimit:inbound:%s", ip)
    now := time.Now().UnixNano()
    windowStart := now - rl.window.Nanoseconds()
    
    // Lua script for atomic sliding window
    script := `
    local key = KEYS[1]
    local now = ARGV[1]
    local windowStart = ARGV[2]
    local limit = tonumber(ARGV[3])
    
    -- Remove old entries outside window
    redis.call('ZREMRANGEBYSCORE', key, '-inf', windowStart)
    
    -- Count current requests in window
    local count = redis.call('ZCARD', key)
    if count >= limit then
        -- Return TTL until oldest entry expires
        local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
        local retryAfter = math.ceil((tonumber(oldest[2]) + tonumber(ARGV[4]) - tonumber(now)) / 1000000000)
        return {0, retryAfter}
    end
    
    -- Add current request
    redis.call('ZADD', key, now, now)
    redis.call('EXPIRE', key, math.ceil(tonumber(ARGV[4])))
    
    return {1, 0}
    `
    
    result, err := rl.redis.Eval(ctx, script, []string{key}, 
        strconv.FormatInt(now, 10),
        strconv.FormatInt(windowStart, 10),
        strconv.FormatInt(rl.limit, 10),
        strconv.FormatInt(int64(rl.window.Seconds()), 10),
    ).Result()
    
    if err != nil {
        return true, 0, nil  // Fail open on Redis errors
    }
    
    resultArr := result.([]interface{})
    allowed := resultArr[0].(int64) == 1
    retryAfter := resultArr[1].(int64)
    
    return allowed, retryAfter, nil
}
```

---

## Decision 8: Header Allowlist for Storage (MED-2)

**Problem**: Which HTTP headers should be stored in `InboundWebhookDelivery.Headers`? Storing all headers could leak sensitive data.

**Options**:
1. Store all headers — may include Authorization, Cookie, X-Forwarded-For (security risk)
2. Allowlist approach — only store known-safe headers
3. Blocklist approach — exclude known-dangerous headers — error-prone

**Decision**: **Allowlist approach: only store Content-Type, signature headers, GitHub delivery/event IDs, request ID** (Option 2)

**Rationale**:
- Authorization, Cookie, X-Forwarded-For should never be stored (security/privacy)
- Allowlist is explicit, auditable, safe
- Store only headers needed for debugging and replay

**Allowlist**:
- `Content-Type` — payload format
- `Stripe-Signature` — for verification debugging
- `X-Hub-Signature-256` — for verification debugging
- `X-GitHub-Delivery` — unique event ID for deduplication
- `X-GitHub-Event` — event type (alternative to payload parsing)
- `X-Slack-Signature` — for verification debugging
- `X-Slack-Request-Timestamp` — timestamp for verification debugging
- `X-Request-ID` — correlation ID for tracing
- `User-Agent` — provider identification

**Implementation**:
```go
var allowedHeaders = map[string]bool{
    "Content-Type":          true,
    "Stripe-Signature":      true,
    "X-Hub-Signature-256":   true,
    "X-GitHub-Delivery":     true,
    "X-GitHub-Event":        true,
    "X-Slack-Signature":     true,
    "X-Slack-Request-Timestamp": true,
    "X-Request-ID":          true,
    "User-Agent":            true,
}

func filterHeaders(h http.Header) map[string]string {
    result := make(map[string]string)
    for key, values := range h {
        if allowedHeaders[key] && len(values) > 0 {
            result[key] = values[0]  // Take first value
        }
    }
    return result
}
```

---

## Decision 9: ProviderEventTypeExtractor (MED-1)

**Problem**: How to extract event type from provider-specific payload/header formats?

**Provider Formats**:
- Stripe: `body.type` (JSON field)
- GitHub: `X-GitHub-Event` header
- Slack: `body.type` (JSON field)
- Custom: Configurable (default: `body.type`)

**Decision**: **Interface with per-provider implementations**

**Implementation**:
```go
type ProviderEventTypeExtractor interface {
    ExtractEventType(headers http.Header, body []byte) string
}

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

type GitHubEventExtractor struct{}
func (e GitHubEventExtractor) ExtractEventType(headers http.Header, body []byte) string {
    if event := headers.Get("X-GitHub-Event"); event != "" {
        return event
    }
    return "unknown"
}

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

type CustomEventExtractor struct {
    HeaderName string  // Configurable header name
}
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
```

---

## Decision 10: Error Sanitization (FR-020)

**Problem**: How to prevent leaking internal details (connection strings, stack traces) in delivery error messages?

**Decision**: **Reuse `sanitizeErrorMessage()` pattern from `detailed_health.go`**

**Implementation**:
```go
// From internal/service/detailed_health.go
func sanitizeErrorMessage(err error) string {
    if err == nil {
        return ""
    }
    
    msg := err.Error()
    
    // Classified error strings - never return raw err.Error()
    switch {
    case strings.Contains(msg, "connection refused"):
        return "Connection failed"
    case strings.Contains(msg, "timeout"):
        return "Request timed out"
    case strings.Contains(msg, "postgres://"):
        return "Database error"
    case strings.Contains(msg, "redis://"):
        return "Cache error"
    case strings.Contains(msg, "panic"):
        return "Internal processing error"
    default:
        // Truncate to 256 chars, remove newlines
        sanitized := strings.ReplaceAll(msg, "\n", " ")
        if len(sanitized) > 256 {
            sanitized = sanitized[:256]
        }
        return sanitized
    }
}
```

---

## Summary of Metis Risk Resolutions

| Risk | Resolution | Location |
|------|------------|----------|
| CRIT-1 | `hmac.Equal()` for all comparisons | `inbound_webhook_signature.go` |
| CRIT-2 | Secret in plaintext with `json:"-"` | `inbound_webhook_config.go` |
| CRIT-3 | Buffer body once via `io.LimitReader` | `inbound_webhook.go` (Ingest) |
| CRIT-4 | Never trust Content-Length | `inbound_webhook.go` (Ingest) |
| HIGH-1 | Per-IP Redis rate limiting | `inbound_webhook_rate_limit.go` |
| HIGH-2 | Verify only provider's expected header | `inbound_webhook_signature.go` |
| HIGH-3 | PreviousSecret + grace period | `inbound_webhook_config.go` |
| HIGH-4 | Retention reaper cleans orphans | `inbound_webhook_worker.go` |
| MED-1 | ProviderEventTypeExtractor interface | `inbound_webhook_events.go` |
| MED-2 | Header allowlist for storage | `inbound_webhook.go` |
| MED-3 | Service does NOT hold enforcer | `inbound_webhook.go` |
| LOW-1 | Custom uses `sha256=<hex>` | `inbound_webhook_signature.go` |
| LOW-2 | WorkerHealth + SetEventBus | `inbound_webhook_worker.go` |
