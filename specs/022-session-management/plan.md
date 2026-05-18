# Implementation Plan: Session Management (022)

**Feature Branch**: `022-session-management`
**Created**: 2026-05-18
**Status**: Draft
**Spec**: [spec.md](./spec.md)

---

## Pre-Implementation Analysis (Metis Consultation)

### Critical Bugs Discovered

**BUG-1: `GetTokenID()` Always Returns `(uuid.Nil, false)`**
- `generateTokenID()` in `internal/auth/jwt.go:94` returns `fmt.Sprintf("%d", time.Now().UnixNano())` — a numeric string like `"1716012345678901234"`
- `GetTokenID()` in `internal/http/middleware/jwt.go:155` calls `uuid.Parse(claims.ID)` which ALWAYS fails on numeric strings
- **Impact**: The `IsCurrent` comparison in `session.go:49` (`session.ID == currentTokenID`) NEVER matches. The entire session listing shows `IsCurrent: false` for every session.
- **Fix**: Change `generateTokenID()` to return `uuid.New().String()` AND add `AccessTokenJTI` field to `RefreshToken` so the JTI is linkable to the refresh token.

**BUG-2: `DeleteExpired` Will Silently Change Behavior with `DeletedAt`**
- Currently `DeleteExpired` does a hard delete because `RefreshToken` has no `DeletedAt`
- Adding `gorm.DeletedAt` makes GORM's `.Delete()` perform a soft-delete instead
- **Impact**: `DeleteExpired` will stop actually removing expired tokens — it will just set `deleted_at`
- **Fix**: Rename to `CleanupExpired` and document that it now soft-deletes. Ensure `FindByHash`, `RevokeFamily`, `FindFamilyTokens` use `Unscoped()` since they must find tokens regardless of soft-delete state.

### Design Decisions (from Metis Analysis)

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Route path | `/api/v1/sessions` (keep existing) | Routes already exist at this path; changing breaks clients |
| Handler placement | New `SessionHandler` struct in `session.go` (overwrite existing) | AuthHandler already has 6+ endpoints; clean separation |
| Soft-delete on RefreshToken | Add `gorm.DeletedAt` with `Unscoped()` audit | Reaper soft-deletes; auth queries must find all tokens |
| "Oldest" session for eviction | Use `created_at` | Predictable, intuitive, no dependency on new column |
| Max session enforcement | Synchronous during Login | Atomic check-add-evict cycle; fast operation |
| Current session identification | `AccessTokenJTI` field on RefreshToken | JWT `jti` stored during Login, compared via `GetTokenID()` |
| `generateTokenID()` fix | Return `uuid.New().String()` | Makes `GetTokenID()` work correctly |

---

## Implementation Steps

### Step 1: Fix `generateTokenID()` and Add `AccessTokenJTI` to RefreshToken Entity

**Files Changed:**
- `internal/auth/jwt.go` — Change `generateTokenID()` to return `uuid.New().String()`
- `internal/domain/refresh_token.go` — Add `AccessTokenJTI` field, add business methods

**Why first**: This is the foundational bug that makes `IsCurrent` comparison work. Every subsequent step depends on correct token identification.

**Changes:**

```go
// internal/auth/jwt.go
// BEFORE:
func generateTokenID() string {
    return fmt.Sprintf("%d", time.Now().UnixNano())
}

// AFTER:
func generateTokenID() string {
    return uuid.New().String()
}
```

```go
// internal/domain/refresh_token.go — add field
type RefreshToken struct {
    // ... existing fields ...
    AccessTokenJTI string    `gorm:"size:36;index" json:"-"` // Links to JWT jti for IsCurrent comparison
    LastActiveAt   *time.Time `json:"last_active_at,omitempty"` // Updated on token refresh
    Browser        string     `gorm:"size:100" json:"browser,omitempty"`   // Parsed browser name/version
    OS             string     `gorm:"size:100" json:"os,omitempty"`        // Parsed OS name/version
    DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`                    // Soft delete (reaper)
}
```

**Validation**: Run `go build ./...` and `go vet ./...` after changes.

---

### Step 2: Create Database Migration

**Files Created:**
- `migrations/000028_session_management.up.sql`
- `migrations/000028_session_management.down.sql`

**Migration UP:**

```sql
-- Add session management columns to refresh_tokens
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS access_token_jti VARCHAR(36);
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS last_active_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS browser VARCHAR(100);
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS os VARCHAR(100);
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMP WITH TIME ZONE;

-- Create indexes for session management queries
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_access_token_jti ON refresh_tokens(access_token_jti);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_deleted_at ON refresh_tokens(deleted_at);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_active ON refresh_tokens(user_id, revoked_at, expires_at) WHERE deleted_at IS NULL;

