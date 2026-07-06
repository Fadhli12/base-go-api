DROP TRIGGER IF EXISTS trigger_update_inbound_webhook_config_updated_at ON inbound_webhook_configs;
DROP FUNCTION IF EXISTS update_inbound_webhook_config_updated_at();
DROP TABLE IF EXISTS inbound_webhook_deliveries;
DROP TABLE IF EXISTS inbound_webhook_configs;
