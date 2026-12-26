DELETE FROM git_webhook_redeliveries WHERE state = 'rejected';
ALTER TABLE git_webhook_redeliveries
    DROP COLUMN IF EXISTS payload_failures,
    DROP CONSTRAINT git_webhook_redeliveries_state_chk,
    ADD CONSTRAINT git_webhook_redeliveries_state_chk
        CHECK (state IN ('failed', 'answered', 'exhausted', 'refused', 'superseded'));
