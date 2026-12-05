DROP INDEX IF EXISTS sandbox_snapshots_by_source_build;
ALTER TABLE sandbox_snapshots DROP COLUMN IF EXISTS source_build_id;
