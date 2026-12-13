-- w37/m1014: record when WAL archive coverage ended (last successful archival)
-- on postgres_wal_archive_failed facts, projected as Render's coverageEnd.
ALTER TABLE datastore_event_facts ADD COLUMN wal_coverage_end TIMESTAMPTZ;
