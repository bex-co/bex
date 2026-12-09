-- w33/m753: record the restored snapshot's UTC creation timestamp on
-- apps.RestoreDiskSnapshot audit rows so disk_snapshot_restored events carry
-- Render's details.snapshotCreatedAt across REST, GraphQL, MCP, and webhook
-- hydration. NULL on every other verb and on pre-migration restore rows.
ALTER TABLE audit_events
    ADD COLUMN IF NOT EXISTS disk_snapshot_created_at timestamptz;
