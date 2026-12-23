ALTER TABLE billing_provider_mappings
    DROP COLUMN IF EXISTS payment_method_removing_until,
    DROP COLUMN IF EXISTS payment_method_locked_until;
