-- w6/498: an audit row outlives its source_ip and user_agent, which the daily
-- sweep clears at the audit retention (BEX_AUDIT_RETENTION_DAYS,
-- docs/ADR086-account-deletion.md). This index holds only the rows that still
-- have either, so the sweep does not read the months of rows already cleared.
CREATE INDEX audit_events_source_at_idx
    ON audit_events (at)
    WHERE source_ip IS NOT NULL OR user_agent IS NOT NULL;
