-- w33/m974 t006: a bex API key without the agents permissions sees no agent
-- session's sandbox, live or ended (ADR047: a session's sandbox belongs to the
-- agents area, not to generic sandboxes). A live sandbox carries its session
-- in its bex.co/agent-session stamp, which a repository environment build's
-- sandbox carries too, naming its build; an ended one is read from its
-- record, whose view keeps no stamp, so the record keeps the stamp itself. ''
-- for a Render sandbox. Written with the record (recordEnded, at a
-- terminate), and by an ending write only when the record has none yet.
ALTER TABLE sandbox_records
  ADD COLUMN IF NOT EXISTS agent_session_id text NOT NULL DEFAULT '';

-- Records written before this column take the stamp from what names the
-- sandbox's session or build: the durable sandbox -> session map (0206), a
-- dispatch's previous sandbox, which names sandboxes reaped before their
-- session adopted one and outlives a deleted session's map rows (0105), and a
-- build's sandbox (0269). Such a sandbox is recorded under its substrate id,
-- the id all three name it by.
UPDATE sandbox_records r SET agent_session_id = l.principal
FROM (
    SELECT workspace_id, sandbox_id, session_id AS principal FROM agent_session_sandboxes
    UNION ALL
    SELECT workspace_id, previous_sandbox_id, session_id FROM agent_session_dispatches
    WHERE previous_sandbox_id <> ''
    UNION ALL
    SELECT workspace_id, sandbox_id, id FROM agent_repo_environment_builds
    WHERE sandbox_id <> ''
) l
WHERE l.workspace_id = r.workspace_id AND l.sandbox_id = r.sandbox_id AND r.agent_session_id = '';
