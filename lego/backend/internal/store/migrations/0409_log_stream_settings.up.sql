-- w6/m1002 (ADR129): a workspace's log stream settings, Render's
-- /logs/streams. resource_id '' is the workspace default (Render's owner
-- stream: endpoint plus preview send|drop); any other value is a per-resource
-- override (setting send|drop, with an endpoint for send). The token is never
-- a column: it lives in OpenBao (has_token says whether one is stored). Who
-- changed a stream is the audit log's row, not a column here.
CREATE TABLE log_stream_settings (
    workspace_id text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    resource_id  text        NOT NULL DEFAULT '',
    setting      text        NOT NULL CHECK (setting IN ('send', 'drop')),
    endpoint     text        NOT NULL DEFAULT '',
    has_token    boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, resource_id)
);
