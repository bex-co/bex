DROP INDEX IF EXISTS audit_events_export_id_idx;
ALTER TABLE audit_events DROP COLUMN IF EXISTS export_id;
