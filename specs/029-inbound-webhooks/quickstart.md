# Quickstart: Inbound Webhook Processing

**Date**: 2026-07-06 | **Feature**: 029-inbound-webhooks | **Status**: Complete

## Overview

This guide shows how to receive and process inbound webhooks from third-party services (Stripe, GitHub, Slack, custom providers). The system provides:
- **Public ingestion endpoint** — `POST /webhooks/inbound/:path` (signature verification IS auth)
- **Admin management API** — `/api/v1/inbound-webhooks/*` (JWT + RBAC required)
- **Async processing** — background worker with retry logic
- **EventBus integration** — downstream services can react to inbound events

---

## Prerequisites

1. **Running API** — `make serve` or Docker deployment
2. **Admin JWT token** — for management endpoints
3. **Database migrated** — `make migrate` (migration `000035_inbound_webhooks`)
4. **Permissions synced** — `go run ./cmd/api permission:sync`

---

## Step 1: Create an Inbound Webhook Config

Create a config for your provider. The response includes a **secret** — save it securely.

### Stripe Example

```bash
curl -X POST http://localhost:8080/api/v1/inbound-webhooks \
  -H "Authorization: Bearer <your-jwt-token>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Stripe Payments",
    "provider": "stripe",
    "events": ["invoice.paid", "invoice.payment_failed"],
    "active": true
  }'
```

**Response**:
```json
{
  "data": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "Stripe Payments",
    "provider": "stripe",
    "secret": "whsec_abc123def456...",  // ⚠️ Save this!
    "endpoint_path": "stripe-payments",
    "events": ["invoice.paid", "invoice.payment_failed"],
    "active": true,
    "created_at": "2026-07-06T10:00:00Z"
  }
}
```

### GitHub Example

```bash
curl -X POST http://localhost:8080/api/v1/inbound-webhooks \
  -H "Authorization: Bearer <your-jwt-token>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "GitHub Events",
    "provider": "github",
    "events": ["push", "pull_request"],
    "active": true
  }'
```

### Custom Provider Example

```bash
curl -X POST http://localhost:8080/api/v1/inbound-webhooks \
  -H "Authorization: Bearer <your-jwt-token>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Custom Webhook",
    "provider": "custom",
    "signature_header": "X-My-Signature",
    "events": ["user.created"],
    "active": true
  }'
```

---

## Step 2: Configure the Third-Party Service

Register the ingestion endpoint URL with your provider.

### Stripe Dashboard

1. Go to **Developers → Webhooks → Add endpoint**
2. **Endpoint URL**: `https://your-api.com/webhooks/inbound/stripe-payments`
3. **Events to listen**: `invoice.paid`, `invoice.payment_failed`
4. **API version**: latest stable
5. Click **Add endpoint**

### GitHub Repository Settings

1. Go to **Settings → Webhooks → Add webhook**
2. **Payload URL**: `https://your-api.com/webhooks/inbound/github-events`
3. **Content type**: `application/json`
4. **Secret**: `<the secret from Step 1>`
5. **Events**: Choose specific events or "Just the push event"
6. Click **Add webhook**

### Slack App Settings

1. Go to **Your Apps → Select App → Event Subscriptions**
2. **Request URL**: `https://your-api.com/webhooks/inbound/slack-events`
3. **Subscribe to bot events**: Add events you want
4. **Reinstall App** to apply changes

---

## Step 3: Test the Ingestion Endpoint

### Test with Stripe CLI (Recommended)

```bash
# Forward Stripe events to your local endpoint
stripe listen --forward-to localhost:8080/webhooks/inbound/stripe-payments

# Trigger a test event
stripe trigger invoice.paid
```

### Test with curl (Manual Signature)

**Stripe Format**:
```bash
# Generate signature (you need the secret and current timestamp)
TIMESTAMP=$(date +%s)
PAYLOAD='{"id":"evt_test","type":"invoice.paid"}'
SECRET="whsec_abc123..."
SIGNATURE=$(echo -n "${TIMESTAMP}.${PAYLOAD}" | openssl dgst -sha256 -hmac "${SECRET}" | awk '{print $2}')

curl -X POST http://localhost:8080/webhooks/inbound/stripe-payments \
  -H "Content-Type: application/json" \
  -H "Stripe-Signature: t=${TIMESTAMP},v1=${SIGNATURE}" \
  -d "${PAYLOAD}"
```

