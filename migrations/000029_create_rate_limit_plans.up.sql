-- 000029: Create rate_limit_plans table
-- Stores per-plan rate limiting configurations.
-- Organizations are assigned a rate limit plan that determines their API quota.

CREATE TABLE rate_limit_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    requests_per_window INTEGER NOT NULL CHECK (requests_per_window >= 0),
    window_seconds INTEGER NOT NULL CHECK (window_seconds >= 0),
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    is_unlimited BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP WITH TIME ZONE,

    CONSTRAINT chk_requests_or_unlimited CHECK (is_unlimited = TRUE OR requests_per_window > 0)
);

-- Seed system plans
INSERT INTO rate_limit_plans (id, name, requests_per_window, window_seconds, is_system, is_unlimited) VALUES
    ('a0000000-0000-0000-0000-000000000001', 'free', 100, 60, TRUE, FALSE),
    ('a0000000-0000-0000-0000-000000000002', 'pro', 1000, 3600, TRUE, FALSE),
    ('a0000000-0000-0000-0000-000000000003', 'enterprise', 0, 0, TRUE, TRUE)
ON CONFLICT (id) DO NOTHING;

-- Partial unique index for soft-delete (name must be unique among non-deleted plans)
CREATE UNIQUE INDEX uq_rate_limit_plans_name ON rate_limit_plans(name) WHERE deleted_at IS NULL;

-- Auto-update trigger
CREATE OR REPLACE FUNCTION update_rate_limit_plans_updated_at()
RETURNS TRIGGER AS $$
BEGIN NEW.updated_at = NOW(); RETURN NEW; END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_rate_limit_plans_updated_at
    BEFORE UPDATE ON rate_limit_plans
    FOR EACH ROW EXECUTE FUNCTION update_rate_limit_plans_updated_at();