-- w34-routine/651: whether the caller that asked for the deploy named its commit
-- (Render's commitId, a deploy hook's ref) instead of the branch. A Blueprint's
-- plan names such a commit when its sync would move the service off it, as it
-- names the one a rollback runs. false for every deploy before this column.
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS commit_chosen boolean NOT NULL DEFAULT false;
