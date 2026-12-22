-- The narrower CHECK has no app_disconnected; those automations stay paused
-- under the reason a person resumes the same way.
UPDATE agent_automations SET paused_reason = 'template_invalid' WHERE paused_reason = 'app_disconnected';

ALTER TABLE agent_automations
    DROP CONSTRAINT agent_automations_paused_reason_check,
    ADD CONSTRAINT agent_automations_paused_reason_check
        CHECK (paused_reason IS NULL
               OR paused_reason IN ('repeated_failures', 'creator_lost_access', 'template_invalid')),
    DROP CONSTRAINT agent_automations_app_check,
    DROP COLUMN app_subject,
    DROP COLUMN app_client_id,
    DROP COLUMN app_authorized_at;
