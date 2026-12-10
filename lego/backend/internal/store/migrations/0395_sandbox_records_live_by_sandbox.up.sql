-- w8-routine/434: a by-id verb with no workspace named routes on a live
-- settled record past its lifetime deadline too (RecordedSandboxWorkspaces):
-- OpenSandbox deleted that sandbox at its deadline, and reads answer it ended
-- there before the next sweep records it. A small partial index, like the
-- ended and creating ones beside it: only live records.
CREATE INDEX IF NOT EXISTS sandbox_records_live_by_sandbox ON sandbox_records (sandbox_id) WHERE terminated_at IS NULL;
