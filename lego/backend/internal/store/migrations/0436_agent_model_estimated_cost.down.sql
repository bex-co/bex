DROP INDEX IF EXISTS agent_model_usage_events_estimated_idx;
UPDATE agent_model_usage_events SET cost_source = 'computed' WHERE cost_source = 'estimated';
ALTER TABLE agent_model_usage_events DROP CONSTRAINT agent_model_usage_events_cost_source_check;
ALTER TABLE agent_model_usage_events ADD CONSTRAINT agent_model_usage_events_cost_source_check
    CHECK (cost_source IN ('reported', 'computed', 'unpriced'));
