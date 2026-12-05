-- w5/203: a resume whose deploy closes without going live leaves its user's
-- hold in place, and the feed logs that hold back as a suspender_added fact
-- with `user` as its actor (the Resume's audit row already logged
-- suspender_removed when the deploy opened).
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
        'user'
    )) NOT VALID;
