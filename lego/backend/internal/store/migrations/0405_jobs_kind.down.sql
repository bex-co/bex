DROP INDEX IF EXISTS ssh_sessions_shell_idx;
ALTER TABLE jobs DROP COLUMN IF EXISTS kind;
