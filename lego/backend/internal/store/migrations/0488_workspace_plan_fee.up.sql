-- The Pro and Scale plan fees (w4/m689, docs/ADR030-pricing.md §2, §19):
-- what a month's fee and its waiver are computed from, and the two
-- usage_hourly kinds that carry them to Stripe as invoice items.

ALTER TABLE usage_hourly DROP CONSTRAINT usage_hourly_kind_check;
ALTER TABLE usage_hourly ADD CONSTRAINT usage_hourly_kind_check
    CHECK (kind IN ('instance_seconds', 'cron_instance_seconds', 'egress_bytes', 'build_seconds', 'storage_gb_seconds', 'sandbox_compute_seconds', 'disk_gb_seconds',
                    'agent_model_input_tokens', 'agent_model_output_tokens', 'agent_model_cache_read_tokens', 'agent_model_cache_write_tokens',
                    'agent_model_cost_microusd', 'sandbox_memory_gb_seconds', 'sandbox_snapshot_gb_seconds',
                    'object_storage_gb_seconds', 'object_storage_ingress_bytes', 'object_storage_egress_bytes',
                    'custom_domain_seconds', 'sandbox_cpu_seconds',
                    'cron_minimum_microusd', 'storage_capacity_gb_seconds',
                    'plan_fee_microusd', 'plan_fee_waived_microusd'));

ALTER TABLE usage_monthly DROP CONSTRAINT usage_monthly_kind_check;
ALTER TABLE usage_monthly ADD CONSTRAINT usage_monthly_kind_check
    CHECK (kind IN ('instance_seconds', 'cron_instance_seconds', 'egress_bytes', 'build_seconds', 'storage_gb_seconds', 'sandbox_compute_seconds', 'disk_gb_seconds',
                    'agent_model_input_tokens', 'agent_model_output_tokens', 'agent_model_cache_read_tokens', 'agent_model_cache_write_tokens',
                    'agent_model_cost_microusd', 'sandbox_memory_gb_seconds', 'sandbox_snapshot_gb_seconds',
                    'object_storage_gb_seconds', 'object_storage_ingress_bytes', 'object_storage_egress_bytes',
                    'custom_domain_seconds', 'sandbox_cpu_seconds',
                    'cron_minimum_microusd', 'storage_capacity_gb_seconds',
                    'plan_fee_microusd', 'plan_fee_waived_microusd'));

-- One row per stretch of time a workspace held a plan. fee_exempt is why the
-- plan owes no fee of its own: the workspace is not billed, is comped, or is a
-- secondary workspace of an organization, whose one fee is the primary's.
-- fee_from is the instant the fee is charged from; NULL charges nothing. It is
-- set only by a customer's own upgrade or new workspace after the fee went
-- live, or 30 days after the notice fee_notice_sent_at records.
CREATE TABLE workspace_plan_periods (
    workspace_id             text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    started_at               timestamptz NOT NULL,
    ended_at                 timestamptz CHECK (ended_at > started_at),
    plan                     text        NOT NULL,
    fee_exempt               boolean     NOT NULL,
    fee_from                 timestamptz,
    fee_notice_sent_at       timestamptz,
    fee_notice_claimed_until timestamptz,
    PRIMARY KEY (workspace_id, started_at),
    CHECK (fee_from IS NULL OR NOT fee_exempt)
);
CREATE UNIQUE INDEX workspace_plan_periods_open_idx ON workspace_plan_periods (workspace_id) WHERE ended_at IS NULL;

-- Keeps workspace_plan_periods in step with tenants, whichever writer changed
-- the plan, the organization or a billing flag. A change in the transaction (or
-- at the instant) that opened the period rewrites it instead of adding one.
CREATE FUNCTION record_workspace_plan_period() RETURNS trigger
    LANGUAGE plpgsql AS $$
DECLARE
    held    workspace_plan_periods%ROWTYPE;
    exempt  boolean;
BEGIN
    exempt := NEW.billing_excluded OR NEW.billing_comped OR EXISTS (
        SELECT 1 FROM organizations o
        WHERE o.id = NEW.organization_id AND o.primary_workspace_id <> NEW.id);
    SELECT * INTO held FROM workspace_plan_periods
        WHERE workspace_id = NEW.id AND ended_at IS NULL FOR UPDATE;
    IF NOT FOUND THEN
        INSERT INTO workspace_plan_periods (workspace_id, started_at, plan, fee_exempt)
        VALUES (NEW.id, now(), NEW.plan, exempt);
        RETURN NULL;
    END IF;
    IF held.plan = NEW.plan AND held.fee_exempt = exempt THEN
        RETURN NULL;
    END IF;
    -- A change between paid plans keeps the announced date. Hobby has no fee,
    -- and a workspace that was not billed is told before it is.
    IF exempt OR held.fee_exempt OR NEW.plan = 'hobby' THEN
        held.fee_from := NULL;
        held.fee_notice_sent_at := NULL;
    END IF;
    IF held.started_at >= now() THEN
        UPDATE workspace_plan_periods
        SET plan = NEW.plan, fee_exempt = exempt,
            fee_from = held.fee_from, fee_notice_sent_at = held.fee_notice_sent_at,
            fee_notice_claimed_until = NULL
        WHERE workspace_id = NEW.id AND started_at = held.started_at;
        RETURN NULL;
    END IF;
    UPDATE workspace_plan_periods SET ended_at = now()
        WHERE workspace_id = NEW.id AND started_at = held.started_at;
    INSERT INTO workspace_plan_periods (workspace_id, started_at, plan, fee_exempt, fee_from, fee_notice_sent_at)
    VALUES (NEW.id, now(), NEW.plan, exempt, held.fee_from, held.fee_notice_sent_at);
    RETURN NULL;
END;
$$;

CREATE TRIGGER tenants_record_plan_period
    AFTER INSERT OR UPDATE OF plan, organization_id, billing_excluded, billing_comped ON tenants
    FOR EACH ROW
    EXECUTE FUNCTION record_workspace_plan_period();

INSERT INTO workspace_plan_periods (workspace_id, started_at, plan, fee_exempt)
SELECT t.id, now(), t.plan,
       t.billing_excluded OR t.billing_comped OR (o.id IS NOT NULL AND o.primary_workspace_id <> t.id)
FROM tenants t LEFT JOIN organizations o ON o.id = t.organization_id;

-- Which workspaces held a service at any moment of a calendar month (UTC), in
-- any state (docs/ADR030-pricing.md §19): a deleted one leaves no other record
-- that outlives the month.
CREATE TABLE workspace_service_months (
    workspace_id text NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    month        date NOT NULL,
    PRIMARY KEY (workspace_id, month)
);
