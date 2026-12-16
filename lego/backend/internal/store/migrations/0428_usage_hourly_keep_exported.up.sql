-- An exported usage_hourly row never changes (w2/m1203). The Go writers refuse
-- it or move an addition to the open hour; this trigger backs them up for a
-- writer that bypasses them (a future writer, a backfill migration, a manual
-- fix): it keeps the row's quantity, tier and unbilled as Stripe saw them and
-- records the attempt. Export-state columns stay writable, so the emitter's
-- stamping and the repair path work as before.
CREATE TABLE usage_late_writes (
    id            bigserial PRIMARY KEY,
    recorded_at   timestamptz NOT NULL DEFAULT now(),
    workspace_id  text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    resource_kind text        NOT NULL,
    service_id    text        NOT NULL,
    kind          text        NOT NULL,
    window_start  timestamptz NOT NULL,
    old_tier      text        NOT NULL,
    new_tier      text        NOT NULL,
    old_quantity  bigint      NOT NULL,
    new_quantity  bigint      NOT NULL,
    old_unbilled  boolean     NOT NULL,
    new_unbilled  boolean     NOT NULL
);
CREATE INDEX usage_late_writes_recorded_at ON usage_late_writes (recorded_at);

CREATE FUNCTION usage_hourly_keep_exported() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.quantity IS DISTINCT FROM OLD.quantity
       OR NEW.tier IS DISTINCT FROM OLD.tier
       OR NEW.unbilled IS DISTINCT FROM OLD.unbilled THEN
        INSERT INTO usage_late_writes
            (workspace_id, resource_kind, service_id, kind, window_start,
             old_tier, new_tier, old_quantity, new_quantity, old_unbilled, new_unbilled)
        VALUES (OLD.workspace_id, OLD.resource_kind, OLD.service_id, OLD.kind, OLD.window_start,
                OLD.tier, NEW.tier, OLD.quantity, NEW.quantity, OLD.unbilled, NEW.unbilled);
        NEW.quantity := OLD.quantity;
        NEW.tier := OLD.tier;
        NEW.unbilled := OLD.unbilled;
    END IF;
    RETURN NEW;
END;
$$;

-- WHEN keeps the function off every pending, unattempted row's update.
CREATE TRIGGER usage_hourly_keep_exported
    BEFORE UPDATE OF quantity, tier, unbilled ON usage_hourly
    FOR EACH ROW
    WHEN (OLD.billing_export_attempted_at IS NOT NULL OR OLD.billing_export_state <> 'pending')
    EXECUTE FUNCTION usage_hourly_keep_exported();
