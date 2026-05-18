# Tasks: Session Management (022)

**Input**: Design documents from `/specs/022-session-management/`
**Prerequisites**: plan.md (required), spec.md (required)

**Tests**: 80%+ test coverage required by constitution. Test tasks included for all user stories.

**Organization**: Tasks grouped by user story for independent implementation and testing.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Fix blocking bug and create foundational schema/config changes that all stories depend on.

- [ ] T001 Fix `generateTokenID()` to return UUID string instead of nanosecond timestamp in `internal/auth/jwt.go` — this unblocks the `IsCurrent` comparison bug (BUG-1)
- [ ] T002 Add `AccessTokenJTI`, `LastActiveAt`, `Browser`, `OS`, `DeletedAt` fields to `RefreshToken` entity in `internal/domain/refresh_token.go`
- [ ] T003 Create migration `000028_session_management.up.sql` and `000028_session_management.down.sql` — adds `access_token_jti`, `last_active_at`, `browser`, `os`, `deleted_at` columns to `refresh_tokens` plus index on `(user_id, revoked_at, expires_at) WHERE deleted_at IS NULL`
- [ ] T004 [P] Create `SessionConfig` in `internal/config/session.go` — follows `AnalyticsConfig` pattern with `MaxSessions`, `ReaperInterval`, `RetentionDays`, `DefaultPageSize`, `MaxPageSize` and `DefaultSessionConfig()` constructor
- [ ] T005 [P] Create `internal/domain/session_events.go` — event type constants `EventSessionCreated` and `EventSessionRevoked`, plus `SessionEvent` struct with `UserID`, `SessionID`, `JTI`, `OrgID` fields

**Checkpoint**: Bug fix + entity + migration + config + events ready. All subsequent phases depend on this.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Repository layer changes and Unscoped() audit that ALL user stories depend on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T006 Add new methods to `RefreshTokenRepository` interface and implementation in `internal/repository/refresh_token.go`: `CountActiveByUserID`, `FindActiveByUserID`, `UpdateLastActive`, `CleanupExpired` (returns `int64, error`), `FindByAccessTokenJTI`, `SoftDeleteByID`
- [ ] T007 Audit ALL existing repository methods for `Unscoped()` requirements: `FindByHash`, `FindFamilyTokens`, `RevokeFamily` MUST use `Unscoped()` — these must find tokens regardless of soft-delete state. Rename `DeleteExpired` to `CleanupExpired` with `int64` return type.
- [ ] T008 Update `RefreshTokenRepository` interface mock(s) in test files to match new method signatures (if mock exists)

**Checkpoint**: Repository layer ready with all new methods and Unscoped() audit complete.

---

## Phase 3: User Story 1 - View Active Sessions (Priority: P1) 🎯 MVP

**Goal**: Authenticated users can list all their active sessions with device info, browser, OS, IP, and `IsCurrent` flag.

**Independent Test**: Login from multiple clients, call `GET /api/v1/sessions`, verify all sessions appear with correct `IsCurrent` designation for the requesting session.

### Tests for User Story 1

- [ ] T009 [US1] Unit test: `TestListSessions_ReturnsActiveSessions` in `internal/service/session_test.go` — verify `FindActiveByUserID` called, `IsCurrent` set correctly via `AccessTokenJTI` match
- [ ] T010 [P] [US1] Unit test: `TestFindByHash_Unscoped_FindsSoftDeleted` in `internal/repository/refresh_token_test.go` — verify auth flow still works after soft-delete
- [ ] T011 [P] [US1] Unit test: `TestFindActiveByUserID_ExcludesRevokedExpiredDeleted` in `internal/repository/refresh_token_test.go` — verify SQL filter excludes revoked, expired, and soft-deleted tokens

### Implementation for User Story 1

