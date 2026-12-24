-- ADR101 D7, Devin parity: an automation's run-end email can carry the
-- session's final agent response, as Devin's AutomationEmailNotification
-- include_final_response does. Off by default, as Devin's is; existing
-- automations keep mailing without it.
ALTER TABLE agent_automations
    ADD COLUMN notify_include_final_response boolean NOT NULL DEFAULT false;
