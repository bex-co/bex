-- w6/225: when a static site's direct publish started cloning and checked out
-- its commit, copied from status.cloneLines beside clone_lines so the deploy
-- log stamps `==> Cloning from` and `==> Checking out commit` at those moments
-- rather than both at deploys.started_at.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS clone_started_at timestamptz,
  ADD COLUMN IF NOT EXISTS clone_checked_out_at timestamptz;