-- Comment
COMMENT ON COLUMN refresh_tokens.access_token_jti IS 'Links refresh token to access token JTI for session identification';
COMMENT ON COLUMN refresh_tokens.last_active_at IS 'Timestamp of last token refresh activity';
COMMENT ON COLUMN refresh_tokens.browser IS 'Parsed browser name and version from User-Agent';
COMMENT ON COLUMN refresh_tokens.os IS 'Parsed OS name and version from User-Agent';
```

**Migration DOWN:**

```sql
-- Remove session management columns from refresh_tokens
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS access_token_jti;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS last_active_at;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS browser;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS os;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS deleted_at;

-- Drop indexes
DROP INDEX IF EXISTS idx_refresh_tokens_access_token_jti;
DROP INDEX IF EXISTS idx_refresh_tokens_deleted_at;
DROP INDEX IF EXISTS idx_refresh_tokens_user_active;
```

---

### Step 3: Add Repository Methods and Audit Unscoped()

**Files Changed:**
- `internal/repository/refresh_token.go` — Add new methods, audit existing for `Unscoped()`

**New methods:**

```go
// RefreshTokenRepository additions
CountActiveByUserID(ctx context.Context, userID uuid.UUID) (int64, error)        // For max session enforcement
FindActiveByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error) // Active, non-revoked, non-expired, non-deleted
UpdateLastActive(ctx context.Context, id uuid.UUID) error                         // Update last_active_at
CleanupExpired(ctx context.Context, retentionDays int) (int64, error)             // Soft-delete expired tokens
FindByAccessTokenJTI(ctx context.Context, jti string) (*domain.RefreshToken, error) // Find by JTI
SoftDeleteByID(ctx context.Context, id uuid.UUID) error                           // Admin soft-delete
```

**Unscoped() audit** — methods that MUST use `Unscoped()`:
- `FindByHash` — token validation during refresh must find tokens regardless of soft-delete
- `RevokeFamily` — rotation attack detection must find all family tokens
- `FindFamilyTokens` — family lookup for revocation
- `DeleteExpired` → renamed to `CleanupExpired` — uses `Unscoped().Where("expires_at < ?", now).Delete()` for soft-delete

---

### Step 4: Create SessionConfig

**Files Created:**
- `internal/config/session.go`

**Pattern**: Follow `internal/config/analytics.go`

```go
package config

import "time"

type SessionConfig struct {
    MaxSessions      int           `mapstructure:"max_sessions"`
    ReaperInterval   time.Duration `mapstructure:"reaper_interval"`
    RetentionDays    int           `mapstructure:"retention_days"`
    DefaultPageSize  int           `mapstructure:"default_page_size"`
    MaxPageSize      int           `mapstructure:"max_page_size"`
}

func DefaultSessionConfig() SessionConfig {
    return SessionConfig{
        MaxSessions:      10,
        ReaperInterval:   60 * time.Minute,
        RetentionDays:    90,
        DefaultPageSize:  20,
        MaxPageSize:      100,
    }
}
```

---

### Step 5: Create SessionService

**Files Created:**
- `internal/service/session.go`

**Dependencies:**
- `repository.RefreshTokenRepository`
- `*service.AuditService`
- `*permission.Enforcer`
- `*slog.Logger`
- `config.SessionConfig`

**Methods to migrate from AuthService:**

| AuthService Method | SessionService Method | Changes |
|---|---|---|
| `GetActiveSessions(ctx, userID)` | `ListSessions(ctx, userID)` | Use `FindActiveByUserID` instead of in-memory filter; enrich with parsed browser/OS |
| `RevokeSession(ctx, userID, sessionID)` | `RevokeSession(ctx, userID, sessionID)` | Add audit logging, EventBus event emission, ownership verification |
| `RevokeAllOtherSessions(ctx, userID, currentTokenID)` | `RevokeAllOtherSessions(ctx, userID, currentJTI)` | Add audit logging, EventBus event emission, use `AccessTokenJTI` for current identification |

**New methods:**

| Method | Purpose |
|---|---|
| `CreateSession(ctx, userID, sessionInfo)` | Create refresh token with device metadata, enforce max sessions |
| `EnforceMaxSessions(ctx, userID)` | Revoke oldest if count exceeds MaxSessions |
| `UpdateSessionActivity(ctx, id)` | Update `last_active_at` on refresh |
| `TriggerCleanup(ctx)` | Manually trigger reaper (admin endpoint) |

**AuthService delegation**: After migration, AuthService methods become thin wrappers:
```go
func (s *AuthService) GetActiveSessions(ctx context.Context, userID uuid.UUID) ([]*domain.RefreshToken, error) {
    return s.sessionService.ListSessions(ctx, userID)
}
```

---

### Step 6: Create SessionHandler

**Files Changed:**
- `internal/http/handler/session.go` — **Overwrite** with new `SessionHandler` struct

**Handler struct:**

```go
type SessionHandler struct {
    sessionService *service.SessionService
    auditService   *service.AuditService
    enforcer       *permission.Enforcer
}
```

**Endpoints (keep existing route paths):**

| Method | Path | Permission | Description |
|--------|------|------------|-------------|
| GET | `/sessions` | `session:view` | List user's active sessions |
| DELETE | `/sessions/:id` | `session:view` (+ owner check) | Revoke specific session |
| DELETE | `/sessions` | `session:view` | Revoke all except current |
| DELETE | `/sessions?user_id={id}` | `session:revoke_all` | Admin revoke all for user |

**Key handler logic:**
- Extract `UserAgent` and `IPAddress` from `c.Request()` for session enrichment
- Use `middleware.GetTokenID(c)` to identify current session (JTI-based)
- Use `RequirePermission(enforcer, "session", "view")` middleware for listing
- Use `RequirePermission(enforcer, "session", "manage")` middleware for deletion
- Use response envelope pattern (`response.SuccessWithContext`)

---

### Step 7: Modify AuthService Login and Refresh

**Files Changed:**
- `internal/service/auth.go` — Modify `Login()` and `Refresh()` to capture session metadata

**Changes to Login():**

```go
// Add SessionInfo parameter or struct
type SessionInfo struct {
    UserAgent string
    IPAddress string
    JTI       string // Access token JTI for IsCurrent comparison
}

