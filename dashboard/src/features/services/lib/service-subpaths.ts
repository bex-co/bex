import { splatParts } from "@/common/lib/render-alias";
import {
  metricsPeriodSearch,
  type RangePresetID,
} from "@/features/metrics/lib/range";

/** The pages a sub-path of a service URL can land on (below). */
export type ServiceSubpathPage = "/disk" | "/metrics" | "/deploys/$deployId";

/** Where a sub-path of `/services/<id>/` with no page of its own lands. */
export interface ServiceSubpathLanding {
  /** The page; null is the service's root, its type's primary tab. */
  page: ServiceSubpathPage | null;
  /** The deploy, for `/deploys/$deployId`. */
  deployId?: string;
  /** Search keys the landing sets over the link's own query. */
  search?: { range?: RangePresetID };
}

/**
 * Render's service sub-paths whose name or shape is not bex's (w3/m707;
 * Render's service route table, docs/render-artifacts/dashboard-routes.md
 * § Service sub-tab map): `disks` is bex's Disk page; `metrics/<period>`
 * opens Metrics on the window Render's period table maps it to; a deploy's
 * page answers any of its sub-paths, as Render's `deploys/:deployId/*` does.
 * Anything else lands on the service's root, as Render's `*` route sends it
 * there: its PR previews and one-off jobs (DO_NOT_DO), its deprecated
 * per-resource sharing, and a path it does not route. `shell/<instance>` is
 * a page of its own (w1/m691).
 */
export function serviceSubpathLanding(
  splat: string | undefined,
): ServiceSubpathLanding {
  const [page, child, ...rest] = splatParts(splat);
  switch (page) {
    case "disks":
      if (child === undefined) return { page: "/disk" };
      break;
    case "metrics":
      if (child !== undefined && rest.length === 0) {
        return { page: "/metrics", search: metricsPeriodSearch(child) };
      }
      break;
    case "deploys":
      if (child !== undefined && rest.length > 0) {
        return { page: "/deploys/$deployId", deployId: child };
      }
      break;
  }
  return { page: null };
}

/**
 * The landings a static site's own pages hold. It has no Disk: Render's tree
 * draws its Disk page for a static site, and bex lands the URL on Events
 * (ADR018's Static site row, w4/836).
 */
export const STATIC_SUBPATH_PAGES: ReadonlySet<ServiceSubpathPage> = new Set([
  "/metrics",
  "/deploys/$deployId",
]);
