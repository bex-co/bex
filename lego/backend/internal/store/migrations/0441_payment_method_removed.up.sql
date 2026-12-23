-- w10/080: when Stripe was first seen with no payment method left to charge for
-- a workspace that had bound one (the card was removed in the Billing Portal or
-- by Stripe). NULL while a method is on file, and again once one binds. Paid
-- intent is refused while it is set, as Render's PAYMENT_METHOD_REMOVED does.
-- payment_method_bound_at is kept, so usage already incurred still bills.
ALTER TABLE billing_provider_mappings
    ADD COLUMN payment_method_removed_at timestamptz;