// In Login method, after generating access token:
// 1. Parse UA for browser/OS
// 2. Store JTI + session metadata on RefreshToken
refreshToken.AccessTokenJTI = sessionInfo.JTI
refreshToken.UserAgent = sessionInfo.UserAgent
refreshToken.IPAddress = sessionInfo.IPAddress
refreshToken.Browser = parsedBrowser
refreshToken.OS = parsedOS
refreshToken.DeviceName = parsedDeviceName
```

**Changes to Refresh():**

```go
// After successful token rotation:
// 1. Update last_active_at on the new token
// 2. Store new JTI on the new RefreshToken
newToken.LastActiveAt = &now
newToken.AccessTokenJTI = newJTI
```

**No breaking changes**: Login handler already has access to `echo.Context` and can extract UA/IP. The method signature changes to accept `SessionInfo`, which the handler constructs.

---

### Step 8: Create Session Events and Reaper

**Files Created:**
- `internal/domain/session_events.go` — Event type constants for EventBus
- `internal/service/session_reaper.go` — Background goroutine for cleanup

**session_events.go:**

```go
package domain

const (
    EventSessionCreated = "auth.session.created"
    EventSessionRevoked = "auth.session.revoked"
)

type SessionEvent struct {
    UserID    uuid.UUID `json:"user_id"`
    SessionID uuid.UUID `json:"session_id"`
    JTI       string    `json:"jti,omitempty"`
    OrgID     uuid.UUID `json:"org_id,omitempty"`
}
```

**session_reaper.go** — Follow `ActivityReaper` pattern:
- `NewSessionReaper(repo, config, logger) *SessionReaper`
- `Start(ctx context.Context)` — goroutine with ticker
- `Stop()` — cancel context
- `run()` — calls `repo.CleanupExpired(ctx, retentionDays)`
- Fail-open: log errors and continue
- Graceful shutdown: drain goroutine before exit

**Startup wiring** (`cmd/api/main.go`):
```go
sessionReaper := service.NewSessionReaper(tokenRepo, cfg.Session, slog.Default())
sessionReaper.Start(ctx)
// ... graceful shutdown: server → eventBus → activityReaper → analyticsReaper → idempotencyService → sessionReaper → workers → enforcer → db → redis
```

---

### Step 9: Wire Everything in main.go

**Files Changed:**
- `cmd/api/main.go` — Wire SessionService, SessionHandler, SessionReaper, EventBus subscriptions

**Wiring order:**

```go
// 1. Create SessionService
sessionService := service.NewSessionService(
    tokenRepo, auditService, enforcer, slog.Default(), cfg.Session, eventBus,
)

// 2. Create SessionHandler
sessionHandler := handler.NewSessionHandler(sessionService, auditService, enforcer)

// 3. Register routes (under /sessions group, existing path)
sessionHandler.RegisterRoutes(v1, jwtSecret)

// 4. Subscribe to EventBus
sessionService.SubscribeToEventBus(eventBus)

