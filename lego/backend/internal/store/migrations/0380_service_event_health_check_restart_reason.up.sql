-- w5/m816: an instance that had been serving and that the platform restarted
-- because its health check kept failing records a server_failed with reason
-- health_check_restart (Render's reason.unhealthy, with nonZeroExit when the
-- process's answer to the restart was not 0).
--
-- The list only gains a value, so NOT VALID avoids scanning this append-only
-- table under an access-exclusive lock.
ALTER TABLE service_event_facts DROP CONSTRAINT service_event_facts_reason_code_check,
    ADD CONSTRAINT service_event_facts_reason_code_check
    CHECK (reason_code IN (
        '',
        'image_pull_backoff',
        'readiness_failed',
        'root_directory',
        'build_filter',
        'skip_phrase',
        'superseded',
        'non_zero_exit',
        'oom_killed',
        'evicted',
        'timed_out',
        'early_exit',
        'node_replacement',
        'node_consolidation',
        'billing',
        'stuck_crashlooping',
        'user',
        'health_check_restart'
    )) NOT VALID;
