-- ADR098 D6: every read answers a turn's structured result with [redacted:NAME]
-- where it held a session secret's value. result_redacted says the stored copy
-- is already that one: a submission stores it so, and a read that finds false
-- redacts the result, writes it back and sets true, so later reads read no
-- secret. A constant default rewrites no row.
ALTER TABLE agent_session_turns
    ADD COLUMN result_redacted boolean NOT NULL DEFAULT false;
