ALTER TABLE sandbox_lifecycle_events
  DROP COLUMN resumed,
  DROP COLUMN transition_started_at,
  DROP COLUMN api_key_id,
  DROP COLUMN actor_subject;
