-- w6/m1003 (ADR129): a workspace's metrics stream, Render's
-- /metrics-stream/{ownerId}: one provider and URL per workspace. The token is
-- never a column: it lives in OpenBao (has_token says whether one is stored).
CREATE TABLE metrics_stream_settings (
    workspace_id text        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    provider     text        NOT NULL CHECK (provider IN
        ('BETTER_STACK', 'GRAFANA', 'DATADOG', 'NEW_RELIC', 'HONEYCOMB', 'SIGNOZ', 'GROUNDCOVER', 'LOGFIRE', 'CUSTOM')),
    url          text        NOT NULL,
    has_token    boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
