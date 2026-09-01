# Implementation Tasks: Scheduled Tasks

## Phase 1: Setup
- [ ] [ST-001] [P1] Create internal/config/scheduler.go with interval settings and integrate into AppConfig
- [ ] [ST-002] [P1] Add `scheduler:view`, `scheduler:manage`, and `scheduler:trigger` to config/permissions.yaml

## Phase 2: Foundational
- [ ] [ST-003] [P1] Implement ScheduledTask entity and JSON/REST DTO entities in internal/domain/scheduled_task.go
- [ ] [ST-004] [P1] Add scheduler event constants and topics to internal/domain/scheduler_events.go
- [ ] [ST-005] [P1] Create UP and DOWN schemas in migrations/000036_scheduled_tasks.up.sql and migrations/000036_scheduled_tasks.down.sql
- [ ] [ST-006] [P1] Implement ScheduledTaskRepository interface and GORM implementation in internal/repository/scheduled_task.go

## Phase 3: Create and Manage Scheduled Tasks (User Story 1)
- [ ] [ST-007] [P1] [US1] Create valid request payloads and DTOs in internal/http/request/scheduler.go
- [ ] [ST-008] [P1] [US1] Implement Create, Update, and SoftDelete logic in internal/service/scheduler.go calculating `next_run_at` via `robfig/cron` v3
- [ ] [ST-009] [P1] [US1] Write unit tests in internal/service/scheduler_test.go verifying business logic, `next_run_at` calculations, and Audit Log emissions
- [ ] [ST-010] [P1] [US1] Implement POST, PUT, DELETE REST endpoints in internal/http/handler/scheduler.go with Casbin RBAC filters

## Phase 4: Automated Recurring Execution (User Story 2)
- [ ] [ST-011] [P2] [US2] Create SchedulerEngine background worker in internal/service/scheduler_engine.go with a ticker for evaluating Cron rules
- [ ] [ST-012] [P2] [US2] Enforce concurrency guards and locking safely inside internal/service/scheduler_engine.go to enable exactly-once distributed dispatch
- [ ] [ST-013] [P2] [US2] Emit execution events and calculate the subsequent `next_run_at` value following a worker dispatch within internal/service/scheduler_engine.go
- [ ] [ST-014] [P2] [US2] Write unit tests mimicking cluster deployment to functionally verify the Exactly-Once Dispatch capability

## Phase 5: Manual On-Demand Task Triggering (User Story 3)
- [ ] [ST-015] [P3] [US3] Hook manual dispatch rules in internal/service/scheduler.go and ensure execution history updates
- [ ] [ST-016] [P3] [US3] Implement `POST /api/v1/scheduled-tasks/:id/trigger` mapped to 202 Accepted in internal/http/handler/scheduler.go

## Phase 6: Task List, Inspection, and Operational Visibility (User Story 4)
- [ ] [ST-017] [P4] [US4] Construct list, pagination, and fetch by ID queries in internal/service/scheduler.go
- [ ] [ST-018] [P4] [US4] Assign `GET /api/v1/scheduled-tasks` and `GET /api/v1/scheduled-tasks/:id` pathways inside internal/http/handler/scheduler.go

## Final Phase: Polish
- [ ] [ST-019] [P1] Register router handlers and append dependency wiring in internal/http/server.go
- [ ] [ST-020] [P1] Wire dependencies natively in cmd/api/main.go ensuring elegantly orchestrated Start/Stop callbacks on `SchedulerEngine` for graceful shutdown
- [ ] [ST-021] [P2] Develop End-to-End API Integration test executing Scheduler operations bounded to testcontainers in tests/integration/scheduler_test.go