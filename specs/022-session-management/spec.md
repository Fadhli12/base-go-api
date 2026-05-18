# Feature Specification: Session Management

**Feature Branch**: `022-session-management`  
**Created**: 2026-05-18  
**Status**: Draft  
**Input**: User description: "Session Management - list active sessions, revoke individual sessions, and log out everywhere. Complements existing JWT auth with device tracking and session revocation."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - View Active Sessions (Priority: P1)

As an authenticated user, I want to see all my active sessions across devices so I can identify unfamiliar logins and understand where my account is accessed.

**Why this priority**: This is the foundational capability — without visibility into sessions, users cannot make informed decisions about revoking them. It delivers immediate value on its own.

**Independent Test**: Can be fully tested by logging in from multiple devices/browsers and calling `GET /api/v1/auth/sessions` to verify all sessions appear with device info, IP, and timestamps.

**Acceptance Scenarios**:

1. **Given** a user is authenticated, **When** they call `GET /api/v1/auth/sessions`, **Then** they receive a list of all their active (non-expired, non-revoked) sessions with device name, browser, OS, IP address, last active time, and created time.
2. **Given** a user has 3 active sessions, **When** they call `GET /api/v1/auth/sessions`, **Then** they receive exactly 3 sessions, each with distinct device/browser/OS info.
3. **Given** a user has no active sessions, **When** they call `GET /api/v1/auth/sessions`, **Then** they receive an empty list (not an error).
4. **Given** a session has expired or been revoked, **When** the user lists sessions, **Then** that session does not appear in the list.

---

### User Story 2 - Revoke Individual Session (Priority: P1)

As an authenticated user, I want to revoke a specific session so I can remotely log out a device I no longer have access to or suspect is compromised.

**Why this priority**: Core security feature — revoking a single session is the most common action after discovering unauthorized access. Paired with P1 viewing, this provides complete session management.

**Independent Test**: Can be tested by creating two sessions, revoking one via `DELETE /api/v1/auth/sessions/:id`, and verifying the revoked session's refresh token no longer works while the other session remains active.

**Acceptance Scenarios**:

1. **Given** a user has an active session with ID `S1`, **When** they call `DELETE /api/v1/auth/sessions/S1`, **Then** the session is revoked (refresh token invalidated), and subsequent requests using that session's refresh token fail with 401 Unauthorized.
2. **Given** a user attempts to revoke another user's session, **When** they call `DELETE /api/v1/auth/sessions/:id` without `session:revoke_all` permission, **Then** they receive a 403 Forbidden error.
3. **Given** a session has already been revoked, **When** the user attempts to revoke it again, **Then** they receive a 404 Not Found error (already revoked sessions are not visible).
4. **Given** a user revokes their current session, **When** they try to use that session's access token, **Then** subsequent requests continue to work until the access token expires (access tokens are stateless), but the refresh token is immediately invalidated.

---

### User Story 3 - Log Out Everywhere (Priority: P2)

As an authenticated user, I want to revoke all sessions except my current one so I can secure my account after a potential compromise by cutting off all other devices.

**Why this priority**: Critical security use case ("panic button"), but depends on P1 (session listing) for context. Still independently valuable as it only needs a single endpoint.

**Independent Test**: Can be tested by creating 3 sessions, calling `DELETE /api/v1/auth/sessions` with the current session ID excluded, and verifying 2 sessions are revoked while the current session remains active.

**Acceptance Scenarios**:

1. **Given** a user has 5 active sessions, **When** they call `DELETE /api/v1/auth/sessions` (revoke all), **Then** all sessions except the current one are revoked, and only 1 session remains active.
2. **Given** a user has only 1 active session (the current one), **When** they call `DELETE /api/v1/auth/sessions`, **Then** their current session remains active and no error occurs.
3. **Given** a user is authenticated with a session, **When** they call `DELETE /api/v1/auth/sessions` (revoke all), **Then** the current session's refresh token continues to work normally for refresh operations.

---

### User Story 4 - Admin Revokes Sessions for Another User (Priority: P2)

As an administrator with `session:revoke_all` permission, I want to revoke all sessions for a specific user account so I can secure a compromised account without waiting for the user to act.

**Why this priority**: Admin capability is essential for incident response but can be deferred until core user-facing management is built.

**Independent Test**: Can be tested by having an admin user call `DELETE /api/v1/auth/sessions?user_id={target_user_id}` and verifying all of the target user's sessions are revoked.

**Acceptance Scenarios**:

