# Implementation Plan: Inbound Webhook Processing

**Branch**: `029-inbound-webhooks` | **Date**: 2026-07-06 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `specs/029-inbound-webhooks/spec.md` + Metis review (13 risks: 4 CRIT, 4 HIGH, 3 MED, 2 LOW)

## Summary

Implement inbound webhook processing to receive, verify, and asynchronously process webhooks from third-party services (Stripe, GitHub, Slack, custom providers). The system provides a public ingestion endpoint (`POST /webhooks/inbound/:path`) where signature verification replaces JWT authentication, stores verified deliveries as immutable records, processes them asynchronously via a background worker, and publishes EventBus events for downstream consumers. Admin endpoints (`/api/v1/inbound-webhooks/*`) require JWT + RBAC for config management and delivery replay.

## Technical Context

**Language/Version**: Go 1.22+
**Primary Dependencies**: Echo v4, GORM, go-redis/v9, Casbin, golang.org/x/sync/errgroup
**Storage**: PostgreSQL (configs + deliveries), Redis (queue + rate limiting)
**Testing**: `go test` (unit), testcontainers-go (integration), `go build ./...` + `go vet ./...` (static checks)
**Target Platform**: Linux server (Docker), macOS dev
**Project Type**: Web service (REST API)
**Performance Goals**: Ingestion response < 500ms (SC-003), process 100 concurrent deliveries (SC-004), 2s end-to-end under normal conditions (SC-001)
**Constraints**: Public ingestion endpoint (no JWT), signature verification IS auth; services do NOT hold enforcer; soft delete on configs only (deliveries immutable); per-provider signature formats; Metis directives baked into all phases
**Scale/Scope**: 2 new entities, 1 migration, ~12 new files, 8 modified files

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Production-Ready Foundation | ✅ PASS | Signature verification, rate limiting, retry logic, retention cleanup, structured logging |
| II. RBAC Mandatory, Not Hardcoded | ✅ PASS | Uses `inbound_webhook:view` and `inbound_webhook:manage` via `middleware.RequirePermission`; no hardcoded admin check |
| III. Soft Deletes for Audit | ✅ PASS | `InboundWebhookConfig` soft-deleted; `InboundWebhookDelivery` immutable (hard-deleted by retention reaper per spec) |
| IV. Stateless JWT + Revocation | ✅ PASS | Admin endpoints require JWT; ingestion endpoint uses signature auth (no JWT) |
| V. PostgreSQL + Versioned Migrations | ✅ PASS | Migration `000035_inbound_webhooks.up.sql` with UUID PKs, foreign keys, indexes |
| VI. Multi-Instance Permission Consistency | ✅ PASS | Permissions upserted via `permission:sync`; cached via existing Casbin Redis cache |
| VII. Audit Logging Non-Negotiable | ✅ PASS | `middleware.Audit` on mutation routes; direct `auditService.LogAction()` on GET endpoints |
| VIII. Organization-Scoped Multi-Tenancy | ✅ PASS | Configs can be global (`org_id = NULL`) or org-scoped; deliveries inherit config's org scope |
| IX. Event-Driven Architecture | ✅ PASS | EventBus event `inbound_webhook.received.<provider>` published after processing |
| X. Background Job Processing | ✅ PASS | `InboundWebhookWorker` with processLoop, stuck reaper, retention cleanup, `WorkerHealth` interface |

**Gate Result**: ✅ PASS — no violations. Proceed to Phase 0.

## Project Structure

### Documentation (this feature)

```text
specs/029-inbound-webhooks/
├── plan.md              # This file
├── spec.md              # Feature specification (4 user stories, 20 FRs, 8 edge cases)
├── research.md          # Phase 0 output — per-provider signature verification decisions
├── data-model.md        # Phase 1 output — entity schemas and relationships
├── quickstart.md        # Phase 1 output — usage guide with curl examples
├── contracts/
│   └── api-v1.md        # Phase 1 output — HTTP API contract
└── tasks.md             # Phase 2 output (created by /speckit.tasks)
```

