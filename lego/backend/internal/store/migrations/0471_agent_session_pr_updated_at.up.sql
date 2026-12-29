-- w36/066: which of two GitHub answers about a session's pull request is newer.
-- pr_updated_at is the pull request's own updated_at in the answer or delivery
-- pr_state came from, so a late or replayed delivery, or a slower poll, never
-- turns a newer state back. NULL until the next read, which is then taken.
ALTER TABLE agent_sessions ADD COLUMN pr_updated_at timestamptz;
