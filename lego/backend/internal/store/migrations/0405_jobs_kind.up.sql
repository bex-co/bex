-- Ephemeral shells (w6/m1000) are billed through the jobs table: a row with
-- kind 'shell' holds a shell's plan and, once its SSH connection is known, the
-- connection's start and end, which JobsRunningBetween bills at the plan's
-- per-second rate. The one-off jobs API reads only kind 'command'.
ALTER TABLE jobs ADD COLUMN kind text NOT NULL DEFAULT 'command';

-- bex-api's sync reads a shell's connection by the shell id the gateway
-- records as the session's instance id (SSHSessionByInstance); the partial
-- index keeps that read off the rest of the table.
CREATE INDEX ssh_sessions_shell_idx ON ssh_sessions (instance_id) WHERE instance_id LIKE 'shl-%';
