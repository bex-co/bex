-- w3/136 (docs/render-artifacts/blueprint-pages.md § A sync's page):
-- action_states stores the per-action outcome array (parallel to plan_actions,
-- JSON the apps layer owns: [{state, message?}, ...]) as deployParsedStack
-- applies each planned action, so a running or failed sync's page shows which
-- actions succeeded, which failed (with its reason) and which were never
-- reached. NULL before apply starts or for a row from before this migration;
-- readers fall back to the sync-level state (and "" on error for legacy rows).
ALTER TABLE blueprint_syncs
  ADD COLUMN IF NOT EXISTS action_states jsonb;
