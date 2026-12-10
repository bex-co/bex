-- w5/m930: the compute plan a deploy's release runs, a tier id, recorded when
-- the release opens, so an out-of-memory event of that deploy names the limit
-- it ran out of whatever plan is saved or deployed since. Rows written before
-- it, and deploys that never opened a release, keep ''.
ALTER TABLE deploys
    ADD COLUMN IF NOT EXISTS plan TEXT NOT NULL DEFAULT '';
