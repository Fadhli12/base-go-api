-- Inbound Webhook Configs
CREATE TABLE inbound_webhook_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NULL,
    name VARCHAR(255) NOT NULL,
    provider VARCHAR(50) NOT NULL CHECK (provider IN ('stripe', 'github', 'slack', 'custom')),
    secret VARCHAR(255) NOT NULL,
    previous_secret VARCHAR(255) NULL,
    secret_rotated_at TIMESTAMPTZ NULL,
    signature_header VARCHAR(100) NULL,
    events JSONB NOT NULL DEFAULT '[]'::jsonb,
    active BOOLEAN NOT NULL DEFAULT true,
    endpoint_path VARCHAR(100) NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_inbound_webhook_configs_organization_id ON inbound_webhook_configs(organization_id);
CREATE INDEX idx_inbound_webhook_configs_active ON inbound_webhook_configs(active);
CREATE INDEX idx_inbound_webhook_configs_deleted_at ON inbound_webhook_configs(deleted_at);

-- Inbound Webhook Deliveries
CREATE TABLE inbound_webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    config_id UUID NOT NULL REFERENCES inbound_webhook_configs(id) ON DELETE CASCADE,
    organization_id UUID NULL,
    provider VARCHAR(50) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    payload JSONB NOT NULL,
    headers JSONB NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'completed', 'failed')),
    attempts INTEGER NOT NULL DEFAULT 0,
    error VARCHAR(512) NULL,
    next_retry_at TIMESTAMPTZ NULL,
    processed_at TIMESTAMPTZ NULL,
    processing_started_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_inbound_webhook_deliveries_config_id ON inbound_webhook_deliveries(config_id);
CREATE INDEX idx_inbound_webhook_deliveries_organization_id ON inbound_webhook_deliveries(organization_id);
CREATE INDEX idx_inbound_webhook_deliveries_status ON inbound_webhook_deliveries(status);
CREATE INDEX idx_inbound_webhook_deliveries_next_retry_at ON inbound_webhook_deliveries(next_retry_at);
CREATE INDEX idx_inbound_webhook_deliveries_created_at ON inbound_webhook_deliveries(created_at);
CREATE INDEX idx_inbound_webhook_deliveries_config_status ON inbound_webhook_deliveries(config_id, status);
CREATE INDEX idx_inbound_webhook_deliveries_processing_started_at ON inbound_webhook_deliveries(processing_started_at);

-- Trigger: auto-update updated_at
CREATE OR REPLACE FUNCTION update_inbound_webhook_config_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_update_inbound_webhook_config_updated_at
    BEFORE UPDATE ON inbound_webhook_configs
    FOR EACH ROW
    EXECUTE FUNCTION update_inbound_webhook_config_updated_at();
