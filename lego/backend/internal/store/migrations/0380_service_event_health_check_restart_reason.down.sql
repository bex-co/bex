-- Reverse w5/m816: drop the health-check restart facts and restore 0368's
-- reason CHECK.
DELETE FROM service_event_facts WHERE reason_code = 'health_check_restart';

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
        'user'
    )) NOT VALID;
