# Tasks: Inbound Webhook Processing

**Input**: Design documents from `/specs/029-inbound-webhooks/`
**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/api-v1.md
**Tests**: OPTIONAL - unit + integration tests included (can be skipped if not requested)
**Organization**: Tasks grouped by user story for independent implementation and testing

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1, US2, US3, US4)
- All file paths are relative to repository root

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Verify project structure and prepare for implementation

- [ ] T001 Verify Go 1.22+ toolchain is available
- [ ] T002 Verify migration `000035_inbound_webhooks.up.sql` exists in migrations/
- [ ] T003 [P] Verify config/permissions.yaml exists and is writable
- [ ] T004 Verify internal/domain/, internal/service/, internal/repository/, internal/http/ directories exist

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that MUST be complete before ANY user story can be implemented

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T005 [P] Create internal/config/inbound_webhook.go with InboundWebhookConfig struct + DefaultInboundWebhookConfig()
- [ ] T006 [P] Create internal/domain/inbound_webhook_config.go with entity + ToResponse() + ToCreateResponse() + DTOs
- [ ] T007 [P] Create internal/domain/inbound_webhook_delivery.go with entity + ToResponse() + DTOs + status constants
- [ ] T008 [P] Create internal/domain/inbound_webhook_events.go with InboundWebhookEvent + ToWebhookEvent() + ProviderEventTypeExtractor interface
- [ ] T009 [P] Create migrations/000035_inbound_webhooks.up.sql with configs + deliveries tables + indexes
- [ ] T010 [P] Create migrations/000035_inbound_webhooks.down.sql with DROP statements
- [ ] T011 Update config/permissions.yaml with inbound_webhook:view and inbound_webhook:manage entries
- [ ] T012 Run make migrate to apply inbound webhook tables
- [ ] T013 Run go run ./cmd/api permission:sync to sync new permissions

**Checkpoint**: Foundation ready - user story implementation can now begin in parallel

---

## Phase 3: User Story 1 - Receive and Verify Third-Party Webhooks (Priority: P1) 🎯 MVP

**Goal**: Public ingestion endpoint (`POST /webhooks/inbound/:path`) that verifies signatures, stores deliveries, and queues for processing

**Independent Test**: Send signed POST request to `/webhooks/inbound/:path` and verify 200 response + delivery record created. Unsigned requests return 401.

### Tests for User Story 1 (OPTIONAL) ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T014 [P] [US1] Unit test signature verification (all 4 providers) in tests/unit/inbound_webhook_signature_test.go
- [ ] T015 [P] [US1] Integration test public ingestion endpoint in tests/integration/inbound_webhook_handler_test.go

### Implementation for User Story 1

- [ ] T016 [P] [US1] Create internal/repository/inbound_webhook_config.go with Create, FindByPath, FindByID, List, Update, SoftDelete methods
- [ ] T017 [P] [US1] Create internal/repository/inbound_webhook_delivery.go with Create, FindByID, FindByConfigID methods
- [ ] T018 [P] [US1] Create internal/service/inbound_webhook_signature.go with VerifySignature() for Stripe, GitHub, Slack, Custom providers (use hmac.Equal)
- [ ] T019 [P] [US1] Create internal/service/inbound_webhook_rate_limit.go with per-IP Redis rate limiter
- [ ] T020 [P] [US1] Create internal/http/middleware/inbound_webhook_rate_limit.go middleware wrapper
- [ ] T021 [P] [US1] Create internal/http/middleware/inbound_webhook_verify.go signature verification middleware
- [ ] T022 [US1] Create internal/service/inbound_webhook.go with Ingest() method (body buffering via io.LimitReader, header allowlist)
- [ ] T023 [US1] Create internal/http/handler/inbound_webhook.go with Ingest() handler for POST /webhooks/inbound/:path
- [ ] T024 [US1] Register public ingestion route in internal/http/server.go
- [ ] T025 [US1] Wire service + handler in cmd/api/main.go

**Checkpoint**: US1 fully functional - can receive and verify webhooks from Stripe, GitHub, Slack, custom providers

---

## Phase 4: User Story 2 - Asynchronous Processing with Retry (Priority: P2)

**Goal**: Background worker processes deliveries asynchronously with exponential backoff retry and stuck-delivery recovery

**Independent Test**: Create a pending delivery, wait for worker to process, verify status transitions to completed and EventBus event published

### Tests for User Story 2 (OPTIONAL) ⚠️

- [ ] T026 [P] [US2] Unit test worker processLoop in tests/unit/inbound_webhook_worker_test.go
- [ ] T027 [P] [US2] Unit test stuck reaper in tests/unit/inbound_webhook_worker_test.go
- [ ] T028 [P] [US2] Integration test delivery processing in tests/integration/inbound_webhook_worker_test.go

### Implementation for User Story 2

- [ ] T029 [P] [US2] Extend internal/service/inbound_webhook.go with Process() and PublishEvent() methods
- [ ] T030 [P] [US2] Extend internal/repository/inbound_webhook_delivery.go with UpdateStatus, UpdateForRetry, FindStuck methods
- [ ] T031 [P] [US2] Create internal/service/inbound_webhook_worker.go with processLoop, stuckReaper, WorkerHealth implementation
- [ ] T032 [US2] Wire worker in cmd/api/main.go (worker.Start(ctx) + worker.Stop() in shutdown)
- [ ] T033 [US2] Wire EventBus subscription: service.SetEventBus(eventBus) in cmd/api/main.go

**Checkpoint**: US2 fully functional - deliveries are processed asynchronously with retry and stuck recovery

---

## Phase 5: User Story 3 - Admin Management of Inbound Webhook Configs (Priority: P3)