1. **Given** an admin with `session:revoke_all` permission, **When** they call `DELETE /api/v1/auth/sessions?user_id={target_user_id}`, **Then** all sessions for the target user are revoked.
2. **Given** a regular user without `session:revoke_all` permission, **When** they attempt to revoke sessions for another user, **Then** they receive a 403 Forbidden error.
3. **Given** an admin revokes all sessions for a user, **When** that user attempts to use any refresh token, **Then** all refresh token operations fail with 401 Unauthorized.

---

### User Story 5 - Automatic Expired Session Cleanup (Priority: P3)

As the system administrator, I want expired and revoked sessions to be automatically cleaned up so the sessions table does not grow unbounded and query performance remains fast.

**Why this priority**: Operational hygiene feature that prevents table bloat. Important for production but not blocking for core functionality.

**Independent Test**: Can be tested by creating sessions with past expiration times, running the cleanup reaper, and verifying those sessions are soft-deleted.

**Acceptance Scenarios**:

1. **Given** sessions exist that expired more than the retention period ago, **When** the session reaper runs, **Then** those sessions are soft-deleted (marked with `deleted_at`).
2. **Given** the session reaper is configured with a 60-second interval, **When** the server starts, **Then** the reaper goroutine begins ticking at the configured interval and cleans up expired sessions periodically.

---

### Edge Cases

- What happens when a user tries to revoke a session that belongs to another user (without admin permission)? → 403 Forbidden
- What happens when a user's session count exceeds the configured maximum (default 10)? → Oldest session is automatically revoked to make room for the new one.
- What happens when the reaper fails to clean up sessions due to a database error? → Error is logged, reaper continues on next tick (fail-open approach).
- What happens when a refresh token is used after its associated session is revoked? → 401 Unauthorized, user must re-authenticate.
- What happens when two concurrent requests attempt to revoke the same session? → Only one succeeds; the second receives 404 Not Found since revoked sessions are excluded from queries.
- What happens when the device/browser info cannot be parsed from User-Agent? → Session is created with "Unknown" device/browser/OS fields.
- What happens when IP address is behind a load balancer (X-Forwarded-For)? → The first IP from X-Forwarded-For is used; if not present, RemoteAddr is used.
- What happens when `DELETE /api/v1/auth/sessions` is called with an empty sessions list for the user? → Returns 200 OK with no changes (idempotent).

## Clarifications

### Session 2026-05-18

- Q: Should we create a new `sessions` table or extend the existing `refresh_tokens` table? → A: **Extend the existing `refresh_tokens` table** with additional columns (`last_active_at`, `browser`, `os`) via migration. No new `sessions` table. The existing `RefreshToken` entity already has `user_agent`, `ip_address`, `device_name` fields (migration 000011). The "session" concept maps 1:1 to a refresh token — adding columns avoids data duplication and leverages existing `GetActiveSessions()`, `RevokeSession()`, `RevokeAllOtherSessions()` methods.
- Q: Should session endpoints be a separate `/api/v1/sessions` path or extend `/api/v1/auth/`? → A: **Extend the auth path** `/api/v1/auth/sessions` — keeps all auth-related endpoints together in the existing AuthHandler (or a new SessionHandler registered under the auth route group), leveraging the existing auth middleware chain and avoiding a separate permission namespace.
- Q: How should expired session cleanup work — new SessionReaper goroutine or extend AuthService logout? → A: **New `SessionReaper` goroutine** following the established `ActivityReaper`/`AnalyticsReaper` pattern — separate struct with `Start(ctx)`/`Stop()`, runs at configurable interval, calls repo to soft-delete expired refresh tokens. Clean separation of concerns consistent with codebase conventions.
- Q: Extend existing AuthHandler or create new SessionHandler? → A: **New `SessionHandler`** in `internal/http/handler/session.go`, registered under the same `/api/v1/auth/` route group. Follows project convention of one handler per domain. The existing `AuthHandler` already handles 6 endpoints — adding more would make it unwieldy.
- Q: New SessionService or extend AuthService? → A: **New `SessionService`** in `internal/service/session.go` — handles session listing, revocation, reaper, max session enforcement, EventBus events, and audit logging. Existing `GetActiveSessions`/`RevokeSession`/`RevokeAllOtherSessions` methods migrate FROM AuthService TO SessionService. Clean single responsibility: AuthService = auth flow, SessionService = session lifecycle.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST create a session record when a user successfully logs in, capturing device name, browser, OS, IP address, and user-agent string.
- **FR-002**: System MUST extend the existing `RefreshToken` entity with `last_active_at`, `browser`, and `os` columns (via migration `000028_session_management.up.sql`). Revoking a session means revoking its associated refresh token — they are the same record.
- **FR-003**: System MUST parse the User-Agent header to extract device name, browser name/version, and OS name/version at session creation time.
- **FR-004**: System MUST capture the client IP address from X-Forwarded-For (first value) or RemoteAddr at session creation time.
- **FR-005**: System MUST allow authenticated users to list all their active (non-expired, non-revoked) sessions.
- **FR-006**: System MUST allow users to revoke any of their own individual sessions by session ID.
- **FR-007**: System MUST allow users to revoke all their sessions except the current one ("log out everywhere").
- **FR-008**: System MUST invalidate the refresh token associated with a revoked session immediately upon revocation.
- **FR-009**: System MUST allow administrators with `session:revoke_all` permission to revoke all sessions for any user.
- **FR-010**: System MUST enforce a configurable maximum number of concurrent sessions per user (default: 10), automatically revoking the oldest session when exceeded.
- **FR-011**: System MUST update the `last_active_at` timestamp on a session whenever the associated refresh token is used for a token refresh.
- **FR-012**: System MUST run a dedicated `SessionReaper` background goroutine (following the `ActivityReaper`/`AnalyticsReaper` pattern) that soft-deletes expired refresh tokens at a configurable interval (default: 1 hour), with `Start(ctx)`/`Stop()` lifecycle methods and graceful shutdown integration.
- **FR-013**: System MUST log audit events for session creation, revocation, and bulk revocation operations.
- **FR-014**: System MUST publish EventBus events for session creation (`auth.session.created`) and revocation (`auth.session.revoked`).
- **FR-015**: System MUST NOT reveal session details of one user to another user (except admins with `session:revoke_all`).
- **FR-016**: System MUST return 404 Not Found when attempting to revoke a session that does not exist or has already been revoked.
- **FR-017**: System MUST soft-delete expired/revoked refresh tokens via a `deleted_at` column (new in migration `000028_session_management.up.sql`), adding GORM soft-delete support to the `RefreshToken` entity, preserving audit trail.
- **FR-018**: System MUST support organization-scoped session listing for admins within their organization domain.

