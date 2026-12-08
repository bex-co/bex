-- w33/m752: record the autoscaler's observed CPU and memory utilization
-- percentages and configured targets on autoscaling_started facts so REST,
-- GraphQL, MCP, and webhook hydration emit Render's currentCPU/targetCPU/
-- currentMemory/targetMemory fields. NULL on autoscaling_ended, non-autoscaling
-- facts, bounds-only transitions, and pre-migration rows.
ALTER TABLE service_event_facts
    ADD COLUMN IF NOT EXISTS current_cpu INTEGER,
    ADD COLUMN IF NOT EXISTS target_cpu INTEGER,
    ADD COLUMN IF NOT EXISTS current_memory INTEGER,
    ADD COLUMN IF NOT EXISTS target_memory INTEGER;