### Source Code (repository root)

```text
internal/
├── config/
│   └── inbound_webhook.go              # NEW: InboundWebhookConfig + DefaultInboundWebhookConfig()
├── domain/
│   ├── inbound_webhook_config.go       # NEW: InboundWebhookConfig entity + DTOs + ToResponse()
│   ├── inbound_webhook_delivery.go     # NEW: InboundWebhookDelivery entity + DTOs + Status constants
│   └── inbound_webhook_events.go       # NEW: InboundWebhookEvent + ToWebhookEvent() + ProviderEventTypeExtractor
├── repository/
│   ├── inbound_webhook_config.go       # NEW: InboundWebhookConfigRepository interface + GORM impl
│   └── inbound_webhook_delivery.go     # NEW: InboundWebhookDeliveryRepository interface + GORM impl
├── service/
│   ├── inbound_webhook.go              # NEW: InboundWebhookService (ingestion, CRUD, EventBus, replay)
│   ├── inbound_webhook_worker.go       # NEW: InboundWebhookWorker (processLoop, stuck reaper, retention cleanup)
│   ├── inbound_webhook_signature.go    # NEW: per-provider signature verification (Stripe, GitHub, Slack, Custom)
│   └── inbound_webhook_rate_limit.go   # NEW: per-IP rate limiter for public ingestion endpoint
├── http/
│   ├── handler/
│   │   └── inbound_webhook.go          # NEW: InboundWebhookHandler (public ingestion + admin CRUD)
│   ├── middleware/
│   │   ├── inbound_webhook_rate_limit.go  # NEW: rate limiting middleware for public endpoint
│   │   └── inbound_webhook_verify.go      # NEW: signature verification middleware (uses service)
│   └── server.go                         # MODIFIED: register inbound webhook routes
└── logger/
    └── (no changes — uses existing structured logging)

migrations/
└── 000035_inbound_webhooks.up.sql      # NEW: configs + deliveries tables + indexes
    └── 000035_inbound_webhooks.down.sql # NEW: drop tables

config/
└── permissions.yaml                      # MODIFIED: add inbound_webhook:view + inbound_webhook:manage

cmd/api/
└── main.go                               # MODIFIED: create service + worker + handler, wire EventBus
```

**Structure Decision**: Follows existing project layout exactly. New code goes into existing `internal/` subpackages. Mirrors outbound webhook structure (`webhook.go`, `webhook_worker.go`, `webhook_sign.go`) for consistency. 12 new files, 2 modified files, 1 migration pair.

## Complexity Tracking

No constitution violations — table not needed.

## Metis Risk Mitigations (Baked into Phases)

