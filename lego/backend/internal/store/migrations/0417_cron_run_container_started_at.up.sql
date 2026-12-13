-- w35/m934: persist the app container's actual start time on cron_job_run_ended
-- facts separately from cron_job_run_started's Job start time.
-- container_start_tracked distinguishes a post-w35/m934 run whose container
-- never started (TRUE + NULL -> no startedAt, 0 billed seconds) from a
-- pre-migration historical row (FALSE + NULL -> fall back to the started fact).
ALTER TABLE service_event_facts
    ADD COLUMN IF NOT EXISTS container_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS container_start_tracked BOOLEAN NOT NULL DEFAULT FALSE;
