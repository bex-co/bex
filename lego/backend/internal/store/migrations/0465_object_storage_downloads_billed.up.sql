-- ADR112 D8, ADR030 §14: object storage downloads count as a workspace's
-- outbound bandwidth. Their rows are egress_bytes with
-- resource_kind = 'object_storage', so the allowance, the estimate, the Stripe
-- export and the spin-down read them as they read every other egress row.
-- object_storage_egress_bytes stays what it was, the reading the S3 surface's
-- monthly egress budget is judged by, and is never billed.

-- One row, written when this migration runs: when billing of downloads began.
-- A download that happened earlier is never billed, whenever its access log is
-- read, and the usage read shows object_storage_egress_bytes only for hours
-- before it.
CREATE TABLE object_storage_download_meter (
    id         boolean     PRIMARY KEY DEFAULT true CHECK (id),
    started_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO object_storage_download_meter DEFAULT VALUES;

-- What has already been added to usage_hourly: a meter's batch, or a request an
-- access log names. Each is written in the transaction that adds its bytes, so a
-- batch sent again after a lost answer, a log file read twice and a request
-- logged twice all count once. Rows are deleted by age
-- (store.PruneObjectStorageReceipts).
CREATE TABLE object_storage_usage_receipts (
    id       text        PRIMARY KEY,
    added_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX object_storage_usage_receipts_added_idx ON object_storage_usage_receipts (added_at);

-- The month-to-date egress gauge compares both meters per workspace every minute
-- on every replica. 0275's index holds the older one without its workspace.
DROP INDEX usage_hourly_object_storage_egress_idx;
CREATE INDEX usage_hourly_object_storage_egress_idx ON usage_hourly (window_start)
    INCLUDE (workspace_id, quantity)
    WHERE resource_kind = 'object_storage' AND kind = 'object_storage_egress_bytes';
CREATE INDEX usage_hourly_object_storage_download_idx ON usage_hourly (window_start)
    INCLUDE (workspace_id, quantity)
    WHERE resource_kind = 'object_storage' AND kind = 'egress_bytes';
