# Quickstart: Enhanced Health Checks (028)

**Date**: 2026-07-06

---

## Prerequisites

- Go API Base running with PostgreSQL + Redis (via `make docker-run`)
- Migrations applied (`make migrate`)
- An admin user with JWT credentials
- `permission:sync` run after deploy (to upsert `health:view`)

---

## 1. Configure (optional — all have sensible defaults)

```bash
# .env
DETAILED_HEALTH_ENABLED=true
DETAILED_HEALTH_OVERALL_TIMEOUT=5s
DETAILED_HEALTH_COMPONENT_TIMEOUT=2s
DETAILED_HEALTH_DB_DEGRADED_THRESHOLD=200ms
DETAILED_HEALTH_CACHE_DEGRADED_THRESHOLD=100ms
DETAILED_HEALTH_STORAGE_DEGRADED_THRESHOLD=500ms
DETAILED_HEALTH_EMAIL_DEGRADED_THRESHOLD=1s
DETAILED_HEALTH_WORKER_STALE_THRESHOLD=60s
```

---

## 2. Sync the new permission

```bash
go run ./cmd/api permission:sync
```

This upserts the `health:view` permission into the DB from `config/permissions.yaml`.

---

## 3. Assign `health:view` to admin role

```bash
# Via API (as super_admin)
curl -X POST http://localhost:8080/api/v1/roles/admin/permissions \
  -H "Authorization: Bearer <admin-jwt>" \
  -H "Content-Type: application/json" \
  -d '{"resource": "health", "action": "view"}'
```

---

## 4. Start the API

```bash
make serve
```

---

## 5. Verify existing probes still work (regression check)

```bash
# Liveness — must return exactly {"status":"ok"}
curl http://localhost:8080/healthz

# Readiness — must return existing shape
curl http://localhost:8080/readyz
```

---

## 6. Call the detailed health endpoint

```bash
# Get admin JWT first
ADMIN_JWT=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"adminpass"}' \
  | jq -r '.data.access_token')

# Call detailed health
curl -s http://localhost:8080/api/v1/health/detailed \
  -H "Authorization: Bearer $ADMIN_JWT" | jq
```

**Expected response (all healthy)**:
```json
{
  "data": {
    "status": "ok",
    "timestamp": "2026-07-06T10:30:00Z",
    "components": {
      "database": {"name": "database", "status": "ok", "latency_ms": 12},
      "cache": {"name": "cache", "status": "ok", "latency_ms": 3},
      "storage": {"name": "storage", "status": "ok", "latency_ms": 45},
      "email": {"name": "email", "status": "ok", "latency_ms": 180},
      "workers": {"name": "workers", "status": "ok", "latency_ms": 0, "metadata": {...}}
    }
  },
  "meta": {"request_id": "...", "timestamp": "..."}
}
```

---

## 7. Verify permission enforcement

```bash
# Without auth → 401
curl -s http://localhost:8080/api/v1/health/detailed

# With non-admin auth → 403
NON_ADMIN_JWT=...
curl -s http://localhost:8080/api/v1/health/detailed \
  -H "Authorization: Bearer $NON_ADMIN_JWT"
```

---

## 8. Verify degraded/unhealthy states

```bash
# Stop Redis to see unhealthy
docker stop <redis-container-name>
curl -s http://localhost:8080/api/v1/health/detailed \
  -H "Authorization: Bearer $ADMIN_JWT" | jq
# Expect HTTP 503, cache component status="unhealthy"

# Restart Redis
docker start <redis-container-name>
```

---

## 9. Run the tests

```bash
# Unit tests
go test -v ./internal/service/... -run DetailedHealth
go test -v ./internal/config/... -run DetailedHealth
go test -v ./internal/http/handler/... -run DetailedHealth

# Integration tests (requires Docker)
go test -v -tags=integration ./tests/integration/... -run DetailedHealth -timeout 5m

# Build verification
go build ./...
go vet ./...
```