| Risk | Priority | Mitigation | Phase |
|------|----------|------------|-------|
| CRIT-1: Timing attack on signature comparison | CRITICAL | Use `hmac.Equal()` for ALL comparisons — never `==` or `strings.EqualFold` | Phase 2 |
| CRIT-2: Secret must be plaintext for HMAC | CRITICAL | Store `Secret` in plaintext with `json:"-"` tag — DO NOT hash | Phase 1 |
| CRIT-3: Body reader double-consumption | CRITICAL | Buffer body once via `io.LimitReader` — use same `[]byte` for verification and storage | Phase 3 |
| CRIT-4: Content-Length spoofing | CRITICAL | Use `io.LimitReader(body, maxPayloadSize+1)` — never trust the header | Phase 3 |
| HIGH-1: No rate limiting on public endpoint | HIGH | Per-IP rate limiting via Redis sliding window on `/webhooks/inbound/:path` | Phase 5 |
| HIGH-2: Signature header confusion | HIGH | Verify ONLY the header matching config's provider; reject if expected header missing | Phase 2 |
| HIGH-3: Secret rotation gap | HIGH | Store `previous_secret` + `secret_rotated_at` for grace period verification | Phase 1 |
| HIGH-4: Soft-deleted config orphans deliveries | HIGH | Retention reaper cleans up deliveries whose config is soft-deleted | Phase 4 |
| MED-1: ProviderEventTypeExtractor | MEDIUM | Define interface + implementations (Stripe: body.type, GitHub: header, Slack: body.type, Custom: configurable) | Phase 1 |
| MED-2: Header allowlist for delivery storage | MEDIUM | Allowlist: Content-Type, signature headers, GitHub delivery/event IDs, request ID — NOT Authorization, Cookie, X-Forwarded-For | Phase 3 |
| MED-3: Service does NOT hold enforcer | MEDIUM | Use `middleware.RequirePermission` on route groups — service has no enforcer field | Phase 5 |
| LOW-1: Custom provider signature format | LOW | Use `sha256=<hex>` over raw body (same as GitHub) | Phase 2 |
| LOW-2: WorkerHealth + SetEventBus | LOW | Implement `WorkerHealth` interface; use `SetEventBus()` setter pattern | Phase 4 |

## Implementation Phases

### Phase 1: Domain Entities + Config + Migration + Permissions

**Files**:
- NEW: `internal/domain/inbound_webhook_config.go`
- NEW: `internal/domain/inbound_webhook_delivery.go`
- NEW: `internal/domain/inbound_webhook_events.go`
- NEW: `internal/config/inbound_webhook.go`
- NEW: `migrations/000035_inbound_webhooks.up.sql`
- NEW: `migrations/000035_inbound_webhooks.down.sql`
- MODIFIED: `config/permissions.yaml`

**Contents**:
- `InboundWebhookConfig` entity: ID (UUID), OrganizationID (NULL = global), Name, Provider, Secret (plaintext, `json:"-"`), PreviousSecret (plaintext, `json:"-"`), SecretRotatedAt, SignatureHeader, Events (JSONB), Active, CreatedAt, UpdatedAt, DeletedAt
- `InboundWebhookDelivery` entity: ID (UUID), ConfigID (FK), Provider, EventType, Payload (JSONB), Headers (JSONB), Status, Attempts, Error (sanitized), NextRetryAt, ProcessedAt, CreatedAt — NO DeletedAt
- `InboundWebhookEvent` struct: Type, DeliveryID, Provider, EventType, Payload, OrgID, Timestamp + `ToWebhookEvent()` method
- `ProviderEventTypeExtractor` interface: `ExtractEventType(headers http.Header, body []byte) string`
- Migration: `inbound_webhook_configs` + `inbound_webhook_deliveries` tables with indexes
- Permissions: `inbound_webhook:view`, `inbound_webhook:manage`

**Acceptance**:
- `go build ./...` passes
- `go vet ./...` passes
- Entities have `TableName()`, `ToResponse()`, business methods
- Migration creates tables with correct types, FKs, indexes
- Permissions added to manifest
- Secret fields have `json:"-"` tag (never serialized)

**Commit**: `feat(029): add domain entities, config, migration, permissions (Phase 1)`

---

### Phase 2: Repository + Signature Verification

**Files**:
- NEW: `internal/repository/inbound_webhook_config.go`
- NEW: `internal/repository/inbound_webhook_delivery.go`
- NEW: `internal/service/inbound_webhook_signature.go`