**GitHub Format**:
```bash
PAYLOAD='{"ref":"refs/heads/main","head_commit":{"message":"test"}}'
SECRET="whsec_abc123..."
SIGNATURE=$(echo -n "${PAYLOAD}" | openssl dgst -sha256 -hmac "${SECRET}" | awk '{print $2}')

curl -X POST http://localhost:8080/webhooks/inbound/github-events \
  -H "Content-Type: application/json" \
  -H "X-Hub-Signature-256: sha256=${SIGNATURE}" \
  -H "X-GitHub-Delivery: test-123" \
  -H "X-GitHub-Event: push" \
  -d "${PAYLOAD}"
```

**Slack Format**:
```bash
TIMESTAMP=$(date +%s)
PAYLOAD='{"type":"event_callback","event":{"type":"message"}}'
SECRET="whsec_abc123..."
SIGNATURE=$(echo -n "v0:${TIMESTAMP}:${PAYLOAD}" | openssl dgst -sha256 -hmac "${SECRET}" | awk '{print $2}')

curl -X POST http://localhost:8080/webhooks/inbound/slack-events \
  -H "Content-Type: application/json" \
  -H "X-Slack-Signature: v0=${SIGNATURE}" \
  -H "X-Slack-Request-Timestamp: ${TIMESTAMP}" \
  -d "${PAYLOAD}"
```

---

## Step 4: Verify Delivery Status

Check that the webhook was received and processed.

### List Deliveries for a Config

```bash
curl -X GET "http://localhost:8080/api/v1/inbound-webhooks/550e8400-e29b-41d4-a716-446655440000/deliveries" \
  -H "Authorization: Bearer <your-jwt-token>"
```

**Response**:
```json
{
  "data": [
    {
      "id": "750e8400-e29b-41d4-a716-446655440002",
      "config_id": "550e8400-e29b-41d4-a716-446655440000",
      "provider": "stripe",
      "event_type": "invoice.paid",
      "payload": {"id": "evt_test", "type": "invoice.paid"},
      "headers": {
        "Content-Type": "application/json",
        "Stripe-Signature": "t=1720260000,v1=abc123..."
      },
      "status": "completed",
      "attempts": 1,
      "error": null,
      "processed_at": "2026-07-06T10:01:00Z",
      "created_at": "2026-07-06T10:00:00Z"
    }
  ],
  "meta": {
    "page": 1,
    "page_size": 20,
    "total": 1
  }
}
```

### Get Single Delivery

```bash
curl -X GET "http://localhost:8080/api/v1/inbound-webhooks/deliveries/750e8400-e29b-41d4-a716-446655440002" \
  -H "Authorization: Bearer <your-jwt-token>"
```

---

## Step 5: Replay a Failed Delivery

If a delivery failed, you can replay it.

```bash
curl -X POST "http://localhost:8080/api/v1/inbound-webhooks/deliveries/750e8400-e29b-41d4-a716-446655440002/replay" \
  -H "Authorization: Bearer <your-jwt-token>"
```

**Response**:
```json
{
  "data": {
    "id": "750e8400-e29b-41d4-a716-446655440002",
    "status": "pending",
    "attempts": 2,
    "error": null,
    "processed_at": null
  }
}
```

---

## Step 6: Subscribe to EventBus Events (Optional)

Downstream services can react to inbound webhooks by subscribing to EventBus events.

**Event Type**: `inbound_webhook.received.<provider>`

**Example Event**:
```json
{
  "type": "inbound_webhook.received.stripe",
  "delivery_id": "750e8400-e29b-41d4-a716-446655440002",
  "provider": "stripe",
  "event_type": "invoice.paid",
  "payload": {"id": "evt_test", "type": "invoice.paid"},
  "org_id": "660e8400-e29b-41d4-a716-446655440001",
  "timestamp": "2026-07-06T10:01:00Z"
}
```

**Subscription Example** (in your service):
```go
eventBus.Subscribe(func(event domain.WebhookEvent) {
    if strings.HasPrefix(event.Type, "inbound_webhook.received.") {
        // Handle inbound webhook event
        log.Info("inbound webhook processed", slog.Any("event", event))
    }
})
```

---

## Step 7: Rotate Secret (Security Best Practice)

Rotate secrets periodically or if compromised.

```bash
curl -X POST "http://localhost:8080/api/v1/inbound-webhooks/550e8400-e29b-41d4-a716-446655440000/rotate-secret" \
  -H "Authorization: Bearer <your-jwt-token>"
```

**Response**:
```json
{
  "data": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "Stripe Payments",
    "provider": "stripe",
    "secret": "whsec_new456...",  // ⚠️ New secret
    "endpoint_path": "stripe-payments",
    "updated_at": "2026-07-06T12:00:00Z"
  }
}
```

**Important**: The old secret remains valid for 24 hours (grace period). Update your provider's webhook secret configuration within this window.

