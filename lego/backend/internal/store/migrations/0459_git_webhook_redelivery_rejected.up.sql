-- w2/m1207: the redelivery pass keeps a GitHub App delivery whose newest
-- answer from bex was a 4xx as 'rejected', so bex_api_git_webhook_rejected_deliveries_total
-- counts it once however many passes list it. It is never redelivered: a 4xx
-- is bex refusing the delivery itself.
--
-- payload_failures counts the passes that could not read a failed push's
-- payload; at three the pass gives up on it as 'exhausted'.
ALTER TABLE git_webhook_redeliveries
    ADD COLUMN payload_failures INTEGER NOT NULL DEFAULT 0,
    DROP CONSTRAINT git_webhook_redeliveries_state_chk,
    ADD CONSTRAINT git_webhook_redeliveries_state_chk
        CHECK (state IN ('failed', 'answered', 'exhausted', 'refused', 'superseded', 'rejected'));
