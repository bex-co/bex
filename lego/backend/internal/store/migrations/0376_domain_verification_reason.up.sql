-- w22/m831: persist bounded DNS verification conflict reason (e.g. leftover
-- AAAA or foreign A records alongside the edge address) on pending domain
-- claims, cleared automatically on promotion to verified or unpointed checks.
ALTER TABLE domains
    ADD COLUMN IF NOT EXISTS verification_reason text NOT NULL DEFAULT '';
