-- w8-routine/603 (docs/ADR049-render-yaml-parity.md § Blueprint onboarding):
-- when a Blueprint's whole file was first applied. `sync: false` values are
-- asked for until then and ignored after it. The status cannot say so: a first
-- sync that failed halfway leaves `created` as one that finished does, and
-- turning auto-sync off and on makes either `in_sync`. NULL: no sync has
-- applied the whole file yet.
ALTER TABLE blueprints
    ADD COLUMN first_applied_at timestamptz;

-- An existing Blueprint keeps being an update unless its history shows that its
-- first sync failed: it has no successful run and no plan that found nothing to
-- change, and either the run its one-step create recorded with it (the same
-- transaction, so the same created_at) or an approved plan did not succeed. A
-- Blueprint registered by a direct deploy before w4/368 has no run at all.
UPDATE blueprints b
SET first_applied_at = COALESCE(
    (SELECT min(r.completed_at) FROM blueprint_syncs r WHERE r.blueprint_id = b.id AND r.state = 'success'),
    b.no_changes_planned_at, b.last_sync_at, b.created_at)
WHERE b.status <> 'created'
  AND (b.no_changes_planned_at IS NOT NULL
    OR EXISTS (SELECT 1 FROM blueprint_syncs r WHERE r.blueprint_id = b.id AND r.state = 'success')
    OR NOT EXISTS (SELECT 1 FROM blueprint_syncs r
        WHERE r.blueprint_id = b.id AND r.state IN ('running', 'error')
          AND (r.created_at = b.created_at OR r.plan_actions IS NOT NULL)));
