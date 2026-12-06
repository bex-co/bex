DROP INDEX IF EXISTS sandbox_records_errored;
DROP INDEX IF EXISTS sandbox_records_creating_by_sandbox;
DROP INDEX IF EXISTS sandbox_records_creating;
ALTER TABLE sandbox_records DROP COLUMN IF EXISTS errored, DROP COLUMN IF EXISTS creating_until;
