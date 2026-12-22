-- ADR091 D2: a stopped exchange whose cost could not be read is recorded with
-- estimated token counts and marked so. The usage read lists a workspace's
-- estimates for a month, which the partial index serves.
ALTER TABLE agent_model_usage_events DROP CONSTRAINT agent_model_usage_events_cost_source_check;
ALTER TABLE agent_model_usage_events ADD CONSTRAINT agent_model_usage_events_cost_source_check
    CHECK (cost_source IN ('reported', 'computed', 'estimated', 'unpriced'));

CREATE INDEX agent_model_usage_events_estimated_idx
    ON agent_model_usage_events (workspace_id, window_start) WHERE cost_source = 'estimated';
