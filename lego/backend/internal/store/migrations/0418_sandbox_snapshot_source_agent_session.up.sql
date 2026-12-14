-- w33/m1061 follow-up: a snapshot captured from an agent-session sandbox is
-- a clone of the session's filesystem, so the row remembers which session
-- the source sandbox belonged to ('' for an ordinary sandbox). Restoring
-- such a snapshot then takes the same session gate as capturing it, fresh
-- session can_view_sensitive plus agents.manage for a bex API key, instead
-- of laundering the session's files through a generic create. Existing rows
-- backfill from the source sandbox's record, which has carried the binding
-- since 0402.
ALTER TABLE sandbox_snapshots
    ADD COLUMN IF NOT EXISTS source_agent_session_id TEXT NOT NULL DEFAULT '';

UPDATE sandbox_snapshots s
SET source_agent_session_id = r.agent_session_id
FROM sandbox_records r
WHERE r.workspace_id = s.workspace_id
  AND r.sandbox_id = s.source_sandbox_id
  AND r.agent_session_id <> ''
  AND s.source_agent_session_id = '';
