-- Reverse 0415: fold recorded oom_killed Postgres outages back to
-- readiness_failed before reinstating the narrower reason_code CHECK.
UPDATE datastore_event_facts
   SET reason_code = 'readiness_failed'
 WHERE reason_code = 'oom_killed';

ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_reason_code_check;
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_reason_code_check
    CHECK (reason_code IN ('', 'readiness_failed', 'admin', 'billing'));
