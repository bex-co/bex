-- w41/034: what git printed as a static site's direct publish checked out its
-- commit (its `Updating files` and `Filtering content` meters, as while the
-- repository's Git LFS files download), copied from status.cloneLines with
-- clone_checked_out_at. The deploy log writes each line between `==> Cloning
-- from` and `==> Checking out commit`, where a build's clone step prints them.
-- '' is none.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS clone_checkout_output text NOT NULL DEFAULT '';
