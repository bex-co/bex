-- w22/073: the dependency waits that held a deploy's release while its row
-- was queued: a linked Postgres or Key Value still being created (w6/184), or a
-- linked service's first deploy (w6/189). Each element is the operator's Ready
-- reason and message, {"reason": …, "message": …}, in the order the control
-- plane first saw them. The deploy log renders them through its allow-list and
-- keeps their wait lines once the deploy starts, as Render's log keeps every
-- line it printed. NULL is none.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS queued_waits jsonb;
