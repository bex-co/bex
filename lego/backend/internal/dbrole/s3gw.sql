-- Least-privilege control-plane grants for the S3 gateway's Postgres role
-- (docs/ADR112-object-storage.md D3). Like ssh-gateway.sql beside it, this file
-- is the single source of what the role may do: bex-api and
-- scripts/ops/control-plane-db-role.sh apply it, and s3gw_test.go here and
-- internal/s3gw's Postgres tests run under it.
--
-- One GRANT a line. A column list names what the gateway reads or changes of a
-- table that holds more; a query that names another column needs it here first.

GRANT USAGE ON SCHEMA public TO __ROLE__;

-- The schema's version, one row: a new pod is not Ready before its release's
-- migrations (store.CheckMigrated).
GRANT SELECT ON schema_migrations TO __ROLE__;

-- Authenticate an access key, stamp its last use (at most once a minute), and
-- mark one whose secret is gone. Its owner, workspace and permission never change.
GRANT SELECT, UPDATE (last_used_at, revoked_at, broken) ON object_access_keys TO __ROLE__;

-- The login requirements of the key's workspace and of its organization, and
-- the workspace's row a usage row is written for.
GRANT SELECT (id, organization_id, require_two_factor, require_google_login) ON tenants TO __ROLE__;
GRANT SELECT (id, name, require_two_factor, allowed_login_methods) ON organizations TO __ROLE__;

-- Whether OpenFGA is still owed the role of the key's creator, and the role their
-- membership has (core.Base.QueuedRole). Nothing else of either table: a request
-- acts in its key's workspace, so no membership says which.
GRANT SELECT (tenant_id, subject) ON membership_role_reconciliations TO __ROLE__;
GRANT SELECT (tenant_id, subject, role) ON tenant_members TO __ROLE__;

-- A write that grows a workspace under billing enforcement is refused.
GRANT SELECT (workspace_id, status) ON billing_lifecycles TO __ROLE__;

-- The audit trail, append-only: no read of what others did.
GRANT INSERT ON audit_events TO __ROLE__;

-- Buckets: create, delete, CORS and lifecycle rules. Whether one is public is
-- bex-api's to change.
GRANT SELECT, INSERT, UPDATE (cors, lifecycle, deleting_since), DELETE ON object_buckets TO __ROLE__;

-- Multipart uploads and their parts. Deleting an upload deletes its parts.
GRANT SELECT, INSERT, UPDATE (last_part_at), DELETE ON object_multipart_uploads TO __ROLE__;
GRANT SELECT, INSERT, UPDATE (size, etag, uploaded_at) ON object_multipart_parts TO __ROLE__;

-- The storage quota: what the sweeper last measured (a deleted bucket's rows go
-- with it) and what was written since.
GRANT SELECT, DELETE ON object_storage_usage TO __ROLE__;
GRANT SELECT, INSERT, UPDATE (bytes, objects, updated_at) ON object_storage_writes TO __ROLE__;

-- The transfer meters: a receipt per batch, when downloads began to bill, and
-- the hourly rows they add to. The rows' billing state is the exporter's.
GRANT SELECT (id), INSERT ON object_storage_usage_receipts TO __ROLE__;
GRANT SELECT ON object_storage_download_meter TO __ROLE__;
GRANT SELECT (service_id, kind, tier, resource_kind, window_start, quantity, billing_export_state, billing_export_attempted_at), INSERT, UPDATE (quantity) ON usage_hourly TO __ROLE__;
