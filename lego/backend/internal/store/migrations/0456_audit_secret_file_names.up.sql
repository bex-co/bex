-- w9-routine/100: an environment group's writes record Render's
-- CreateEnvVarsEvent, UpdateEnvVarsEvent and DeleteEnvVarsEvent, which name the
-- group's secret files as well as its variables.
--
-- secret_file_names  the secret files such a row created, changed or deleted,
--                    beside env_var_keys. Names only: a file's content never
--                    enters an audit row. NULL on every other row.
ALTER TABLE audit_events
  ADD COLUMN IF NOT EXISTS secret_file_names text[];
