-- ADR101 D4: the connected app that last set an automation up (created it,
-- changed it or resumed it), the member whose consent it acted under and when.
-- All three are NULL when a person did it directly, and for rows older than
-- this migration: the audit trail names the app of each write but not the
-- automation written, so those rows cannot be backfilled.
ALTER TABLE agent_automations
    ADD COLUMN app_subject text,
    ADD COLUMN app_client_id text,
    ADD COLUMN app_authorized_at timestamptz,
    ADD CONSTRAINT agent_automations_app_check
        CHECK (num_nonnulls(app_subject, app_client_id, app_authorized_at) IN (0, 3)),
    DROP CONSTRAINT agent_automations_paused_reason_check,
    ADD CONSTRAINT agent_automations_paused_reason_check
        CHECK (paused_reason IS NULL
               OR paused_reason IN ('repeated_failures', 'creator_lost_access', 'template_invalid', 'app_disconnected'));
