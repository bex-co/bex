-- w6/m1034: a workspace's Slack notification destination, Render's Connect
-- Slack (docs/ADR052-notifications.md § Slack destination). One row per
-- connected workspace. The incoming-webhook URL is never a column: it lives in
-- OpenBao (notification-slack/<workspaceId>) and is never read back. broken_at
-- is set when Slack refuses a post (w6/m1035), so the page offers Reconnect.
CREATE TABLE notification_slack_connections (
    workspace_id  text        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    team_id       text        NOT NULL,
    team_name     text        NOT NULL,
    channel_id    text        NOT NULL,
    channel_name  text        NOT NULL,
    created_by    text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    broken_at     timestamptz
);

-- One in-flight Connect Slack attempt: who started it and for which workspace.
-- The signed state carries only the nonce; the callback consumes the row once.
CREATE TABLE slack_connect_transactions (
    nonce      text        PRIMARY KEY,
    tenant_id  text        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    subject    text        NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX slack_connect_transactions_subject_idx ON slack_connect_transactions (subject);
