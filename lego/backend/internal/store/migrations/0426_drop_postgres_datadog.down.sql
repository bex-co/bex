-- Restores w2/130's table (0425), empty.
CREATE TABLE postgres_datadog (
    postgres_id  text        PRIMARY KEY,
    workspace_id text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    site         text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX postgres_datadog_workspace_idx ON postgres_datadog (workspace_id);
