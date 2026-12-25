-- ADR047 D11: a `/bex review` comment starts a session that reviews the pull
-- request and changes nothing. The row records which pull request it reviews
-- (review_pr_number, 0 for every other session) and that pull request's head
-- branch, which its checkout starts from (review_head_ref). It never records
-- a pull request of its own (pr_number stays 0), so it owns none: comments,
-- reviews and CI failures never reach it, and the pull request can still be
-- taken over. Every credential and pull-request verb reads review_pr_number
-- to refuse what a review may not do. reviewed_turn is the last turn that
-- posted its review, so a turn posts one. Only the internal PR intake sets
-- the first two, at create, and they never change.
--
-- The check is added NOT VALID: every existing row holds the defaults, which
-- satisfy it, and skipping the validation scan keeps the lock brief. New and
-- updated rows are still checked.
ALTER TABLE agent_sessions
    ADD COLUMN review_pr_number integer NOT NULL DEFAULT 0,
    ADD COLUMN review_head_ref text NOT NULL DEFAULT '',
    ADD COLUMN reviewed_turn integer NOT NULL DEFAULT 0;

ALTER TABLE agent_sessions
    ADD CONSTRAINT agent_sessions_review_check
        CHECK ((review_pr_number = 0 AND review_head_ref = '' AND reviewed_turn = 0)
            OR (review_pr_number > 0 AND char_length(review_head_ref) BETWEEN 1 AND 255
                AND reviewed_turn >= 0 AND repo <> '' AND takeover_pr_number = 0)) NOT VALID;

-- A redelivered comment looks for the review it already started.
CREATE INDEX agent_sessions_review_pr_idx ON agent_sessions (repo, review_pr_number)
    WHERE review_pr_number > 0;
