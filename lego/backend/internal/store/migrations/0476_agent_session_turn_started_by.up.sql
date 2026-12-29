-- ADR047 D12: the member each turn works for, so that ending one member's
-- turns never ends a colleague's. Empty reads as the session's creator, which
-- is right for almost every older turn and for one an older replica writes. A
-- constant default rewrites no row.
ALTER TABLE agent_session_turns
    ADD COLUMN started_by text NOT NULL DEFAULT '';
