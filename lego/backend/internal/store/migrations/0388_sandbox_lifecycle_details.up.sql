ALTER TABLE sandbox_lifecycle_events
  ADD COLUMN actor_subject text,
  ADD COLUMN api_key_id text,
  ADD COLUMN transition_started_at timestamptz,
  ADD COLUMN resumed boolean NOT NULL DEFAULT false;

CREATE INDEX sandbox_lifecycle_events_actor_idx ON sandbox_lifecycle_events (actor_subject)
  WHERE actor_subject IS NOT NULL;
