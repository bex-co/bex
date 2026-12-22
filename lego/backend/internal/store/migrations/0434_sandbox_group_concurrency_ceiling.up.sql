-- w41/002: Render raised its per-group sandbox concurrency to 5,000 on Pro and
-- 10,000 on Scale (render.com/docs/sandboxes-limits § Sandbox concurrency
-- limits, read 2026-12-21), so bex's default ceiling on a group's
-- concurrency_limit rose from 1,000 to 10,000 (sandbox.RenderMaxGroupConcurrency).
-- A group starts at the ceiling and a higher PATCH was clamped to it, so a row
-- at the old ceiling is a group that never set a lower limit (a member who set
-- exactly 1,000 cannot be told apart): it moves to the new ceiling, and the
-- workspace's plan caps it on every read (100 on Hobby, 5,000 on Pro). A lower
-- limit stays as it is. updated_at stays: no member changed the group.
UPDATE sandbox_groups SET concurrency_limit = 10000 WHERE concurrency_limit = 1000;