**Contents**:
- `InboundWebhookConfigRepository` interface: Create, FindByPath, FindByID, List, Update, SoftDelete, FindInactive
- `InboundWebhookDeliveryRepository` interface: Create, FindByID, FindByConfigID, List, UpdateStatus, FindStuck, FindOlderThan, DeleteHard
- `VerifySignature(provider, secret, signatureHeader, body []byte, timestamp int64) error` — per-provider logic
- Stripe: parse `t=<ts>,v1=<hex>`, compute HMAC over `"{ts}.{body}"`, compare with `hmac.Equal()`
- GitHub: parse `sha256=<hex>`, compute HMAC over raw body, compare with `hmac.Equal()`
- Slack: parse `v0=<sig>`, compute HMAC over `v0:{ts}:{body}`, compare with `hmac.Equal()`
- Custom: parse `sha256=<hex>`, compute HMAC over raw body, compare with `hmac.Equal()`
- Timestamp tolerance check (default 5 minutes)
- Previous secret verification (if `SecretRotatedAt` set and within grace period)

**Acceptance**:
- `go build ./...` passes
- `go vet ./...` passes
- All repository methods implemented with context.Context first param
- Signature verification uses `hmac.Equal()` exclusively (grep to confirm)
- Timestamp tolerance enforced
- Previous secret verified if within grace period

**Commit**: `feat(029): add repository interfaces + per-provider signature verification (Phase 2)`

---

### Phase 3: Service (Ingestion + Processing + CRUD + EventBus)

**Files**:
- NEW: `internal/service/inbound_webhook.go`

**Contents**:
- `InboundWebhookService` struct: configRepo, deliveryRepo, eventBus, auditService, cfg, log — NO enforcer
- `NewInboundWebhookService(configRepo, deliveryRepo, eventBus, auditService, cfg, log)` constructor
- `SetEventBus(eventBus *domain.EventBus)` setter for post-construction injection
- `Ingest(ctx, path, signatureHeader, contentType string, body []byte, headers map[string]string) (*InboundWebhookDelivery, error)` — public ingestion
- `CreateConfig(ctx, dto) (*InboundWebhookConfig, error)` — generate secret, create config
- `ListConfigs(ctx, orgID) ([]InboundWebhookConfig, error)`
- `GetConfig(ctx, id) (*InboundWebhookConfig, error)`
- `UpdateConfig(ctx, id, dto) (*InboundWebhookConfig, error)` — rotate secret
- `DeleteConfig(ctx, id) error` — soft-delete
- `ListDeliveries(ctx, configID, orgID) ([]InboundWebhookDelivery, error)`
- `ReplayDelivery(ctx, id) error` — reset failed to pending
- `SetEventBus(eventBus *domain.EventBus)` setter for post-construction injection (matches WebhookService/ActivityService pattern)
- `PublishEvent(ctx, delivery *InboundWebhookDelivery)` — publish `inbound_webhook.received.<provider>` via EventBus
- Body buffering via `io.LimitReader(body, maxPayloadSize+1)` (CRIT-3, CRIT-4)
- Header allowlist for storage (MED-2)
- Error sanitization via `sanitizeErrorMessage()` (reuse from `detailed_health.go`)

**Acceptance**:
- `go build ./...` passes
- `go vet ./...` passes
- Service does NOT have enforcer field (grep to confirm)
- `SetEventBus()` setter implemented
- Body buffered once, used for both verification and storage
- Header allowlist enforced (no Authorization, Cookie, X-Forwarded-For)
- Error messages sanitized

**Commit**: `feat(029): add InboundWebhookService with ingestion, CRUD, EventBus (Phase 3)`

---

### Phase 4: Worker (ProcessLoop + Stuck Reaper + Retention + WorkerHealth)

**Files**:
- NEW: `internal/service/inbound_webhook_worker.go`

**Contents**:
- `InboundWebhookWorker` struct: service, deliveryRepo, cfg, log, running (atomic.Bool), lastProcessedAt (atomic.Int64)
- `NewInboundWebhookWorker(service, deliveryRepo, cfg, log)` constructor
- `Start(ctx)` — goroutine with processLoop + stuckReaper + retentionReaper
- `Stop()` — set running=false, wait for goroutines
- `processLoop(ctx)` — BZPOPMIN from Redis queue, call `service.Process(delivery)` to handle
- `process(ctx, delivery)` — worker does NOT publish directly; calls `service.PublishEvent(delivery)` which uses service's EventBus
- `stuckReaper(ctx)` — ticker, find stuck (processing > 5min), reset to pending
- `retentionReaper(ctx)` — ticker, find older than retention_days, hard-delete (including orphaned by soft-deleted config)
- `WorkerHealth` interface: `Name()`, `IsAlive()`, `LastProcessedAt()`, `QueueDepth()` — all implemented
- `SetEventBus()` NOT on worker — service holds EventBus and publishes via `PublishEvent()` (worker delegates)

