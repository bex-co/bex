-- The service setting that caused a tracked rollout. Existing deploys have
-- no recorded property, and Events leaves it absent on those rows.
ALTER TABLE deploys ADD COLUMN updated_property text NOT NULL DEFAULT '';
