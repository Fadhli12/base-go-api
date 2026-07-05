# API Contract: Enhanced Health Checks (028)

**Date**: 2026-07-06
**Base Path**: `/api/v1`

---

## New Endpoint

### GET /api/v1/health/detailed

Returns the health status of every registered backend component in a single response.

**Authentication**: Required (JWT Bearer token)
**Permission**: `health:view` (resource: `health`, action: `view`)
**Rate Limited**: Yes (subject to authenticated rate limit)

---

#### Success Response — All Components OK (HTTP 200)

```json
{
  "data": {
    "status": "ok",
    "timestamp": "2026-07-06T10:30:00Z",
    "components": {
      "database": {
        "name": "database",
        "status": "ok",
        "latency_ms": 12
      },
      "cache": {
        "name": "cache",
        "status": "ok",
        "latency_ms": 3
      },
      "storage": {
        "name": "storage",
        "status": "ok",
        "latency_ms": 45
      },
      "email": {
        "name": "email",
        "status": "ok",
        "latency_ms": 180
      },
      "workers": {
        "name": "workers",
        "status": "ok",
        "latency_ms": 0,
        "metadata": {
          "webhook_worker": {"alive": true, "queue_depth": 0, "last_processed_at": "2026-07-06T10:29:50Z"},
          "email_worker": {"alive": true, "queue_depth": 2, "last_processed_at": "2026-07-06T10:29:55Z"},
          "export_worker": {"alive": true, "queue_depth": 0, "last_processed_at": "2026-07-06T10:29:40Z"},
          "import_worker": {"alive": true, "queue_depth": 0, "last_processed_at": "2026-07-06T10:29:30Z"},
          "aggregation_worker": {"alive": true, "queue_depth": null, "last_processed_at": "2026-07-06T10:29:00Z"},
          "job_worker": {"alive": true, "queue_depth": 5, "last_processed_at": "2026-07-06T10:29:58Z"}
        }
      }
    },
    "version": "v0.28.0"
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:30:00Z"
  }
}
```

#### Success Response — Degraded (HTTP 200)

```json
{
  "data": {
    "status": "degraded",
    "timestamp": "2026-07-06T10:30:00Z",
    "components": {
      "database": {
        "name": "database",
        "status": "degraded",
        "latency_ms": 350
      },
      "cache": {
        "name": "cache",
        "status": "ok",
        "latency_ms": 3
      },
      "storage": {
        "name": "storage",
        "status": "ok",
        "latency_ms": 45
      },
      "email": {
        "name": "email",
        "status": "ok",
        "latency_ms": 180
      },
      "workers": {
        "name": "workers",
        "status": "ok",
        "latency_ms": 0
      }
    }
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:30:00Z"
  }
}
```

#### Error Response — Unhealthy (HTTP 503)

```json
{
  "error": {
    "code": "UNHEALTHY",
    "message": "One or more components are unhealthy",
    "details": {
      "status": "unhealthy",
      "timestamp": "2026-07-06T10:30:00Z",
      "components": {
        "database": {"name": "database", "status": "ok", "latency_ms": 12},
        "cache": {"name": "cache", "status": "unhealthy", "latency_ms": 2000, "error": "connection refused"},
        "storage": {"name": "storage", "status": "ok", "latency_ms": 45},
        "email": {"name": "email", "status": "ok", "latency_ms": 180},
        "workers": {"name": "workers", "status": "ok", "latency_ms": 0}
      }
    }
  },
  "meta": {
    "request_id": "req_abc123",
    "timestamp": "2026-07-06T10:30:00Z"
  }
}
```

#### Error Response — Not Configured Component (HTTP 200)

When email provider is `none`, the email component reports `not_configured` but overall status remains `ok`:

```json
{
  "data": {
    "status": "ok",
    "timestamp": "2026-07-06T10:30:00Z",
    "components": {
      "email": {
        "name": "email",
        "status": "not_configured",
        "latency_ms": 0
      }
    }
  },
  "meta": {"request_id": "req_abc123", "timestamp": "2026-07-06T10:30:00Z"}
}
```

#### Error Response — Unauthorized (HTTP 401)

```json
{
  "error": {
    "code": "UNAUTHORIZED",
    "message": "Missing or invalid JWT token"
  },
  "meta": {"request_id": "req_abc123", "timestamp": "2026-07-06T10:30:00Z"}
}
```

#### Error Response — Forbidden (HTTP 403)

```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "Permission denied: health:view required"
  },
  "meta": {"request_id": "req_abc123", "timestamp": "2026-07-06T10:30:00Z"}
}
```

---

## Existing Endpoints (UNCHANGED — documented for contract completeness)

### GET /healthz

**Auth**: None
**Response**: Always HTTP 200

```json
{"status": "ok"}
```

### GET /readyz

**Auth**: None
**Response**: HTTP 200 (ready) or HTTP 503 (not ready)

**Ready (200)**:
```json
{"status": "ready", "checks": {"database": "ok", "redis": "ok"}}
```

**Not Ready (503)**:
```json
{
  "error": {
    "code": "SERVICE_UNAVAILABLE",
    "message": "Service is not ready",
    "details": {"database": "error: ...", "redis": "ok", "status": "not ready"}
  },
  "meta": {"request_id": "req_abc123", "timestamp": "2026-07-06T10:30:00Z"}
}
```

**Contract guarantee**: The response body shape, status codes, and field names for `/healthz` and `/readyz` MUST be byte-for-byte identical to pre-feature behavior.

---

## Permission Manifest Entry

Add to `config/permissions.yaml`:

```yaml
- resource: health
  action: view
  description: View detailed component health status
```

Run `permission:sync` CLI command after deploy to upsert into DB.