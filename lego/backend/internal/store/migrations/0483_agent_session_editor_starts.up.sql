-- ADR054 D8: how many starts of an editor's sandbox resume has begun on the
-- session. A write that binds or settles a start names it by this number, so
-- one that read an earlier start changes nothing. An older replica does not
-- count the starts it begins. A constant default rewrites no row.
ALTER TABLE agent_sessions
    ADD COLUMN editor_starts integer NOT NULL DEFAULT 0;
