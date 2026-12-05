-- w22/025: Render refuses to delete a sandbox image while "unexpired snapshots
-- that have not failed still depend on this build. This includes ... snapshots
-- of sandboxes restored from earlier snapshots of the build" (the pinned
-- OpenAPI's delete-sandbox-build, 409 image_in_use). source_build_id is the
-- imported image (its sbb- build id) a snapshot's filesystem descends from:
-- the build its source sandbox started from, or the one the snapshot that
-- sandbox was restored from descends from. NULL for a snapshot of a sandbox
-- that started from a template image.
ALTER TABLE sandbox_snapshots ADD COLUMN IF NOT EXISTS source_build_id text;

-- An image delete reads the snapshots that descend from it.
CREATE INDEX IF NOT EXISTS sandbox_snapshots_by_source_build ON sandbox_snapshots (workspace_id, source_build_id)
    WHERE source_build_id IS NOT NULL;

-- A snapshot captured before this column existed takes its lineage from its
-- source sandbox's record, whose view names the image it started from: a
-- build's sbb- id, or the snp- id of the snapshot it was restored from, which
-- is followed back the same way.
WITH RECURSIVE origin (id, workspace_id, image, depth) AS (
    SELECT s.id, s.workspace_id, r.view ->> 'image', 0
    FROM sandbox_snapshots s
    JOIN sandbox_records r ON r.workspace_id = s.workspace_id AND r.sandbox_id = s.source_sandbox_id
    WHERE s.source_build_id IS NULL
  UNION ALL
    SELECT o.id, o.workspace_id, r.view ->> 'image', o.depth + 1
    FROM origin o
    JOIN sandbox_snapshots p ON p.id = o.image AND p.workspace_id = o.workspace_id
    JOIN sandbox_records r ON r.workspace_id = p.workspace_id AND r.sandbox_id = p.source_sandbox_id
    WHERE o.image LIKE 'snp-%' AND o.depth < 64
)
UPDATE sandbox_snapshots s SET source_build_id = o.image
FROM origin o
WHERE o.id = s.id AND o.image LIKE 'sbb-%';
