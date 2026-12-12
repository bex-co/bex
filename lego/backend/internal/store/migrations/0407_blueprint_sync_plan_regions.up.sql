-- w10/m1021 (docs/ADR128-regions-and-data-centers.md): plan_regions stores the
-- Render regions a planned sync's Blueprint file names, sorted, so the sync's
-- page says once that they run in bex's one data center. A region places
-- nothing; the list is display data for bex's own GraphQL, never served on
-- REST or MCP. NULL for a sync that was not planned first, a failed plan, or a
-- row from before this migration.
ALTER TABLE blueprint_syncs
  ADD COLUMN IF NOT EXISTS plan_regions text[];
