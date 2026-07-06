# API Contract: Inbound Webhook Processing

**Date**: 2026-07-06 | **Feature**: 029-inbound-webhooks | **Status**: Complete

## Overview

This document defines the HTTP API contract for inbound webhook processing. Two route groups:
- **Public Ingestion** (`POST /webhooks/inbound/:path`) — no JWT, signature verification IS auth
- **Admin Management** (`/api/v1/inbound-webhooks/*`) — JWT + RBAC required

---

## Public Ingestion Endpoint

### POST /webhooks/inbound/:path

**Purpose**: Receive and verify inbound webhooks from third-party services.

**Authentication**: None (public endpoint). Signature header IS the authentication.

**Rate Limiting**: Per-IP sliding window (default: 100 requests/minute).

**Request**:
- **Path Parameter**: `path` — endpoint path (e.g., `stripe-payments`)
- **Headers**: Provider-specific signature header (see below)
- **Body**: Raw webhook payload (max 1MB)

**Provider-Specific Headers**:

| Provider | Signature Header | Additional Headers |
|----------|------------------|-------------------|
| Stripe | `Stripe-Signature` | — |
| GitHub | `X-Hub-Signature-256` | `X-GitHub-Delivery`, `X-GitHub-Event` |
| Slack | `X-Slack-Signature` | `X-Slack-Request-Timestamp` |
| Custom | `X-Signature` (configurable) | — |

**Response Codes**:

| Code | Condition | Response Body |
|------|-----------|---------------|
| 200 | Valid signature, accepted | `{"data": {"id": "<delivery_id>", "status": "pending"}}` |
| 401 | Invalid/missing signature | `{"error": {"code": "UNAUTHORIZED", "message": "Invalid signature"}}` |
| 404 | No config found for path | `{"error": {"code": "NOT_FOUND", "message": "Webhook endpoint not found"}}` |
| 413 | Payload exceeds 1MB | `{"error": {"code": "REQUEST_ENTITY_TOO_LARGE", "message": "Payload exceeds maximum size"}}` |
| 429 | Rate limit exceeded | `{"error": {"code": "TOO_MANY_REQUESTS", "message": "Rate limit exceeded"}, "meta": {"retry_after": 60}}` |
| 405 | Wrong HTTP method | `{"error": {"code": "METHOD_NOT_ALLOWED", "message": "Method not allowed"}}` |