**Acceptance**:
- `go build ./...` passes
- `go vet ./...` passes
- Worker implements `WorkerHealth` interface
- `running` atomic.Bool set in `Start()`/`Stop()`
- `lastProcessedAt` atomic timestamp updated after each delivery
- Stuck reaper resets deliveries stuck > 5min
- Retention reaper hard-deletes old deliveries + orphans
- Exponential backoff: 1min → 5min → 30min

**Commit**: `feat(029): add InboundWebhookWorker with processLoop, stuck reaper, retention cleanup (Phase 4)`

---

### Phase 5: Handler + Middleware (Public Ingestion + Admin CRUD + Rate Limiting)

**Files**:
- NEW: `internal/http/handler/inbound_webhook.go`
- NEW: `internal/http/middleware/inbound_webhook_rate_limit.go`
- NEW: `internal/http/middleware/inbound_webhook_verify.go`
- MODIFIED: `internal/http/server.go`

**Contents**:
- `InboundWebhookHandler` struct: service, auditService, enforcer, cfg, log
- `NewInboundWebhookHandler(service, auditService, enforcer, cfg, log)` constructor
- `RegisterRoutes(e *echo.Echo, jwtSecret string)` — register all routes
- Public ingestion route: `POST /webhooks/inbound/:path` — rate limit middleware → verify middleware → handler
- Admin routes: `/api/v1/inbound-webhooks/*` — JWT → RequirePermission → handler
- `Ingest(c)` — extract body via `io.LimitReader`, call service.Ingest(), return envelope
- `CreateConfig(c)`, `ListConfigs(c)`, `GetConfig(c)`, `UpdateConfig(c)`, `DeleteConfig(c)` — CRUD
- `ListDeliveries(c)`, `ReplayDelivery(c)` — delivery management
- Rate limiting: per-IP sliding window via Redis (HIGH-1)
- Signature verification middleware: call service.VerifySignature() before handler (CRIT-1, HIGH-2)
- Response envelope via `response.SuccessWithContext()` / `response.ErrorWithContext()`
- Audit via `middleware.Audit` on mutations, direct `auditService.LogAction()` on GET

**Acceptance**:
- `go build ./...` passes
- `go vet ./...` passes
- `POST /webhooks/inbound/:path` returns 200 on valid signature, 401 on invalid, 404 on missing config
- Rate limiting enforced (429 on exceed)
- Admin endpoints return 401 without JWT, 403 without permission
- Secret excluded from list/get responses (only visible on create/rotate)
- Audit log entries created on mutations

**Commit**: `feat(029): add InboundWebhookHandler + rate limit + signature verification middleware (Phase 5)`

---

### Phase 6: Wiring (Server + Main + EventBus Subscription)

**Files**:
- MODIFIED: `internal/http/server.go`
- MODIFIED: `cmd/api/main.go`

**Contents**:
- `server.go`: `RegisterInboundWebhookHandler(handler, jwtSecret)` — add routes to Echo
- `main.go`: create configRepo, deliveryRepo, service, worker, handler
- Wire EventBus: `service.SetEventBus(eventBus)` — worker does not need EventBus (service publishes)
- Start worker: `worker.Start(ctx)`
- Graceful shutdown: `worker.Stop()` in shutdown sequence (after eventBus.Stop())
- Shutdown order: server → eventBus → workers (including inbound) → enforcer → db → redis

