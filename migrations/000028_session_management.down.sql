-- 022-session-management: Rollback session management columns from refresh_tokens

-- Drop indexes
DROP INDEX IF EXISTS idx_refresh_tokens_user_active;
DROP INDEX IF EXISTS idx_refresh_tokens_deleted_at;
DROP INDEX IF EXISTS idx_refresh_tokens_access_token_jti;

-- Drop columns
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS access_token_jti;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS last_active_at;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS browser;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS os;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS deleted_at;