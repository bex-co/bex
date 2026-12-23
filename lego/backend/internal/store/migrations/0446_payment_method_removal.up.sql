-- w10/m1209: a workspace that runs nothing paid can remove its card.
-- payment_method_removing_until is the lease of a removal in progress: paid
-- intent is refused while it is in the future, and a removal that dies midway
-- stops refusing once it passes.
-- payment_method_locked_until marks a card the customer removed through bex, and
-- is when one can be added again (Render: the 1st of the next month). It stays
-- after that time, until a card binds: meanwhile usage is kept out of the Stripe
-- export, so the live Subscription never invoices a workspace with no card.
ALTER TABLE billing_provider_mappings
    ADD COLUMN payment_method_removing_until timestamptz,
    ADD COLUMN payment_method_locked_until timestamptz;