**Acceptance**:
- `go build ./...` passes
- `go vet ./...` passes
- Inbound webhook routes registered
- Worker started in background
- Worker stopped in graceful shutdown
- EventBus wired to service

**Commit**: `feat(029): wire InboundWebhookService + Worker in main.go (Phase 6)`

---

### Phase 7: Tests + Documentation

**Files**:
- NEW: `tests/unit/inbound_webhook_signature_test.go`
- NEW: `tests/unit/inbound_webhook_service_test.go`
- NEW: `tests/unit/inbound_webhook_worker_test.go`
- NEW: `tests/unit/inbound_webhook_config_test.go`
- NEW: `tests/integration/inbound_webhook_handler_test.go`
- MODIFIED: `docs/FEATURE_STATUS.md` (mark Inbound Webhooks as ✅ FULLY IMPLEMENTED)
- MODIFIED: `AGENTS.md` (add to WHERE TO LOOK table)

**Test Coverage**:
- Unit: signature verification (all 4 providers, invalid signatures, timestamp tolerance, previous secret)
- Unit: service (ingestion, CRUD, replay, EventBus publishing, error sanitization)
- Unit: worker (processLoop, stuck reaper, retention cleanup, WorkerHealth)
- Unit: config (env vars, defaults)
- Integration: handler (public ingestion 200/401/404/413/429, admin CRUD 401/403/200, replay)
- Regression: existing outbound webhooks unchanged

**Acceptance**:
- `go test ./internal/... -run InboundWebhook` passes
- `go test -tags=integration ./tests/integration/... -run InboundWebhook -timeout 5m` passes
- `go build ./...` passes
- `go vet ./...` passes
- `docs/FEATURE_STATUS.md` updated
- `AGENTS.md` updated

**Commit**: `feat(029): add unit + integration tests, update docs (Phase 7)`

---

## Key Design Decisions

1. **Public ingestion endpoint** — `POST /webhooks/inbound/:path` requires no JWT; signature verification IS the authentication (per spec FR-001)
2. **Secret in plaintext** — `InboundWebhookConfig.Secret` stored with `json:"-"` tag, never hashed (CRIT-2, HMAC requires raw secret)
3. **Immutable deliveries** — `InboundWebhookDelivery` has NO soft delete; hard-deleted by retention reaper (per spec)
4. **Per-provider signature verification** — Stripe, GitHub, Slack, Custom each have distinct parsing logic but all use `hmac.Equal()` (CRIT-1)
5. **Body buffered once** — `io.LimitReader` used at ingestion, same `[]byte` for verification and storage (CRIT-3)
6. **Previous secret for rotation** — `PreviousSecret` + `SecretRotatedAt` enable grace period verification (HIGH-3)
7. **Worker follows outbound pattern** — `InboundWebhookWorker` mirrors `WebhookWorker` (processLoop, stuck reaper, retention) rather than generic `JobWorker`
8. **Service does NOT hold enforcer** — permission checks via `middleware.RequirePermission` on route groups (MED-3)
9. **Header allowlist** — only safe headers stored (Content-Type, signature headers, GitHub IDs, request ID); NOT Authorization, Cookie, X-Forwarded-For (MED-2)
10. **Per-IP rate limiting** — Redis sliding window on public endpoint to prevent abuse (HIGH-1)
11. **EventBus event per provider** — `inbound_webhook.received.<provider>` published after processing (FR-013)
12. **Error sanitization** — reuse `sanitizeErrorMessage()` from `detailed_health.go` to prevent secret leakage (FR-020)
13. **Orphan cleanup** — retention reaper deletes deliveries whose config is soft-deleted (HIGH-4)
14. **Exponential backoff** — 1min → 5min → 30min retry intervals (FR-014)
15. **WorkerHealth interface** — `atomic.Bool` + `lastProcessedAt` for race-free liveness (LOW-2)
