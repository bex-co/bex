-- w22/110: each billing emitter pass first quarantines the pending rows whose
-- export attempt is older than Stripe's de-duplication window
-- (QuarantineOldUsageAttempts). Both pending indexes (0052, 0198) hold every
-- pending row, attempted or not, so on bex-db that pass read all 94,134 of
-- them to move none: 64 ms a call. This one holds only the pending rows with an
-- attempt, which the emitter records just before it sends them and which leave
-- it once Stripe answers, so the pass reads the few still in flight.
CREATE INDEX usage_hourly_billing_attempted_idx ON usage_hourly (billing_export_attempted_at)
    WHERE billing_export_state = 'pending'
      AND billing_export_attempted_at IS NOT NULL
      AND billing_export_transaction_id IS NOT NULL;
