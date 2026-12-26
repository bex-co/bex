-- w37/028: a dashboard (GraphQL) Resume of a service only a crash loop held is
-- that hold's suspender_removed, with the user who resumed it as resumedByUser,
-- and no suspender_removed of the user's beside it (the user's ruling of
-- 2026-12-25, inferred from Render's dashboard code).
--
-- suspender_actor  the platform hold an apps.Resume row lifted for a caller who
--                  held none (stuck_crashlooping): that suspender_removed's
--                  actor. NULL on every other row.
ALTER TABLE audit_events
  ADD COLUMN IF NOT EXISTS suspender_actor text;
