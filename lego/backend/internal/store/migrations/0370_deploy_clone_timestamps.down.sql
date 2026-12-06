ALTER TABLE deploys
  DROP COLUMN IF EXISTS clone_checked_out_at,
  DROP COLUMN IF EXISTS clone_started_at;
