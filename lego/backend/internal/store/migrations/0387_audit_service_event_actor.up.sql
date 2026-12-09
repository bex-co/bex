ALTER TABLE audit_events ADD COLUMN service_event_actor text;

CREATE INDEX audit_events_service_event_actor_idx ON audit_events (service_event_actor)
  WHERE service_event_actor IS NOT NULL;