- [ ] T012 [US1] Create `SessionService` in `internal/service/session.go` — constructor with `RefreshTokenRepository`, `AuditService`, `Enforcer`, `Logger`, `SessionConfig`, `EventBus` dependencies. Implement `ListSessions(ctx, userID)` that calls `FindActiveByUserID`, enriches with `IsCurrent` flag using `AccessTokenJTI` matching, maps to response DTOs
- [ ] T013 [US1] Overwrite `internal/http/handler/session.go` with new `SessionHandler` struct — `NewSessionHandler(sessionService, auditService, enforcer)`, `ListSessions` handler extracting `userID` from JWT context, calling `sessionService.ListSessions`, returning response envelope. Add `RegisterRoutes(v1, jwtSecret)` method
- [ ] T014 [US1] Modify `AuthService.Login()` in `internal/service/auth.go` to accept `SessionInfo{UserAgent, IPAddress, JTI}` parameter, parse User-Agent for browser/OS, populate `AccessTokenJTI`, `Browser`, `OS`, `DeviceName`, `UserAgent`, `IPAddress` on the created `RefreshToken`
- [ ] T015 [US1] Modify auth handler in `internal/http/handler/auth.go` to construct `SessionInfo` from `echo.Context` (extract `c.Request().UserAgent()`, `c.RealIP()`, JTI from access token) and pass to `Login()`
- [ ] T016 [US1] Register session routes in `internal/http/server.go` under `/sessions` group with JWT + permission middleware (`session:view`)

**Checkpoint**: User Story 1 complete — users can list sessions with `IsCurrent` working correctly. Verify: `GET /api/v1/sessions` returns active sessions with device info.

---

## Phase 4: User Story 2 - Revoke Individual Session (Priority: P1)

**Goal**: Users can revoke a specific session by ID. Revoked sessions' refresh tokens are immediately invalidated.

**Independent Test**: Create two sessions, `DELETE /api/v1/sessions/:id` to revoke one, verify the revoked session's refresh token returns 401 while the other still works.

### Tests for User Story 2

- [ ] T017 [US2] Unit test: `TestRevokeSession_SetsRevokedAt` in `internal/service/session_test.go` — verify revocation sets `RevokedAt`, emits `auth.session.revoked` event, logs audit
- [ ] T018 [US2] Unit test: `TestRevokeSession_CurrentSessionBlocked` in `internal/service/session_test.go` — verify cannot revoke own current session (returns 400)

### Implementation for User Story 2

- [ ] T019 [US2] Add `RevokeSession(ctx, userID, sessionID)` to `SessionService` in `internal/service/session.go` — verify ownership (session belongs to user), check not current session (prevent self-revoke), set `RevokedAt`, emit `EventSessionRevoked`, log audit
- [ ] T020 [US2] Add `RevokeSession` handler to `SessionHandler` in `internal/http/handler/session.go` — extract `sessionID` from URL param, call service, return 200 with confirmation message. Prevent revoking current session by comparing `GetTokenID()` with `AccessTokenJTI`
- [ ] T021 [US2] Register `DELETE /sessions/:id` route with JWT + `session:view` middleware + owner-ship check in handler

**Checkpoint**: User Story 2 complete — users can revoke individual sessions with audit trail.

---

## Phase 5: User Story 3 - Log Out Everywhere (Priority: P2)

**Goal**: Users can revoke all sessions except their current one ("panic button").

**Independent Test**: Create 5 sessions, `DELETE /api/v1/sessions` (revoke all), verify only 1 session remains active and the `revoked_count` is 4.

### Tests for User Story 3

- [ ] T022 [US3] Unit test: `TestRevokeAllOtherSessions_RevokesAllExceptCurrent` in `internal/service/session_test.go` — verify all sessions except current are revoked
- [ ] T023 [US3] Unit test: `TestRevokeAllOtherSessions_SingleSession` in `internal/service/session_test.go` — verify no error when only 1 session (current) exists

### Implementation for User Story 3

- [ ] T024 [US3] Add `RevokeAllOtherSessions(ctx, userID, currentJTI)` to `SessionService` in `internal/service/session.go` — find current session by `AccessTokenJTI`, batch-revoke all other active sessions, emit `EventSessionRevoked` per session, log audit with count
- [ ] T025 [US3] Add `RevokeAllOtherSessions` handler to `SessionHandler` in `internal/http/handler/session.go` — extract current token JTI via `GetTokenID()`, call service, return 200 with `revoked_count`
- [ ] T026 [US3] Register `DELETE /sessions` route (all-sessions revocation) with JWT + `session:view` middleware

**Checkpoint**: User Story 3 complete — "log out everywhere" works, current session preserved.

---

## Phase 6: User Story 4 - Admin Revoke Sessions (Priority: P2)

**Goal**: Administrators with `session:revoke_all` permission can revoke all sessions for any user by `user_id` query parameter.

