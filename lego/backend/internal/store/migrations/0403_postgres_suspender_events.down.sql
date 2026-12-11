-- Reverse 0403: drop the platform-suspender latch and the suspender facts.
-- Facts recorded under it are removed first so the narrower CHECKs can be
-- reinstated.
DELETE FROM datastore_event_facts WHERE fact_type IN ('suspender_added', 'suspender_removed');

ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_suspender_check;
ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_reason_code_check;
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_reason_code_check
    CHECK (reason_code IN ('', 'readiness_failed'));

ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_fact_type_check;
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_fact_type_check
    CHECK (fact_type IN (
        'postgres_unavailable',
        'postgres_available',
        'key_value_unhealthy',
        'key_value_available',
        'postgres_backup_completed',
        'postgres_backup_failed',
        'postgres_restore_succeeded',
        'postgres_restore_failed',
        'postgres_upgrade_started',
        'postgres_upgrade_succeeded',
        'postgres_upgrade_failed',
        'postgres_pitr_checkpoint_started',
        'postgres_pitr_checkpoint_completed',
        'postgres_pitr_checkpoint_failed',
        'postgres_wal_archive_failed',
        'postgres_cluster_leader_changed',
        'postgres_read_replica_stale'
    ));

ALTER TABLE datastore_observed_checkpoints
    DROP COLUMN suspender_generation,
    DROP COLUMN platform_suspender;
