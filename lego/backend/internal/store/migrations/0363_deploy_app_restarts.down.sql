ALTER TABLE deploys
  DROP COLUMN IF EXISTS app_restart_instances,
  DROP COLUMN IF EXISTS app_restarted_at;
