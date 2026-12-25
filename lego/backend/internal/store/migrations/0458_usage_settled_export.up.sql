-- Settled export (w2/m1204, ADR040 §3): a usage_hourly row goes to Stripe once
-- every meter that writes its hour has finished with it, with 48 hours only as
-- the ceiling for an outage.

-- The rollup writes, after each complete pass, the hour before which each
-- workspace's rows of each of its kinds are settled. workspace_id '' is a
-- fleet watermark: a meter behind one cursor (disk, custom domains).
CREATE TABLE usage_settled_watermarks (
    workspace_id   text        NOT NULL,
    kind           text        NOT NULL,
    settled_before timestamptz NOT NULL,
    PRIMARY KEY (workspace_id, kind)
);

-- Shadow mode (BEX_STRIPE_EXPORT_SETTLED=shadow) stamps when a pending row
-- first settled and its quantity then; the export at the ceiling counts a
-- difference. billing_export_attack records that the first export attempt sent
-- the row as an attack hour (w4/m709), so a window withdrawn after export
-- bills it again.
ALTER TABLE usage_hourly
    ADD COLUMN settled_at timestamptz,
    ADD COLUMN settled_quantity bigint,
    ADD COLUMN billing_export_attack boolean NOT NULL DEFAULT false;

-- A row exported before the column existed shipped as an attack hour when a
-- window covered it at its first attempt and it was sent as 0.
UPDATE usage_hourly u SET billing_export_attack = true
FROM egress_attack_windows w
WHERE u.kind = 'egress_bytes' AND u.workspace_id = w.workspace_id
  AND u.billing_export_attempted_at IS NOT NULL
  AND u.billing_export_quantity = 0 AND u.quantity > 0
  AND w.created_at <= u.billing_export_attempted_at
  AND (w.withdrawn_at IS NULL OR w.withdrawn_at > u.billing_export_attempted_at)
  AND w.starts_at < u.window_start + interval '1 hour' AND w.ends_at > u.window_start
  AND (w.service_ids = '{}' OR u.service_id = ANY (w.service_ids));

-- The used-CPU predicate's read: a workspace's intervals with CPU left to read.
CREATE INDEX sandbox_running_intervals_unsettled_idx
    ON sandbox_running_intervals (workspace_id, started_at)
    WHERE NOT cpu_settled;

-- A withdrawn or narrowed attack window debits what it credited, so a credit
-- record is signed.
ALTER TABLE egress_attack_credits
    DROP CONSTRAINT egress_attack_credits_bytes_check,
    DROP CONSTRAINT egress_attack_credits_amount_cents_check,
    ADD CONSTRAINT egress_attack_credits_bytes_check CHECK (bytes <> 0),
    ADD CONSTRAINT egress_attack_credits_amount_cents_check CHECK (amount_cents <> 0);
