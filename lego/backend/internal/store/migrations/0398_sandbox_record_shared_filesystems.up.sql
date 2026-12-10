-- w6/m888 t004: the shared filesystems a sandbox mounts (Render's create field
-- `sharedFilesystems`, "At most one is supported"), kept with the sandbox's
-- record so every REST read returns them as Render's sandbox does ("Absent
-- when there are none") for as long as the record lives: a create in flight,
-- a live sandbox, and an ended one for its 30 days (SandboxRecordRetention).
-- Written with the record at create, in the same statement, and never changed
-- after: a sandbox mounts its filesystems only when it is created. NULL when
-- it mounts none. Each entry is the filesystem's id (sfs-…), its name (Render
-- has no rename) and the cleaned absolute mount path. A workspace's records,
-- and so these, go with its tenant row, as its shared_filesystems rows do.
ALTER TABLE sandbox_records
  ADD COLUMN IF NOT EXISTS shared_filesystems jsonb
    CONSTRAINT sandbox_records_shared_filesystems_array
    CHECK (shared_filesystems IS NULL OR jsonb_typeof(shared_filesystems) = 'array');