**Success Response**:
```json
{
  "data": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "status": "pending"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

**Error Response (401)**:
```json
{
  "error": {
    "code": "UNAUTHORIZED",
    "message": "Invalid signature"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

**Error Response (429)**:
```json
{
  "error": {
    "code": "TOO_MANY_REQUESTS",
    "message": "Rate limit exceeded"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z",
    "retry_after": 60
  }
}
```

**Example (Stripe)**:
```bash
curl -X POST http://localhost:8080/webhooks/inbound/stripe-payments \
  -H "Content-Type: application/json" \
  -H "Stripe-Signature: t=1720260000,v1=abc123..." \
  -d '{"id":"evt_123","type":"invoice.paid","data":{"object":{}}}'
```

**Example (GitHub)**:
```bash
curl -X POST http://localhost:8080/webhooks/inbound/github-events \
  -H "Content-Type: application/json" \
  -H "X-Hub-Signature-256: sha256=abc123..." \
  -H "X-GitHub-Delivery: abc-123-def" \
  -H "X-GitHub-Event: push" \
  -d '{"ref":"refs/heads/main","head_commit":{}}'
```

---

## Admin Management Endpoints

All admin endpoints require:
- **JWT Authentication**: `Authorization: Bearer <token>`
- **RBAC Permission**: `inbound_webhook:view` or `inbound_webhook:manage`
- **Optional Organization Scope**: `X-Organization-ID: <org_id>`

---

### List Inbound Webhook Configs

**GET /api/v1/inbound-webhooks**

**Permission**: `inbound_webhook:view`

**Query Parameters**:
- `page` (int, default: 1) — page number
- `page_size` (int, default: 20, max: 100) — items per page
- `active` (bool, optional) — filter by active status
- `provider` (string, optional) — filter by provider (`stripe`, `github`, `slack`, `custom`)

**Response**: 200 OK
```json
{
  "data": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "organization_id": "660e8400-e29b-41d4-a716-446655440001",
      "name": "Stripe Payments",
      "provider": "stripe",
      "endpoint_path": "stripe-payments",
      "signature_header": null,
      "events": ["invoice.paid", "invoice.payment_failed"],
      "active": true,
      "created_at": "2026-07-06T10:00:00Z",
      "updated_at": "2026-07-06T10:00:00Z"
    }
  ],
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z",
    "page": 1,
    "page_size": 20,
    "total": 1
  }
}
```

---

### Create Inbound Webhook Config

**POST /api/v1/inbound-webhooks**

**Permission**: `inbound_webhook:manage`

**Request Body**:
```json
{
  "name": "Stripe Payments",
  "provider": "stripe",
  "events": ["invoice.paid", "invoice.payment_failed"],
  "active": true,
  "organization_id": "660e8400-e29b-41d4-a716-446655440001"
}
```

**Validation**:
- `name`: required, 1-255 chars
- `provider`: required, one of `stripe`, `github`, `slack`, `custom`
- `events`: optional, array of strings (empty = all events)
- `active`: optional, default `true`
- `organization_id`: optional (NULL = global)
- `signature_header`: optional, required for `custom` provider

**Response**: 201 Created
```json
{
  "data": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "organization_id": "660e8400-e29b-41d4-a716-446655440001",
    "name": "Stripe Payments",
    "provider": "stripe",
    "secret": "whsec_abc123...",  // Only returned on creation
    "endpoint_path": "stripe-payments",
    "signature_header": null,
    "events": ["invoice.paid", "invoice.payment_failed"],
    "active": true,
    "created_at": "2026-07-06T10:00:00Z",
    "updated_at": "2026-07-06T10:00:00Z"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

**Error Response (400)**:
```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Validation failed",
    "details": [
      {"field": "provider", "message": "must be one of: stripe, github, slack, custom"}
    ]
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

---

### Get Inbound Webhook Config

**GET /api/v1/inbound-webhooks/:id**

**Permission**: `inbound_webhook:view`

**Response**: 200 OK
```json
{
  "data": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "organization_id": "660e8400-e29b-41d4-a716-446655440001",
    "name": "Stripe Payments",
    "provider": "stripe",
    "endpoint_path": "stripe-payments",
    "signature_header": null,
    "events": ["invoice.paid", "invoice.payment_failed"],
    "active": true,
    "created_at": "2026-07-06T10:00:00Z",
    "updated_at": "2026-07-06T10:00:00Z"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

**Error Response (404)**:
```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "Webhook config not found"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

---

### Update Inbound Webhook Config

**PUT /api/v1/inbound-webhooks/:id**

**Permission**: `inbound_webhook:manage`

**Request Body** (all fields optional):
```json
{
  "name": "Stripe Payments (Updated)",
  "events": ["invoice.paid"],
  "active": false
}
```

**Response**: 200 OK
```json
{
  "data": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "organization_id": "660e8400-e29b-41d4-a716-446655440001",
    "name": "Stripe Payments (Updated)",
    "provider": "stripe",
    "endpoint_path": "stripe-payments",
    "signature_header": null,
    "events": ["invoice.paid"],
    "active": false,
    "created_at": "2026-07-06T10:00:00Z",
    "updated_at": "2026-07-06T11:00:00Z"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T11:00:00Z"
  }
}
```

---

### Rotate Secret

**POST /api/v1/inbound-webhooks/:id/rotate-secret**

**Permission**: `inbound_webhook:manage`

**Purpose**: Generate a new secret. Old secret remains valid for 24 hours (grace period).

**Request Body**: None

**Response**: 200 OK
```json
{
  "data": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "organization_id": "660e8400-e29b-41d4-a716-446655440001",
    "name": "Stripe Payments",
    "provider": "stripe",
    "secret": "whsec_new123...",  // New secret returned
    "endpoint_path": "stripe-payments",
    "signature_header": null,
    "events": ["invoice.paid"],
    "active": true,
    "created_at": "2026-07-06T10:00:00Z",
    "updated_at": "2026-07-06T12:00:00Z"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T12:00:00Z"
  }
}
```

---

### Delete Inbound Webhook Config

**DELETE /api/v1/inbound-webhooks/:id**

**Permission**: `inbound_webhook:manage`

**Purpose**: Soft-delete the config. Existing deliveries remain (cleaned by retention reaper).

**Response**: 204 No Content

**Error Response (404)**:
```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "Webhook config not found"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

---

### List Deliveries

**GET /api/v1/inbound-webhooks/:id/deliveries**

**Permission**: `inbound_webhook:view`

**Query Parameters**:
- `page` (int, default: 1) — page number
- `page_size` (int, default: 20, max: 100) — items per page
- `status` (string, optional) — filter by status (`pending`, `processing`, `completed`, `failed`)

**Response**: 200 OK
```json
{
  "data": [
    {
      "id": "750e8400-e29b-41d4-a716-446655440002",
      "config_id": "550e8400-e29b-41d4-a716-446655440000",
      "provider": "stripe",
      "event_type": "invoice.paid",
      "payload": {"id": "evt_123", "type": "invoice.paid"},
      "headers": {
        "Content-Type": "application/json",
        "Stripe-Signature": "t=1720260000,v1=abc123..."
      },
      "status": "completed",
      "attempts": 1,
      "error": null,
      "next_retry_at": null,
      "processed_at": "2026-07-06T10:01:00Z",
      "created_at": "2026-07-06T10:00:00Z"
    }
  ],
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z",
    "page": 1,
    "page_size": 20,
    "total": 1
  }
}
```

---

### Get Delivery

**GET /api/v1/inbound-webhooks/deliveries/:id**

**Permission**: `inbound_webhook:view`

**Response**: 200 OK
```json
{
  "data": {
    "id": "750e8400-e29b-41d4-a716-446655440002",
    "config_id": "550e8400-e29b-41d4-a716-446655440000",
    "provider": "stripe",
    "event_type": "invoice.paid",
    "payload": {"id": "evt_123", "type": "invoice.paid"},
    "headers": {
      "Content-Type": "application/json",
      "Stripe-Signature": "t=1720260000,v1=abc123..."
    },
    "status": "completed",
    "attempts": 1,
    "error": null,
    "next_retry_at": null,
    "processed_at": "2026-07-06T10:01:00Z",
    "created_at": "2026-07-06T10:00:00Z"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:00:00Z"
  }
}
```

---

### Replay Delivery

**POST /api/v1/inbound-webhooks/deliveries/:id/replay**

**Permission**: `inbound_webhook:manage`

**Purpose**: Reset a failed delivery to `pending` status for reprocessing.

**Request Body**: None

**Response**: 200 OK
```json
{
  "data": {
    "id": "750e8400-e29b-41d4-a716-446655440002",
    "config_id": "550e8400-e29b-41d4-a716-446655440000",
    "provider": "stripe",
    "event_type": "invoice.paid",
    "status": "pending",
    "attempts": 2,
    "error": null,
    "next_retry_at": null,
    "processed_at": null,
    "created_at": "2026-07-06T10:00:00Z"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:05:00Z"
  }
}
```

**Error Response (409)**:
```json
{
  "error": {
    "code": "CONFLICT",
    "message": "Cannot replay delivery in 'pending' or 'processing' status"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:05:00Z"
  }
}
```

---

## Error Codes

| Code | HTTP Status | Description |
|------|-------------|-------------|
| `UNAUTHORIZED` | 401 | Invalid or missing signature |
| `FORBIDDEN` | 403 | Missing required permission |
| `NOT_FOUND` | 404 | Config or delivery not found |
| `VALIDATION_ERROR` | 400 | Request validation failed |
| `CONFLICT` | 409 | Replay conflict (wrong status) |
| `REQUEST_ENTITY_TOO_LARGE` | 413 | Payload exceeds 1MB |
| `TOO_MANY_REQUESTS` | 429 | Rate limit exceeded |
| `METHOD_NOT_ALLOWED` | 405 | Wrong HTTP method |
| `INTERNAL_ERROR` | 500 | Internal server error |

---

## Middleware Chain

### Public Ingestion (`POST /webhooks/inbound/:path`)

```
Request → Recover → RateLimit (per-IP) → VerifySignature → Handler
```

1. **Recover** — panic recovery
2. **RateLimit** — per-IP sliding window (Redis)
3. **VerifySignature** — provider-specific signature verification
4. **Handler** — ingest, store, queue

### Admin Management (`/api/v1/inbound-webhooks/*`)

```
Request → Recover → RequestID → CORS → JWT → RequirePermission → Audit → Handler
```

1. **Recover** — panic recovery
2. **RequestID** — inject X-Request-ID
3. **CORS** — cross-origin headers
4. **JWT** — authenticate token
5. **RequirePermission** — RBAC check (`inbound_webhook:view` or `inbound_webhook:manage`)
6. **Audit** — audit log on mutations (POST, PUT, DELETE)
7. **Handler** — CRUD operation

---

## Permission Matrix

| Endpoint | Permission | Method |
|----------|------------|--------|
| `POST /webhooks/inbound/:path` | None (public) | POST |
| `GET /api/v1/inbound-webhooks` | `inbound_webhook:view` | GET |
| `POST /api/v1/inbound-webhooks` | `inbound_webhook:manage` | POST |
| `GET /api/v1/inbound-webhooks/:id` | `inbound_webhook:view` | GET |
| `PUT /api/v1/inbound-webhooks/:id` | `inbound_webhook:manage` | PUT |
| `POST /api/v1/inbound-webhooks/:id/rotate-secret` | `inbound_webhook:manage` | POST |
| `DELETE /api/v1/inbound-webhooks/:id` | `inbound_webhook:manage` | DELETE |
| `GET /api/v1/inbound-webhooks/:id/deliveries` | `inbound_webhook:view` | GET |
| `GET /api/v1/inbound-webhooks/deliveries/:id` | `inbound_webhook:view` | GET |
| `POST /api/v1/inbound-webhooks/deliveries/:id/replay` | `inbound_webhook:manage` | POST |

---

## Audit Log Events

| Action | Endpoint | Event Type |
|--------|----------|------------|
| Create config | `POST /api/v1/inbound-webhooks` | `inbound_webhook_config.created` |
| Update config | `PUT /api/v1/inbound-webhooks/:id` | `inbound_webhook_config.updated` |
| Rotate secret | `POST /api/v1/inbound-webhooks/:id/rotate-secret` | `inbound_webhook_config.secret_rotated` |
| Delete config | `DELETE /api/v1/inbound-webhooks/:id` | `inbound_webhook_config.deleted` |
| Replay delivery | `POST /api/v1/inbound-webhooks/deliveries/:id/replay` | `inbound_webhook_delivery.replayed` |

**Audit Log Payload**:
```json
{
  "action": "inbound_webhook_config.created",
  "resource_type": "inbound_webhook_config",
  "resource_id": "550e8400-e29b-41d4-a716-446655440000",
  "actor_id": "user-uuid",
  "organization_id": "org-uuid",
  "before": null,
  "after": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "name": "Stripe Payments",
    "provider": "stripe",
    "endpoint_path": "stripe-payments"
  },
  "timestamp": "2026-07-06T10:00:00Z"
}
```
