-- w37/m1114: record the logical export id (exp-...) on postgres.CreateExport
-- audit rows so observed postgres_backup_completed / postgres_backup_failed
-- facts join back to the caller who started that export. NULL on pre-migration
-- rows and on every other verb.
ALTER TABLE audit_events ADD COLUMN export_id TEXT;
CREATE INDEX audit_events_export_id_idx
    ON audit_events (export_id)
    WHERE export_id IS NOT NULL;
