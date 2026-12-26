-- ADR047 D11: a `/bex review` of a fork's pull request to a public repository.
-- review_fork_sha is the pull request's head commit as GitHub reported it in
-- the same answer that said the repository is public; the session reviews
-- exactly that commit. It is empty for every other session. The fork's branch
-- is not in the repository, so review_head_ref, the branch the checkout starts
-- from, holds the pull request's base branch instead. Whatever reaches a
-- session (credentials, skills, secrets, network, further turns) reads this
-- column to leave a stranger's code with nothing but public data. Only the
-- internal PR intake sets it, at create, and it never changes.
--
-- The check is added NOT VALID: every existing row holds the default, which
-- satisfies it, and skipping the validation scan keeps the lock brief. New and
-- updated rows are still checked.
ALTER TABLE agent_sessions
    ADD COLUMN review_fork_sha text NOT NULL DEFAULT '';

ALTER TABLE agent_sessions
    ADD CONSTRAINT agent_sessions_fork_review_check
        CHECK (review_fork_sha = ''
            OR (review_pr_number > 0 AND review_fork_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$')) NOT VALID;
