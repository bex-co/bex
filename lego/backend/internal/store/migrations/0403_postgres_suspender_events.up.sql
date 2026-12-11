-- w37/m1013: a Postgres's platform suspensions as database events, Render's
-- SuspenderAdded and SuspenderRemoved.
--
-- The control plane's reconciler reads who of the platform holds a Postgres
-- suspended (billing enforcement or the free-plan expiry: billing; the
-- operator, its storage full: admin) and records one suspender_added or
-- suspender_removed fact per change, with the suspender as its reason_code,
-- which the events read as the event's actor, as a service's suspender facts
-- do. Its owner's own suspend and resume are postgres.Suspend and
-- postgres.Resume audit rows, never facts.
--
-- platform_suspender latches the suspender last seen, and
-- suspender_generation the Database's generation then, so a pass another
-- bex-api replica read earlier and commits late records nothing. NULL is a
-- checkpoint from before this latch: its first pass records the suspender as
-- history, without an event.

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
        'postgres_read_replica_stale',
        'suspender_added',
        'suspender_removed'
    ));

ALTER TABLE datastore_event_facts DROP CONSTRAINT datastore_event_facts_reason_code_check;
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_reason_code_check
    CHECK (reason_code IN ('', 'readiness_failed', 'admin', 'billing'));
-- A suspender fact always names its suspender, and only a suspender fact does.
ALTER TABLE datastore_event_facts ADD CONSTRAINT datastore_event_facts_suspender_check
    CHECK ((fact_type IN ('suspender_added', 'suspender_removed')) = (reason_code IN ('admin', 'billing')));

ALTER TABLE datastore_observed_checkpoints
    ADD COLUMN platform_suspender TEXT CHECK (platform_suspender IN ('', 'admin', 'billing')),
    ADD COLUMN suspender_generation BIGINT NOT NULL DEFAULT 0;