**Independent Test**: As admin user, call `DELETE /api/v1/sessions?user_id={target_user_id}`, verify all target user's sessions are revoked.

### Tests for User Story 4

- [ ] T027 [US4] Unit test: `TestAdminRevokeAllSessions_RevokesTargetUser` in `internal/service/session_test.go` — admin can revoke all sessions for another user
- [ ] T028 [US4] Unit test: `TestAdminRevokeAllSessions_PermissionDenied` in `internal/service/session_test.go` — non-admin without `session:revoke_all` permission gets 403

### Implementation for User Story 4

- [ ] T029 [US4] Add admin revocation logic to `RevokeAllOtherSessions` or new `AdminRevokeAllSessions(ctx, targetUserID)` in `SessionService` — revoke ALL sessions for target user (no current-session exclusion), emit events, audit log
- [ ] T030 [US4] Add admin revoke handler to `SessionHandler` — check `session:revoke_all` permission via enforcer, extract `user_id` query param, call service, return 200 with `revoked_count`
- [ ] T031 [US4] Seed permissions in `cmd/api/main.go`: `{Resource: "session", Action: "view"}`, `{Resource: "session", Action: "manage"}`, `{Resource: "session", Action: "revoke_all"}`

**Checkpoint**: User Story 4 complete — admin can revoke sessions for any user.

---

## Phase 7: User Story 5 - Automatic Expired Session Cleanup (Priority: P3)

**Goal**: Background reaper soft-deletes expired/revoked refresh tokens at a configurable interval.

**Independent Test**: Create sessions with past expiration times, run reaper, verify those sessions have `deleted_at` set.

### Tests for User Story 5

- [ ] T032 [US5] Unit test: `TestSessionReaper_SoftDeletesExpired` in `internal/service/session_reaper_test.go` — verify reaper calls `CleanupExpired` and sets `deleted_at`
- [ ] T033 [US5] Unit test: `TestSessionReaper_FailOpen` in `internal/service/session_reaper_test.go` — verify reaper logs error and continues on database failure
- [ ] T034 [US5] Unit test: `TestSessionReaper_StartStop` in `internal/service/session_reaper_test.go` — verify `Start()` begins goroutine, `Stop()` cancels context

### Implementation for User Story 5

- [ ] T035 [US5] Create `SessionReaper` in `internal/service/session_reaper.go` — follows `ActivityReaper` pattern: `NewSessionReaper(repo, config, logger)`, `Start(ctx)`, `Stop()`, `run()` method calling `CleanupExpired` with configured `RetentionDays`, fail-open error handling, `slog` logging
- [ ] T036 [US5] Wire `SessionReaper` in `cmd/api/main.go` — create reaper instance, call `Start(ctx)` before server start, add `Stop()` to graceful shutdown order after idempotency service and before workers

**Checkpoint**: User Story 5 complete — reaper runs and soft-deletes expired tokens.

---

## Phase 8: Cross-Cutting Concerns & Integration

**Purpose**: Wire everything together, add EventBus subscriptions, update AuthService delegation, and integration tests.

- [ ] T037 Add `SessionService.SubscribeToEventBus(eventBus)` to `internal/service/session.go` — subscribe to `auth.session.created` and `auth.session.revoked` events via buffered channel (256) + goroutine bridge, following `ActivityService.SubscribeToEventBus` pattern
- [ ] T038 Modify `AuthService.Refresh()` in `internal/service/auth.go` to update `last_active_at` on the refresh token after successful rotation — call `tokenRepo.UpdateLastActive(ctx, newToken.ID)`
- [ ] T039 Add `SetSessionService(sessionService)` setter on `AuthService` in `internal/service/auth.go` — thin delegation: `GetActiveSessions`, `RevokeSession`, `RevokeAllOtherSessions` delegate to `sessionService`
- [ ] T040 Wire `SessionService` creation, `SessionHandler` registration, EventBus subscription, and `SessionReaper` startup in `cmd/api/main.go` — follow established wiring patterns (see `idempotencyService`, `activityService`, `analyticsService` examples)
- [ ] T041 Add `SessionConfig` to `Config` struct in `internal/config/config.go` and wire environment variables: `SESSION_MAX_SESSIONS`, `SESSION_REAPER_INTERVAL`, `SESSION_RETENTION_DAYS`, `SESSION_DEFAULT_PAGE_SIZE`, `SESSION_MAX_PAGE_SIZE`
- [ ] T042 [P] Integration tests in `tests/integration/session_test.go`: `TestSessionLifecycle` (login → list sessions → verify IsCurrent → revoke → verify 401), `TestMaxSessionsEnforcement` (login 11 times → oldest evicted), `TestRevokeAllOtherSessions` (3 sessions → revoke all → 1 remains), `TestAdminRevokeSessions` (admin revokes target user), `TestReaperSoftDeletesExpired` (create expired token → run reaper → verify deleted_at set)

