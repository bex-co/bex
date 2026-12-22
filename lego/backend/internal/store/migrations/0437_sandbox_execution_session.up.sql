-- w22/m1208: a sandbox run session (Render's SDK `spawn()`) is recorded with
-- operation `session`, as `GET /sandboxes/{id}/execs/{execId}` reads it.
-- 0217's check admitted only sync, stream, upload and download, so the
-- record of every session was refused and its execution read 404.
ALTER TABLE sandbox_executions DROP CONSTRAINT sandbox_executions_operation_check;
ALTER TABLE sandbox_executions ADD CONSTRAINT sandbox_executions_operation_check
    CHECK (operation IN ('sync', 'stream', 'session', 'upload', 'download'));
