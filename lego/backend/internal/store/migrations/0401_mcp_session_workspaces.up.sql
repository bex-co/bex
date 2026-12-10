-- 0401: an MCP session's selected workspace (w37/m946), what Render's
-- select_workspace stores and get_selected_workspace reads. Render keeps it in
-- Redis per MCP session, keyed by the Mcp-Session-Id its server issued at
-- initialize, and expires it 24 hours after it was last set or read
-- (render-mcp-server pkg/session/redis.go, #287). bex-api runs several
-- replicas, and a session's next request can reach any of them, so the
-- selection lives here, where every replica reads it.
--
--   session_id    the Mcp-Session-Id bex-api issued at initialize
--                 (`mcp-session-<uuid>`), or the stdio process's own id
--   subject       the caller that selected (core.Identity.Subject): a
--                 session's selection is read back only by the caller that
--                 made it, so another credential presenting the same id
--                 reads nothing
--   workspace_id  the workspace selected; each call that uses it checks
--                 membership again, so a stale row grants nothing
--   expires_at    set to now + 24h whenever the row is written or read; a
--                 row past it reads as no selection, and the next selection
--                 deletes every expired row
--
-- The row is personal state: account deletion deletes it
-- (store.CleanupAccountSubject).
CREATE TABLE mcp_session_workspaces (
    session_id   text NOT NULL,
    subject      text NOT NULL,
    workspace_id text NOT NULL,
    expires_at   timestamptz NOT NULL,
    PRIMARY KEY (session_id, subject)
);

CREATE INDEX mcp_session_workspaces_expires_at_idx ON mcp_session_workspaces (expires_at);
CREATE INDEX mcp_session_workspaces_subject_idx ON mcp_session_workspaces (subject);
