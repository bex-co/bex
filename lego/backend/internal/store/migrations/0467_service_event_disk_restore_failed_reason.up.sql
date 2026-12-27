-- A restore of a service's disk from a snapshot that failed leaves the service
-- stopped: it records a server_failed with reason disk_restore_failed, where
-- the feed used to say nothing.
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
        'health_check_restart',
        'disk_restore_failed'
    )) NOT VALID;
