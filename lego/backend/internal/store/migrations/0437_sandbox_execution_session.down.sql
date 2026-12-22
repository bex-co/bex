DELETE FROM sandbox_executions WHERE operation = 'session';
ALTER TABLE sandbox_executions DROP CONSTRAINT sandbox_executions_operation_check;
ALTER TABLE sandbox_executions ADD CONSTRAINT sandbox_executions_operation_check
    CHECK (operation IN ('sync', 'stream', 'upload', 'download'));