// 5. Start reaper
sessionReaper := service.NewSessionReaper(tokenRepo, cfg.Session, slog.Default())
sessionReaper.Start(ctx)

// 6. Inject SessionService into AuthService
authService.SetSessionService(sessionService)

// 7. Stop reaper in graceful shutdown
sessionReaper.Stop()
```

**Permission seeding:**

```go
// Add to permission sync in main.go
{Resource: "session", Action: "view", Description: "View active sessions"},
{Resource: "session", Action: "manage", Description: "Revoke sessions"},
{Resource: "session", Action: "revoke_all", Description: "Revoke sessions for other users"},
```

---

### Step 10: Unit and Integration Tests

**Files Created:**
- `internal/service/session_test.go` — SessionService unit tests
- `internal/http/handler/session_test.go` — SessionHandler unit tests
- `internal/repository/refresh_token_test.go` — New repository method tests
- `tests/integration/session_test.go` — Integration tests (testcontainers)

**Test priorities (80% coverage target):**

1. `TestListSessions` — verify active sessions returned with device info
2. `TestListSessions_IsCurrent` — verify JTI-based comparison works (BUG-1 fix validation)
3. `TestRevokeSession` — verify session revoked, refresh token invalidated
4. `TestRevokeSession_CurrentSessionBlocked` — verify cannot revoke current session
5. `TestRevokeAllOtherSessions` — verify all except current revoked
6. `TestRevokeAllOtherSessions_SingleSession` — verify no error when only 1 session
7. `TestEnforceMaxSessions` — verify oldest evicted when limit exceeded
8. `TestEnforceMaxSessions_UnderLimit` — verify nothing evicted when under limit
9. `TestCreateSession_CapturesMetadata` — verify UA/IP/browser/OS stored
10. `TestRefresh_UpdatesLastActive` — verify `last_active_at` updated on refresh
11. `TestReaper_SoftDeletesExpired` — verify reaper sets `deleted_at` on expired tokens
12. `TestFindByHash_Unscoped_FindsSoftDeleted` — verify auth flow still works after soft-delete
13. `TestRevokeFamily_Unscoped` — verify family revocation works on soft-deleted tokens

---

## Dependency Graph

```
Step 1 (Bug fix: generateTokenID + AccessTokenJTI)
  ↓
Step 2 (Migration)
  ↓
Step 3 (Repository methods + Unscoped audit)
  ↓
Step 4 (SessionConfig)
  ↓
Step 5 (SessionService)
  ↓
Step 6 (SessionHandler) → Step 7 (AuthService modifications)
  ↓                                    ↓
Step 8 (Events + Reaper)            ← ─ ─ ┘
  ↓
Step 9 (Wiring in main.go)
  ↓
Step 10 (Tests)
```

Steps 4, 5, 6, 7 can be partially parallelized (4 is independent, 5-7 are sequential).

---

## Risk Assessment

| Risk | Severity | Mitigation |
|------|----------|------------|
| `DeletedAt` breaks auth queries | HIGH | Unscoped() audit on FindByHash, RevokeFamily, FindFamilyTokens |
| `IsCurrent` comparison broken | HIGH | Fix generateTokenID() to return UUID; store JTI in RefreshToken |
| Login signature change breaks callers | MEDIUM | Pass SessionInfo as optional parameter with zero-value default |
| Existing session.go stub code compilation errors | MEDIUM | Overwrite with new SessionHandler struct |
| Reaper soft-delete changes DeleteExpired semantics | LOW | Rename to CleanupExpired; document behavior change |

---

## Files Summary

### Created (7 files)
- `internal/config/session.go` — SessionConfig with defaults
- `internal/service/session.go` — SessionService (migrate from AuthService + new methods)
- `internal/service/session_reaper.go` — SessionReaper goroutine
- `internal/domain/session_events.go` — EventBus event constants
- `internal/service/session_test.go` — Unit tests
- `internal/http/handler/session_test.go` — Handler tests
- `migrations/000028_session_management.up.sql` + `.down.sql`

### Modified (7 files)
- `internal/auth/jwt.go` — Fix `generateTokenID()` to return UUID
- `internal/domain/refresh_token.go` — Add `AccessTokenJTI`, `LastActiveAt`, `Browser`, `OS`, `DeletedAt` fields
- `internal/repository/refresh_token.go` — Add new methods, audit Unscoped()
- `internal/http/handler/session.go` — Overwrite with new `SessionHandler` struct
- `internal/service/auth.go` — Modify Login/Refresh to accept SessionInfo, delegate to SessionService
- `cmd/api/main.go` — Wire SessionService, SessionHandler, SessionReaper, permissions
- `internal/http/server.go` — Route registration (if not in handler's RegisterRoutes)