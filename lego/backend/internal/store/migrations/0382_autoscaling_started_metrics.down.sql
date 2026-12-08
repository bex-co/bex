ALTER TABLE service_event_facts
    DROP COLUMN IF EXISTS current_cpu,
    DROP COLUMN IF EXISTS target_cpu,
    DROP COLUMN IF EXISTS current_memory,
    DROP COLUMN IF EXISTS target_memory;
