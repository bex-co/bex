-- w37/m1014: allow Postgres outages caused by an instance OOM kill to record
-- reason_code = 'oom_killed' (projected as Render's oom: true beside
-- reasonCode).
ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_reason_code_check;
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_reason_code_check
    CHECK (reason_code IN ('', 'readiness_failed', 'oom_killed', 'admin', 'billing'));
