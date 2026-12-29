-- How many attempts in a row a worker started on an automatic Blueprint sync
-- and never ended, because its process stopped. An attempt that ends, whatever
-- its outcome, sets it back to 0. The claim ends an intent that reaches the
-- limit as failed instead of leasing it again.
ALTER TABLE blueprint_auto_sync_intents
    ADD COLUMN unfinished_attempts integer NOT NULL DEFAULT 0;
