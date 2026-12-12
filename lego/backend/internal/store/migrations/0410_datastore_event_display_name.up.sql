-- Existing facts and older writers leave the label unknown. A current name
-- cannot tell us what the resource was called when the event was observed.
ALTER TABLE datastore_event_facts ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
