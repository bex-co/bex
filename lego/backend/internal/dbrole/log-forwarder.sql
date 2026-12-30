-- Least-privilege control-plane grants for the log forwarder's Postgres role
-- (docs/ADR129-telemetry-streams.md D1). Like ssh-gateway.sql beside it, this
-- file is the single source of what the role may do: bex-api and
-- scripts/ops/control-plane-db-role.sh apply it, and log_forwarder_test.go runs
-- the forwarder's queries under it.
--
-- One GRANT a line. A column list names what the forwarder reads of a table that
-- holds more; a query that names another column needs it here first.

GRANT USAGE ON SCHEMA public TO __ROLE__;

-- The schema's version, one row (store.CheckMigrated).
GRANT SELECT ON schema_migrations TO __ROLE__;

-- Which workspace streams what to where. The tokens are in OpenBao.
GRANT SELECT ON log_stream_settings TO __ROLE__;
GRANT SELECT ON metrics_stream_settings TO __ROLE__;

-- The deploy and build a log line belongs to.
GRANT SELECT (id, app_id, build_id, generation, status, created_at) ON deploys TO __ROLE__;

-- The names of a service's project and environment, labels of its metrics.
GRANT SELECT (id, tenant_id, project_id, environment_id, type) ON apps TO __ROLE__;
GRANT SELECT (id, tenant_id, name) ON projects TO __ROLE__;
GRANT SELECT (id, tenant_id, name) ON environments TO __ROLE__;

-- The forwarder's own counts of requests by status code between two pushes.
GRANT SELECT, INSERT, UPDATE (through, totals, codes, closed, rev) ON metrics_stream_code_totals TO __ROLE__;
