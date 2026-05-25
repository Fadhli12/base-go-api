# Circuit Breaker API Contract — v1

**Feature**: 026-circuit-breaker | **Date**: 2026-05-25

## Authentication

All endpoints require JWT authentication via `Authorization: Bearer <token>` header.

## Permissions

| Permission | Resource | Action | Endpoints |
|-----------|----------|--------|-----------|
| `circuit_breaker:view` | circuit_breaker | view | GET /circuit-breakers, GET /circuit-breakers/:name |
| `circuit_breaker:manage` | circuit_breaker | manage | POST /circuit-breakers/:name/reset |

## Endpoints

### List Circuit Breakers

```
GET /api/v1/circuit-breakers
```

**Permission**: `circuit_breaker:view`

**Response 200**:
```json
{
  "data": {
    "breakers": [
      {
        "name": "sendgrid",
        "state": "closed",
        "consecutive_failures": 0,
        "consecutive_successes": 0,
        "total_failures": 42,
        "total_successes": 100,
        "last_failure_at": "2026-05-25T10:00:00Z",
        "last_success_at": "2026-05-25T10:30:00Z",
        "last_state_change_at": "2026-05-25T09:00:00Z"
      },
      {
        "name": "ses",
        "state": "open",
        "consecutive_failures": 5,
        "consecutive_successes": 0,
        "total_failures": 15,
        "total_successes": 80,
        "last_failure_at": "2026-05-25T10:05:00Z",
        "last_success_at": "2026-05-25T09:55:00Z",
        "last_state_change_at": "2026-05-25T10:05:00Z"
      }
    ]
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-05-25T10:30:00Z",
    "api_version": "1.0.0"
  }
}
```

---

### Get Circuit Breaker by Name

```
GET /api/v1/circuit-breakers/:name
```

**Permission**: `circuit_breaker:view`

**Path Parameters**:
| Name | Type | Description |
|------|------|-------------|
| name | string | Pre-registered breaker name (sendgrid, ses, s3, webhook) |

**Response 200**:
```json
{
  "data": {
    "name": "sendgrid",
    "state": "half_open",
    "consecutive_failures": 0,
    "consecutive_successes": 1,
    "total_failures": 5,
    "total_successes": 98,
    "last_failure_at": "2026-05-25T10:05:00Z",
    "last_success_at": "2026-05-25T10:10:00Z",
    "last_state_change_at": "2026-05-25T10:08:00Z"
  },
  "meta": {
    "request_id": "req_def456",
    "timestamp": "2026-05-25T10:10:00Z",
    "api_version": "1.0.0"
  }
}
```

**Response 404** (breaker name not found):
```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "Circuit breaker not found: unknown"
  }
}
```

---

### Reset Circuit Breaker

```
POST /api/v1/circuit-breakers/:name/reset
```

**Permission**: `circuit_breaker:manage`

**Path Parameters**:
| Name | Type | Description |
|------|------|-------------|
| name | string | Pre-registered breaker name (sendgrid, ses, s3, webhook) |

**Request Body**: None (empty)

**Response 200**:
```json
{
  "data": {
    "name": "sendgrid",
    "previous_state": "open",
    "new_state": "closed",
    "message": "Circuit breaker reset successfully"
  },
  "meta": {
    "request_id": "req_ghi789",
    "timestamp": "2026-05-25T10:15:00Z",
    "api_version": "1.0.0"
  }
}
```

**Response 404** (breaker name not found):
```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "Circuit breaker not found: unknown"
  }
}
```

**Audit Event**: Reset operation creates an audit log entry with:
- Actor: authenticated user ID
- Action: `circuit_breaker.reset`
- Resource: `circuit_breaker`
- Resource ID: breaker name
- Before: `{"state": "open"}`
- After: `{"state": "closed"}`

**EventBus Event**: Emits `circuit_breaker.state_changed` with payload:
```json
{
  "name": "sendgrid",
  "previous_state": "open",
  "new_state": "closed",
  "timestamp": "2026-05-25T10:15:00Z"
}
```

---

## Error Responses

### 401 Unauthorized
```json
{
  "error": {
    "code": "UNAUTHORIZED",
    "message": "Authentication required"
  }
}
```

### 403 Forbidden
```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "Permission denied"
  }
}
```

### 503 Service Unavailable (automatic — not API-called)
When a circuit breaker in Open state rejects an outbound call, the **CircuitBreakerHTTPClient** returns:
- HTTP 503 to the caller with `ErrCircuitOpen` containing breaker name and state
- This is NOT an API endpoint response — it's the error returned to services using the wrapped HTTP client

---

## Rate Limiting

Circuit breaker API endpoints are subject to the existing rate limiting middleware (global IP limiter for unauthenticated, plan-aware limiter for authenticated routes).

## API Versioning

All endpoints are under `/api/v1/` prefix. Deprecation headers applied per existing API versioning middleware configuration.