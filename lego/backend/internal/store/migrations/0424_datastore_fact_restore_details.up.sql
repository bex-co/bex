-- w37/m1114: record the source database id and optional PITR target time on
-- postgres_restore_succeeded facts (projected as Render's sourceDatabaseId
-- and targetTime). Empty/NULL on pre-migration rows, restore-to-latest target
-- times, and every other fact type.
ALTER TABLE datastore_event_facts
    ADD COLUMN source_database_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN recovery_target_time TIMESTAMPTZ;
