-- The code before w41/002 caps a group's concurrency_limit at 1,000 on every
-- read; this puts the rows back under that ceiling.
UPDATE sandbox_groups SET concurrency_limit = 1000 WHERE concurrency_limit > 1000;
