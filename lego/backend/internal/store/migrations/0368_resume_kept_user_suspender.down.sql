-- Reverse w5/203: drop the user suspender facts a failed resume logged and
-- restore 0366's reason CHECK.
DELETE FROM service_event_facts WHERE reason_code = 'user';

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
        'stuck_crashlooping'
    )) NOT VALID;
