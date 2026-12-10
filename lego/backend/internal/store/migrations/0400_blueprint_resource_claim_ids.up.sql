-- w33/m959: a Blueprint's claim on a Postgres or Key Value records the id of
-- the datastore it holds, so a sync follows the datastore through a rename
-- outside the file instead of creating a second one under the declared name,
-- and renames it back as Render's next sync overwrites the change
-- (render.com/docs/infrastructure-as-code). The claim stays keyed by the
-- declared name. '' is a claim recorded before this column, matched by name
-- until the next sync records its id.
ALTER TABLE blueprint_resource_claims
ADD COLUMN IF NOT EXISTS resource_id TEXT NOT NULL DEFAULT '';
