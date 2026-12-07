-- w36/m834 t004: snapshot the effective runtime a Git-backed deploy/build
-- ran with when the row opens, so later git.runtime or git -> image edits on a
-- build source or service never retroactively rewrite historical buildRun.runtime.
-- Empty for image builds/deploys and pre-migration rows (which fall back safely
-- to the carrier's current Spec only when still Git-backed).
ALTER TABLE deploys
    ADD COLUMN IF NOT EXISTS runtime text NOT NULL DEFAULT '';