---

## Step 8: Monitor and Debug

### Check Config Status

```bash
curl -X GET "http://localhost:8080/api/v1/inbound-webhooks" \
  -H "Authorization: Bearer <your-jwt-token>" \
  -H "X-Organization-ID: <org-id-if-scoped>"
```

### Filter by Status

```bash
# List failed deliveries
curl -X GET "http://localhost:8080/api/v1/inbound-webhooks/550e8400-e29b-41d4-a716-446655440000/deliveries?status=failed" \
  -H "Authorization: Bearer <your-jwt-token>"
```

### Check Rate Limit Status

If you hit the rate limit (100 requests/minute per IP), you'll receive:

```json
{
  "error": {
    "code": "TOO_MANY_REQUESTS",
    "message": "Rate limit exceeded"
  },
  "meta": {
    "retry_after": 60
  }
}
```

Wait for the `retry_after` seconds before retrying.

---

## Troubleshooting

### 401 Unauthorized — Invalid Signature

**Symptoms**: All requests return 401.

**Causes**:
- Wrong secret (check you're using the secret from the create/rotate response)
- Timestamp too old (default: 5 minutes tolerance)
- Wrong signature format (check provider-specific format)

**Fix**:
1. Verify the secret matches what your provider has configured
2. Ensure your system clock is synchronized (NTP)
3. Check signature format matches provider spec

### 404 Not Found — Endpoint Not Found

**Symptoms**: Requests return 404.

**Causes**:
- No config exists for the `:path`
- Config is inactive (`active=false`)
- Config is soft-deleted

**Fix**:
1. Create a config with the matching `endpoint_path`
2. Ensure `active=true`
3. Check config isn't deleted

### 429 Too Many Requests — Rate Limit Exceeded

**Symptoms**: Requests return 429 after burst of traffic.

**Causes**:
- More than 100 requests per minute from same IP

**Fix**:
1. Wait for `retry_after` seconds
2. Implement exponential backoff on provider side (if they retry)
3. Contact support to increase limit if legitimate traffic

### Delivery Stuck in "processing" Status

**Symptoms**: Delivery never transitions to `completed` or `failed`.

**Causes**:
- Worker crashed during processing
- Processing took longer than stuck timeout (5 minutes)

**Fix**:
- The stuck-delivery reaper automatically resets stuck deliveries after 5 minutes
- Manually replay: `POST /api/v1/inbound-webhooks/deliveries/:id/replay`

### Delivery Failed After Max Retries

**Symptoms**: Delivery status is `failed` with `attempts=3`.

**Causes**:
- Payload parsing failed (malformed JSON)
- EventBus publish failed (Redis down)
- Processing logic threw an error

**Fix**:
1. Check the `error` field for sanitized error message
2. Inspect the `payload` field for malformed data
3. Replay after fixing the issue

---

## Configuration Reference

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `INBOUND_WEBHOOK_MAX_PAYLOAD_SIZE` | `1048576` (1MB) | Maximum payload size in bytes |
| `INBOUND_WEBHOOK_RETRY_MAX` | `3` | Maximum retry attempts |
| `INBOUND_WEBHOOK_RATE_LIMIT` | `100` | Max requests per minute per IP |
| `INBOUND_WEBHOOK_RATE_LIMIT_WINDOW` | `60` | Rate limit window in seconds |
| `INBOUND_WEBHOOK_RETENTION_DAYS` | `90` | Days to retain deliveries |
| `INBOUND_WEBHOOK_STUCK_TIMEOUT` | `300` (5min) | Seconds before stuck reaper resets |
| `INBOUND_WEBHOOK_REPLAY_TOLERANCE` | `300` (5min) | Seconds for timestamp tolerance |

### Signature Formats

| Provider | Header | Format | Signed Payload |
|----------|--------|--------|----------------|
| Stripe | `Stripe-Signature` | `t=<ts>,v1=<hex>` | `"{ts}.{body}"` |
| GitHub | `X-Hub-Signature-256` | `sha256=<hex>` | raw body |
| Slack | `X-Slack-Signature` | `v0=<hex>` | `v0:{ts}:{body}` |
| Custom | `X-Signature` (configurable) | `sha256=<hex>` | raw body |

---

## Next Steps

- **Monitor EventBus events** — downstream services can react to `inbound_webhook.received.<provider>`
- **Set up alerting** — monitor failed delivery rate
- **Review retention policy** — adjust `INBOUND_WEBHOOK_RETENTION_DAYS` based on compliance needs
- **Enable org scoping** — create org-scoped configs with `X-Organization-ID` header
