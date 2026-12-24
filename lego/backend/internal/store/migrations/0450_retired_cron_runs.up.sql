-- w4/870 (docs/ADR023-usage-metering.md § Cron jobs meter run time): the runs
-- a deleted cron job still owes run time for. Its run facts are deleted with
-- it, so an hour not rolled up by then used to meter 0 s.
--
-- Finished runs are copied here from their facts by the trigger below, on every
-- deletion path. The delete verb adds the runs only App.status.runs shows, a
-- run in flight among them (RecordRetiredCronRuns): a started fact holds the
-- Job's start, not the container's, so billing from it would bill the wait for
-- a node. No run ends after the deletion.
--
-- No foreign keys: the rows outlive their App by definition. They go with its
-- usage_retired_resources row (PruneRetiredUsageResources).
CREATE TABLE usage_retired_cron_runs (
    app_id      text        NOT NULL,
    -- The run's ended fact's key, whether or not it had one.
    source_key  text        NOT NULL,
    -- When its container started: the instant its billing starts from.
    started_at  timestamptz NOT NULL,
    finished_at timestamptz NOT NULL,
    PRIMARY KEY (app_id, source_key)
);

-- started_at is cronRunEffectiveStartSQL (cron_run_history.go). 50 hours is
-- retiredRecordRetention (internal/usage/service.go): no meter reads further
-- back.
CREATE FUNCTION bex_retire_cron_runs()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO usage_retired_cron_runs (app_id, source_key, started_at, finished_at)
    SELECT OLD.id, run.source_key, run.started_at, run.finished_at
    FROM (
        SELECT e.source_key, LEAST(e.at, CURRENT_TIMESTAMP) AS finished_at,
               CASE WHEN e.container_started_at IS NOT NULL THEN e.container_started_at
                    WHEN e.container_start_tracked THEN NULL
                    ELSE s.at END AS started_at
        FROM service_event_facts e
        LEFT JOIN service_event_facts s
          ON s.source_key = left(e.source_key, -length(':ended')) || ':started'
        WHERE e.app_id = OLD.id
          AND e.fact_type = 'cron_job_run_ended'
          AND e.at > CURRENT_TIMESTAMP - interval '50 hours'
    ) AS run
    WHERE run.started_at < run.finished_at
    ON CONFLICT (app_id, source_key) DO UPDATE
        SET started_at = EXCLUDED.started_at, finished_at = EXCLUDED.finished_at;
    RETURN OLD;
END;
$$;

-- BEFORE, because the foreign key's cascade has removed the facts by the time
-- the AFTER DELETE triggers run.
CREATE TRIGGER apps_retire_cron_runs
BEFORE DELETE ON apps
FOR EACH ROW WHEN (OLD.type = 'cron_job')
EXECUTE FUNCTION bex_retire_cron_runs();
