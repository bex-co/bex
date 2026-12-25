DROP INDEX agent_sessions_review_pr_idx;
ALTER TABLE agent_sessions
    DROP CONSTRAINT agent_sessions_review_check,
    DROP COLUMN reviewed_turn,
    DROP COLUMN review_head_ref,
    DROP COLUMN review_pr_number;
