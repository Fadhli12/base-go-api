-- 000030: Add rate_limit_plan_id to organizations table
-- Links each organization to a rate limit plan for per-plan rate limiting.

ALTER TABLE organizations
    ADD COLUMN rate_limit_plan_id UUID NOT NULL
        DEFAULT 'a0000000-0000-0000-0000-000000000001'
        REFERENCES rate_limit_plans(id) ON DELETE SET NULL;

CREATE INDEX idx_organizations_rate_limit_plan_id ON organizations(rate_limit_plan_id);