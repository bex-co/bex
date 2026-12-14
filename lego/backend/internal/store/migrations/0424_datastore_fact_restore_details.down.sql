ALTER TABLE datastore_event_facts
    DROP COLUMN IF EXISTS recovery_target_time,
    DROP COLUMN IF EXISTS source_database_id;
