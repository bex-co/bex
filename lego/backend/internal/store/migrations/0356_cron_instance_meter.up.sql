-- w4/m715 (docs/ADR030 §7, §9, §18; docs/ADR023): from pricing.yaml
-- cronJob.billedFrom, cron jobs meter active run time into
-- cron_instance_seconds (priced at Render's per-minute cron price × 0.70 over
-- a 30-day month) instead of sharing instance_seconds with 730-hour compute
-- services. Pre-cutover cron hours remain on instance_seconds and are never
-- re-priced.
--
-- usage_retired_resources gains service_type so a cron job deleted inside its
-- final hour still meters as a cron job after its apps row is gone.
ALTER TABLE usage_hourly DROP CONSTRAINT usage_hourly_kind_check;
ALTER TABLE usage_hourly ADD CONSTRAINT usage_hourly_kind_check
    CHECK (kind IN ('instance_seconds', 'cron_instance_seconds', 'egress_bytes', 'build_seconds', 'storage_gb_seconds', 'sandbox_compute_seconds', 'disk_gb_seconds',
                    'agent_model_input_tokens', 'agent_model_output_tokens', 'agent_model_cache_read_tokens', 'agent_model_cache_write_tokens',
                    'agent_model_cost_microusd', 'sandbox_memory_gb_seconds', 'sandbox_snapshot_gb_seconds',
                    'object_storage_gb_seconds', 'object_storage_ingress_bytes', 'object_storage_egress_bytes',
                    'custom_domain_seconds', 'sandbox_cpu_seconds',
                    'cron_minimum_microusd', 'storage_capacity_gb_seconds'));

ALTER TABLE usage_monthly DROP CONSTRAINT usage_monthly_kind_check;
ALTER TABLE usage_monthly ADD CONSTRAINT usage_monthly_kind_check
    CHECK (kind IN ('instance_seconds', 'cron_instance_seconds', 'egress_bytes', 'build_seconds', 'storage_gb_seconds', 'sandbox_compute_seconds', 'disk_gb_seconds',
                    'agent_model_input_tokens', 'agent_model_output_tokens', 'agent_model_cache_read_tokens', 'agent_model_cache_write_tokens',
                    'agent_model_cost_microusd', 'sandbox_memory_gb_seconds', 'sandbox_snapshot_gb_seconds',
                    'object_storage_gb_seconds', 'object_storage_ingress_bytes', 'object_storage_egress_bytes',
                    'custom_domain_seconds', 'sandbox_cpu_seconds',
                    'cron_minimum_microusd', 'storage_capacity_gb_seconds'));

ALTER TABLE usage_retired_resources
    ADD COLUMN service_type text NOT NULL DEFAULT '';

CREATE OR REPLACE FUNCTION bex_retire_app_usage()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO usage_retired_resources (resource_kind, resource_id, workspace_id, name, tier, service_type, created_at)
    VALUES ('service', OLD.id, OLD.tenant_id, OLD.name, OLD.tier, OLD.type, OLD.created_at)
    ON CONFLICT (resource_kind, resource_id) DO UPDATE
        SET service_type = EXCLUDED.service_type,
            retired_at = EXCLUDED.retired_at;
    RETURN NULL;
END;
$$;
