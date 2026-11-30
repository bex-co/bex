import { createFileRoute } from "@tanstack/react-router";
import {
  newPathLanding,
  redirectPreservingSuffix,
  splatParts,
} from "@/common/lib/render-alias";

/**
 * Render's `/new/<slug>` (w3/m705, w3/154): a service type, Render's other
 * create slugs (`postgres`, `kv`, `blueprints`, …) and `team` open their
 * create pages, read case-insensitively, with the query and hash kept; an
 * unknown slug lands on `/new` (`RENDER_NEW_LANDING`). Bare `/new`
 * (`routes/new.index.tsx`), `/new/database`, `/new/redis`, `/new/project`,
 * `/new/workspace` and `/new/env-group` are routes of their own and answer
 * first.
 */
export const Route = createFileRoute("/new/$")({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      newPathLanding(splatParts(params._splat)[0]),
      location,
    );
  },
});