**Goal**: Authenticated admin endpoints for CRUD operations on configs and delivery management

**Independent Test**: Create config via POST /api/v1/inbound-webhooks, list deliveries, replay failed delivery

### Tests for User Story 3 (OPTIONAL) ⚠️

- [ ] T034 [P] [US3] Unit test service CRUD methods in tests/unit/inbound_webhook_service_test.go
- [ ] T035 [P] [US3] Integration test admin endpoints in tests/integration/inbound_webhook_handler_test.go

### Implementation for User Story 3

- [ ] T036 [P] [US3] Extend internal/repository/inbound_webhook_config.go with full CRUD methods
- [ ] T037 [P] [US3] Extend internal/repository/inbound_webhook_delivery.go with List, FindOlderThan, DeleteHard methods
- [ ] T038 [P] [US3] Extend internal/service/inbound_webhook.go with CreateConfig, ListConfigs, GetConfig, UpdateConfig, DeleteConfig, ListDeliveries, ReplayDelivery methods
- [ ] T039 [P] [US3] Extend internal/http/handler/inbound_webhook.go with admin CRUD handlers
- [ ] T040 [US3] Register admin routes in internal/http/server.go with JWT + RequirePermission middleware
- [ ] T041 [US3] Add audit logging for mutations via middleware.Audit on route groups

**Checkpoint**: US3 fully functional - admins can manage configs and replay failed deliveries

---

## Phase 6: User Story 4 - Delivery Retention and Cleanup (Priority: P4)

**Goal**: Background reaper automatically cleans up old delivery records after configurable retention period

**Independent Test**: Create delivery with old created_at timestamp, verify reaper hard-deletes it

### Tests for User Story 4 (OPTIONAL) ⚠️

- [ ] T042 [P] [US4] Unit test retention reaper in tests/unit/inbound_webhook_worker_test.go
- [ ] T043 [P] [US4] Integration test retention cleanup in tests/integration/inbound_webhook_worker_test.go

### Implementation for User Story 4

- [ ] T044 [P] [US4] Extend internal/repository/inbound_webhook_delivery.go with FindOlderThan, DeleteHard, DeleteOrphanedBySoftDeletedConfig methods
- [ ] T045 [P] [US4] Extend internal/service/inbound_webhook_worker.go with retentionReaper goroutine
- [ ] T046 [US4] Add INBOUND_WEBHOOK_RETENTION_DAYS environment variable to internal/config/inbound_webhook.go

**Checkpoint**: US4 fully functional - old deliveries are automatically cleaned up

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Documentation, testing, and quality gates

- [ ] T047 [P] Create specs/029-inbound-webhooks/quickstart.md with curl examples for all providers
- [ ] T048 [P] Update docs/FEATURE_STATUS.md to mark Inbound Webhooks as ✅ FULLY IMPLEMENTED
- [ ] T049 [P] Update AGENTS.md WHERE TO LOOK table with inbound webhook file locations
- [ ] T050 [P] Run go build ./... and fix any compilation errors
- [ ] T051 [P] Run go vet ./... and fix any issues
- [ ] T052 [P] Run go test ./internal/... -run InboundWebhook and verify all unit tests pass
- [ ] T053 [P] Run go test -tags=integration ./tests/integration/... -run InboundWebhook -timeout 5m and verify integration tests pass
- [ ] T054 [P] Run golangci-lint run ./... and fix any linting issues
- [ ] T055 Commit all changes with conventional commit messages

---

## Dependencies

```
Phase 1 (Setup) → Phase 2 (Foundational) → Phase 3 (US1: MVP)
                                              ↓
Phase 4 (US2: Processing) ←───────────────────┘
         ↓
Phase 5 (US3: Admin CRUD)
         ↓
Phase 6 (US4: Retention)
         ↓
Phase 7 (Polish)
```

**Parallel Opportunities**:
- T005-T011 (Foundational) can run in parallel (different files)
- T014-T015 (US1 tests) can run in parallel
- T016-T021 (US1 repos + signature + rate limit + middleware) can run in parallel
- T026-T028 (US2 tests) can run in parallel
- T029-T031 (US2 service + repo + worker) can run in parallel
- T034-T035 (US3 tests) can run in parallel
- T036-T039 (US3 repo + service + handler) can run in parallel
- T042-T043 (US4 tests) can run in parallel
- T044-T046 (US4 repo + worker + config) can run in parallel
- T047-T055 (Polish) can run in parallel

**MVP Scope**: Phase 1 + Phase 2 + Phase 3 (US1) — can receive and verify webhooks

---

## Implementation Strategy

1. **MVP First**: Complete Phase 3 (US1) to have a working ingestion endpoint
2. **Incremental Delivery**: Each phase delivers independent value
3. **Test-Optional**: Tests can be skipped if not requested, but recommended for production readiness
4. **Parallel Execution**: Maximize parallel work within phases (different files, no cross-dependencies)

---

## Task Summary

| Phase | Task Count | Description |
|-------|------------|-------------|
| Phase 1 (Setup) | 4 | Project verification |
| Phase 2 (Foundational) | 9 | Entities, migration, permissions |
| Phase 3 (US1) | 12 | Public ingestion endpoint |
| Phase 4 (US2) | 8 | Async processing worker |
| Phase 5 (US3) | 8 | Admin CRUD endpoints |
| Phase 6 (US4) | 5 | Retention cleanup |
| Phase 7 (Polish) | 9 | Tests, docs, quality gates |
| **Total** | **55** | |

**Parallel Opportunities**: 30 tasks can run in parallel (different files, no blocking dependencies)
