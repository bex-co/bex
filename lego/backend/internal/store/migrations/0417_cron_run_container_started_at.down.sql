ALTER TABLE service_event_facts
    DROP COLUMN IF EXISTS container_start_tracked,
    DROP COLUMN IF EXISTS container_started_at;
