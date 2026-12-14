UPDATE datastore_event_facts
   SET reason_code = ''
 WHERE reason_code IN ('timed_out', 'retries_exhausted');

ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_reason_code_check;
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_reason_code_check
    CHECK (reason_code IN ('', 'readiness_failed', 'oom_killed', 'admin', 'billing'));

ALTER TABLE datastore_event_facts DROP COLUMN IF EXISTS runtime_seconds;
