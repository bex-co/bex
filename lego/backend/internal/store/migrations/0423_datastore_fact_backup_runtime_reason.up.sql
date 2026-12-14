-- w37/m1114: record whole-second runtime on logical export and PITR checkpoint
-- completion/failure facts (projected as Render's runtimeInSeconds), and allow
-- timed_out and retries_exhausted failure codes on datastore_event_facts
-- (projected as Render's TIMED_OUT / RETRIES_EXHAUSTED).
ALTER TABLE datastore_event_facts
    ADD COLUMN runtime_seconds INTEGER CHECK (runtime_seconds IS NULL OR runtime_seconds >= 0);

ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_reason_code_check;
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_reason_code_check
    CHECK (reason_code IN ('', 'readiness_failed', 'oom_killed', 'admin', 'billing', 'timed_out', 'retries_exhausted'));
