DELETE FROM egress_attack_credits WHERE bytes < 0 OR amount_cents < 0;
ALTER TABLE egress_attack_credits
    DROP CONSTRAINT egress_attack_credits_bytes_check,
    DROP CONSTRAINT egress_attack_credits_amount_cents_check,
    ADD CONSTRAINT egress_attack_credits_bytes_check CHECK (bytes > 0),
    ADD CONSTRAINT egress_attack_credits_amount_cents_check CHECK (amount_cents > 0);
DROP INDEX sandbox_running_intervals_unsettled_idx;
ALTER TABLE usage_hourly
    DROP COLUMN billing_export_attack,
    DROP COLUMN settled_quantity,
    DROP COLUMN settled_at;
DROP TABLE usage_settled_watermarks;
