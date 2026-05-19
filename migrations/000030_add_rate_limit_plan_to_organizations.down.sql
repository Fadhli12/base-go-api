-- 000030: Remove rate_limit_plan_id from organizations table (rollback)

DROP INDEX IF EXISTS idx_organizations_rate_limit_plan_id;
ALTER TABLE organizations DROP COLUMN IF EXISTS rate_limit_plan_id;