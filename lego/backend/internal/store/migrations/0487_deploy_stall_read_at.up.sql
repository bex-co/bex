-- w3-routine/371: the App status behind a deploy's stall reason.
--
-- Every bex-api replica runs reconcile passes, and a pass reads every App's
-- status before it records the first one, so it can record after another
-- replica's pass that read a newer status. Its older reading replaced the
-- stall reason, and ended for good the port scan the deploy log narrates.
--
-- stall_read_at is when the status behind stall_reason was read.
-- SetDeployStallReason records nothing from a status read before it. NULL is a
-- row no such write has reached yet: any reading may replace its reason.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS stall_read_at timestamptz;