**Checkpoint**: Full feature wired and integration-tested.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 completion — BLOCKS all user stories
- **User Stories (Phase 3-7)**: All depend on Phase 2 completion
  - US1 (Phase 3): Can start after Phase 2
  - US2 (Phase 4): Depends on US1 (needs SessionService.ListSessions, SessionHandler)
  - US3 (Phase 5): Depends on US1+US2 (needs RevokeSession in SessionService)
  - US4 (Phase 6): Depends on US2/US3 (needs revocation logic)
  - US5 (Phase 7): Depends on Phase 2 (only needs repo methods + config)
- **Cross-Cutting (Phase 8)**: Depends on all user stories

### User Story Dependencies

- **US1 (View Sessions)**: Depends on Phase 1+2 only — MVP
- **US2 (Revoke Session)**: Depends on US1 (needs SessionService and Handler)
- **US3 (Log Out Everywhere)**: Depends on US2 (needs revocation logic)
- **US4 (Admin Revoke)**: Depends on US3 (needs full revocation flow)
- **US5 (Reaper)**: Depends on Phase 2 only — can be built in parallel with US1

### Parallel Opportunities

- T004 (SessionConfig) and T005 (session_events.go) can run in parallel
- T009, T010, T011 can run in parallel (different test files)
- T017, T018 can run in parallel (different test cases)
- T032, T033, T034 can run in parallel (reaper tests)
- US5 (Reaper) can be built in parallel with US1-US4

---

## Parallel Example: Phase 2 + US5

```bash
# Phase 2 (sequential — repo changes)
Task T006: Add repository methods
Task T007: Unscoped() audit
Task T008: Update mocks

# US5 (parallel with US1 after Phase 2)
Task T032: SessionReaper test - SoftDeletesExpired
Task T033: SessionReaper test - FailOpen
Task T034: SessionReaper test - StartStop
Task T035: Create SessionReaper
Task T036: Wire reaper in main.go
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (bug fix + entity + migration + config + events)
2. Complete Phase 2: Foundational (repo methods + Unscoped audit)
3. Complete Phase 3: User Story 1 (view sessions with IsCurrent)
4. **STOP and VALIDATE**: Test `GET /api/v1/sessions` end-to-end
5. Deploy/demo if ready

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US1 → Test independently → Deploy (MVP!)
3. Add US2 → Test revoke individually → Deploy
4. Add US3 → Test "log out everywhere" → Deploy
5. Add US4 → Test admin revoke → Deploy
6. Add US5 → Test reaper → Deploy
7. Add Cross-Cutting → Full integration test → Deploy

### Bug Fix Priority

**T001 (BUG-1 fix)** MUST be first — without the `generateTokenID()` UUID fix, `IsCurrent` comparison will NEVER work. This is the single most critical change.

---

## Notes

- **BUG-1** is the highest priority fix — `generateTokenID()` returns nanosecond timestamp, `GetTokenID()` uses `uuid.Parse()` which always fails on numeric strings
- **Unscoped() audit** (T007) is the second highest priority — adding `DeletedAt` to `RefreshToken` silently changes ALL GORM queries
- `DeleteExpired` is renamed to `CleanupExpired` with `int64` return type — requires mock updates
- Login handler modification (T015) requires constructing `SessionInfo` from Echo context — NOT a breaking change to the Login method signature (adds optional parameter)
- Event subscriptions (T037) follow the established `ActivityService.SubscribeToEventBus` pattern with buffered channel + goroutine bridge
- All permission seeding happens in T031 (US4 phase) — permissions are: `session:view`, `session:manage`, `session:revoke_all`
- The `IsCurrent` comparison uses `AccessTokenJTI` field matching via `middleware.GetTokenID(c)` — JTI is stored during Login and Refresh