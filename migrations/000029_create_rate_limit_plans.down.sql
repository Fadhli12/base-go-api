-- 000029: Drop rate_limit_plans table (rollback)

DROP TRIGGER IF EXISTS trg_rate_limit_plans_updated_at ON rate_limit_plans;
DROP FUNCTION IF EXISTS update_rate_limit_plans_updated_at();
DROP TABLE IF EXISTS rate_limit_plans;