-- w22/m848: snapshot the killed container's memory limit on OOM-killed
-- service_event_facts rows (starting with cron_job_run_ended) so later plan
-- changes never rewrite historical OOM events. Pre-migration rows default to ''.
ALTER TABLE service_event_facts
    ADD COLUMN IF NOT EXISTS memory_limit TEXT NOT NULL DEFAULT '';
