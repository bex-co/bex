import { currentCreateType } from "@/common/components/dashboard-layout/create-type-items";

/** Route id of the root catch-all (`routes/$.tsx`), which renders Overview (`HomePage`). */
const CATCH_ALL_ROUTE_ID = "/$";

/** True when the resolved router matches hit the root `/$` Overview catch-all. */
export function isCatchAllRouteMatch(
  matches: ReadonlyArray<{ routeId: string }>,
): boolean {
  return matches.some((match) => match.routeId === CATCH_ALL_ROUTE_ID);
}

// "Projects" (to: "/") owns every route reachable from the Overview page or a
// project card — a project's own page, and each resource kind's list/detail/
// create routes — so it stays highlighted while browsing any of them, not
// just on the exact "/" path.
const PROJECTS_PREFIXES = ["/project/", "/services", "/databases", "/keyvalue"];
const PROJECTS_EXACT = ["/", "/new", "/new/"];
// Render's Billing navigation selects on `/billing/*`, `/i/*`, `/usage/*`,
// and `/pending-invoice/*` (w3/149).
const BILLING_PREFIXES = ["/i/", "/usage/", "/pending-invoice/"];

// Extra exact paths each nav item stays active on, beyond its own path and
// sub-paths: Render's singular create/detail URLs for the item.
const NAV_ALIASES: Readonly<Record<string, readonly string[]>> = {
  // The create page and the Create Blueprint page Generate Blueprint opens
  // sit under Blueprints (w3/m681).
  "/blueprints": ["/blueprint/new", "/blueprint/generate"],
  // The workspace-level New Environment Group route sits under Environment
  // Groups; project-scoped `/project/.../new/env-group` stays under Projects
  // via PROJECTS_PREFIXES (w3-routine/220).
  "/env-groups": ["/new/env-group"],
  "/sandbox-groups": ["/sandbox-group/new"],
  "/billing": ["/i", "/usage", "/pending-invoice"],
};

// Extra path prefixes each nav item stays active on, beyond its own sub-paths.
const NAV_ALIAS_PREFIXES: Readonly<Record<string, readonly string[]>> = {
  // Direct sandbox/snapshot link URLs sit under Sandbox Groups (w3/156,
  // w3-routine/221).
  "/sandbox-groups": ["/sandboxes/", "/sandbox-snapshots/"],
  // Singular webhook detail routes (`/webhook/$webhookId`, `/activity`,
  // `/settings`, and `/webhook/new`) sit under Webhooks (w3-routine/220).
  "/webhooks": ["/webhook/"],
  "/billing": BILLING_PREFIXES,
};

export function isNavItemActive(pathname: string, to: string): boolean {
  if (to === "/") {
    return (
      // Render's `/new` service-type chooser (w3/154) and the create pages
      // the Overview's New menu opens, at Render's URLs.
      PROJECTS_EXACT.includes(pathname) ||
      currentCreateType(pathname) !== null ||
      PROJECTS_PREFIXES.some((p) => pathname.startsWith(p))
    );
  }
  return (
    pathname === to ||
    pathname.startsWith(`${to}/`) ||
    (NAV_ALIASES[to]?.includes(pathname) ?? false) ||
    (NAV_ALIAS_PREFIXES[to]?.some((p) => pathname.startsWith(p)) ?? false)
  );
}
