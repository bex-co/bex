-- w33/m1061 follow-up: a snapshot captured from an agent-session sandbox is
-- a clone of the session's filesystem, so the row remembers which session
-- the source sandbox belonged to ('' for an ordinary sandbox). Restoring
-- such a snapshot then takes the same session gate as capturing it, fresh
-- session can_view_sensitive plus agents.manage for a bex API key, instead
-- of laundering the session's files through a generic create. Existing rows
-- backfill from every durable sandbox -> session/build binding (mirroring
-- 0402): sandbox_records (ended sandboxes), agent_session_sandboxes (live
-- and ended session sandboxes — createAgentSandbox writes no sandbox_records
-- row while the pod is live), agent_session_dispatches.previous_sandbox_id
-- (reaped sandboxes outliving deleted session maps), and
-- agent_repo_environment_builds (repo environment build sandboxes).
ALTER TABLE sandbox_snapshots
    ADD COLUMN IF NOT EXISTS source_agent_session_id TEXT NOT NULL DEFAULT '';

UPDATE sandbox_snapshots s
SET source_agent_session_id = l.principal
FROM (
    SELECT workspace_id, sandbox_id, agent_session_id AS principal
    FROM sandbox_records
    WHERE agent_session_id <> ''
    UNION
    SELECT workspace_id, sandbox_id, session_id
    FROM agent_session_sandboxes
    UNION
    SELECT workspace_id, previous_sandbox_id, session_id
    FROM agent_session_dispatches
    WHERE previous_sandbox_id <> ''
    UNION
    SELECT workspace_id, sandbox_id, id
    FROM agent_repo_environment_builds
    WHERE sandbox_id <> ''
) l
WHERE l.workspace_id = s.workspace_id
  AND l.sandbox_id = s.source_sandbox_id
  AND l.principal <> ''
  AND s.source_agent_session_id = '';
