-- 022-session-management: Add session management columns to refresh_tokens
-- Extends refresh_tokens with fields for session identification, activity tracking,
-- browser/OS parsing, and soft-delete support for the session reaper.

-- Access token JTI for IsCurrent comparison (links refresh token to access token)
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS access_token_jti VARCHAR(36);

-- Last activity timestamp, updated on token refresh
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS last_active_at TIMESTAMP WITH TIME ZONE;

-- Parsed browser name/version from User-Agent
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS browser VARCHAR(100);

-- Parsed OS name/version from User-Agent
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS os VARCHAR(100);

-- Soft-delete column for session reaper (GORM.DeletedAt)
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMP WITH TIME ZONE;

-- Create indexes for session management queries
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_access_token_jti ON refresh_tokens(access_token_jti);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_deleted_at ON refresh_tokens(deleted_at);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_active ON refresh_tokens(user_id, revoked_at, expires_at) WHERE deleted_at IS NULL;

-- Column comments
COMMENT ON COLUMN refresh_tokens.access_token_jti IS 'Links refresh token to access token JTI for session identification';
COMMENT ON COLUMN refresh_tokens.last_active_at IS 'Timestamp of last token refresh activity';
COMMENT ON COLUMN refresh_tokens.browser IS 'Parsed browser name and version from User-Agent';
COMMENT ON COLUMN refresh_tokens.os IS 'Parsed OS name and version from User-Agent';