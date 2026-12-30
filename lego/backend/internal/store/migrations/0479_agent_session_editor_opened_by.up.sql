-- ADR054 D8: the member whose editor the session's editor sandbox was started
-- or kept for. The Git mint admits that sandbox with no login open only while
-- one is named, and ending the member's turns (ADR047 D12) clears it. Empty on
-- a sandbox opened before this column: it pushes while a login is open. A
-- constant default rewrites no row.
ALTER TABLE agent_sessions
    ADD COLUMN editor_opened_by text NOT NULL DEFAULT '';
