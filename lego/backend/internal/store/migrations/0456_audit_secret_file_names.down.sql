-- Reverse w9-routine/100.
ALTER TABLE audit_events
  DROP COLUMN IF EXISTS secret_file_names;
