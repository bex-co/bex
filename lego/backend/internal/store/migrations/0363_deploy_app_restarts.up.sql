-- w6/m772: Render's deploy log writes "==> Instance <instance id> restarted"
-- at each restart of the instance during the deploy. The control plane copies
-- the operator's record of the release's app-container restarts
-- (status.releaseRollout.appRestarts) onto the release's own open deploy row:
-- each restart's start, in whole seconds as the kubelet reports it, and the
-- public instance id of the pod it restarted, at the same index. NULL is no
-- recorded restart (older rows write no such line).
ALTER TABLE deploys
  ADD COLUMN IF NOT EXISTS app_restarted_at timestamptz[],
  ADD COLUMN IF NOT EXISTS app_restart_instances text[];
