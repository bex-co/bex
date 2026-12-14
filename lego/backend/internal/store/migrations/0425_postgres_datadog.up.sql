-- w2/130: a Postgres's Datadog monitoring (Render's datadogAPIKey and
-- datadogSite on POST/PATCH /v1/postgres). One row per monitored database.
-- The API key is never a column: it lives in OpenBao
-- (metrics-streams/<workspace>/postgres/<id>); a row exists only while a key
-- is stored.
CREATE TABLE postgres_datadog (
    postgres_id  text        PRIMARY KEY,
    workspace_id text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    site         text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX postgres_datadog_workspace_idx ON postgres_datadog (workspace_id);
