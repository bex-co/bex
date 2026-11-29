-- Reverse 0356: drop cron_instance_seconds rows and coverage, restore 0355's
-- CHECK constraints, restore 0151's app retirement trigger, and drop
-- usage_retired_resources.service_type.
DELETE FROM usage_source_health WHERE kind = 'cron_instance_seconds';
DELETE FROM usage_source_streams WHERE kind = 'cron_instance_seconds';
DELETE FROM usage_hourly WHERE kind = 'cron_instance_seconds';
DELETE FROM usage_monthly WHERE kind = 'cron_instance_seconds';

ALTER TABLE usage_hourly DROP CONSTRAINT usage_hourly_kind_check;
ALTER TABLE usage_hourly ADD CONSTRAINT usage_hourly_kind_check
    CHECK (kind IN ('instance_seconds', 'egress_bytes', 'build_seconds', 'storage_gb_seconds', 'sandbox_compute_seconds', 'disk_gb_seconds',
                    'agent_model_input_tokens', 'agent_model_output_tokens', 'agent_model_cache_read_tokens', 'agent_model_cache_write_tokens',
                    'agent_model_cost_microusd', 'sandbox_memory_gb_seconds', 'sandbox_snapshot_gb_seconds',
                    'object_storage_gb_seconds', 'object_storage_ingress_bytes', 'object_storage_egress_bytes',
                    'custom_domain_seconds', 'sandbox_cpu_seconds',
                    'cron_minimum_microusd', 'storage_capacity_gb_seconds'));

ALTER TABLE usage_monthly DROP CONSTRAINT usage_monthly_kind_check;
ALTER TABLE usage_monthly ADD CONSTRAINT usage_monthly_kind_check
    CHECK (kind IN ('instance_seconds', 'egress_bytes', 'build_seconds', 'storage_gb_seconds', 'sandbox_compute_seconds', 'disk_gb_seconds',
                    'agent_model_input_tokens', 'agent_model_output_tokens', 'agent_model_cache_read_tokens', 'agent_model_cache_write_tokens',
                    'agent_model_cost_microusd', 'sandbox_memory_gb_seconds', 'sandbox_snapshot_gb_seconds',
                    'object_storage_gb_seconds', 'object_storage_ingress_bytes', 'object_storage_egress_bytes',
                    'custom_domain_seconds', 'sandbox_cpu_seconds',
                    'cron_minimum_microusd', 'storage_capacity_gb_seconds'));

CREATE OR REPLACE FUNCTION bex_retire_app_usage()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO usage_retired_resources (resource_kind, resource_id, workspace_id, name, tier, created_at)
    VALUES ('service', OLD.id, OLD.tenant_id, OLD.name, OLD.tier, OLD.created_at)
    ON CONFLICT (resource_kind, resource_id) DO UPDATE SET retired_at = EXCLUDED.retired_at;
    RETURN NULL;
END;
$$;

ALTER TABLE usage_retired_resources DROP COLUMN service_type;