### Key Entities

- **RefreshToken (extended)**: The existing `internal/domain/refresh_token.go` entity already maps 1:1 to a login session. This feature extends it with `last_active_at` (timestamp updated on token refresh), `browser` (parsed browser name/version, e.g. "Chrome 120"), and `os` (parsed OS name/version, e.g. "Windows 11"). The existing fields `user_agent` (raw header), `ip_address`, and `device_name` are retained. The `RefreshToken` IS the session — no separate `Session` entity or table. Migration `000028_session_management.up.sql` adds the new columns.
- **DeviceInfo (parsed)**: Parsed from the raw `User-Agent` header at login time into structured `browser` and `os` fields. The existing `device_name` field (already present from migration 000011) continues to store the device name. "Unknown" is used when parsing fails.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Users can view all their active sessions within 500ms for up to 50 concurrent sessions.
- **SC-002**: Session revocation takes effect immediately for refresh token operations (subsequent refresh attempts fail within 1 second).
- **SC-003**: The session reaper processes expired sessions at the configured interval without impacting API response times (less than 1% overhead on p95 latency).
- **SC-004**: Users can successfully identify and revoke unauthorized sessions through the session list, completing the "discover and revoke" workflow in under 30 seconds.
- **SC-005**: The "log out everywhere" operation completes within 2 seconds even with 50 concurrent sessions.
- **SC-006**: 80%+ test coverage on session service business logic (constitution requirement).

## Assumptions

- Users have stable internet connectivity for session management operations.
- The existing `RefreshToken` entity and `refresh_tokens` table will be extended (not replaced). No separate `sessions` table — the RefreshToken IS the session.
- Session management complements the existing JWT auth system — access tokens remain stateless and are not tracked per-session.
- User-Agent parsing will use a well-established Go library (e.g., `mssola/user_agent` or similar) for device/browser/OS extraction.
- The maximum sessions per user (default 10) is configurable via environment variable.
- Mobile app support is NOT in scope for v1 — the User-Agent header is sufficient for web and basic device identification.
- Organization-scoped session listing requires the existing organization RBAC infrastructure.
- Audit logging follows the existing 9-parameter `LogAction` pattern used throughout the codebase.
- Endpoints live under `/api/v1/auth/sessions` (not a separate `/api/v1/sessions` path group).
- The `SessionService` will absorb `GetActiveSessions`, `RevokeSession`, and `RevokeAllOtherSessions` from `AuthService`, which will delegate to `SessionService` for backward compatibility if needed.
- A dedicated `SessionReaper` goroutine (following `ActivityReaper`/`AnalyticsReaper` pattern) handles expired session cleanup, independent of AuthService logout flow.