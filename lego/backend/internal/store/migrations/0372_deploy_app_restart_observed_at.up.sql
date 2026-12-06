-- w6/227: Render stamps "==> Instance <instance id> restarted" when its
-- platform notices the restart, in sub-second precision, rather than at the
-- container's whole-second start. The control plane copies each restart's
-- operator observation moment (status.releaseRollout.appRestarts[].observedAt)
-- onto the open deploy row at the same index as app_restarted_at and
-- app_restart_instances. NULL (or a NULL element) falls back to
-- app_restarted_at so rows written by an older control plane or operator keep
-- their existing stamp.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS app_restart_observed_at timestamptz[];
