-- w6/223: whether the clone Secret carried CloneAccessLost for this deploy's
-- release (the workspace's GitHub installation no longer grants a repository
-- the service was connected through). Copied from status.cloneLines beside
-- clone_lines so a static site's direct publish log writes Render's plain
-- "==> It looks like we don't have access to your repo, but we'll try to clone
-- it anyway." before "==> Cloning from".
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS clone_access_lost boolean NOT NULL DEFAULT false;
