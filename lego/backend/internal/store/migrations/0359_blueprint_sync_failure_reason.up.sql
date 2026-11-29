-- w3/143 (docs/render-artifacts/blueprint-pages.md § Resources):
-- failure_reason stores the machine-readable BlueprintPreviewReason code when
-- a Blueprint sync fails reading its repository (e.g.
-- repo_not_found_or_no_access, access_denied, branch_not_found,
-- file_not_found), so the dashboard's Resources page can tell an unreachable
-- repository from a failed deploy or validation error without parsing prose.
-- Empty for successful syncs, validation/deploy failures and pre-0359 rows.
ALTER TABLE blueprint_syncs
  ADD COLUMN IF NOT EXISTS failure_reason text NOT NULL DEFAULT '';
