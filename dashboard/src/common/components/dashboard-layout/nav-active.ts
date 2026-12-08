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
// Render's Billing navigation selects on `/billing/*`, `/i/*`, `/usage/*`,
// and `/pending-invoice/*` (w3/149).
const BILLING_PREFIXES = ["/i/", "/usage/", "/pending-invoice/"];

export function isNavItemActive(pathname: string, to: string): boolean {
  if (to === "/") {
    return (
      pathname === "/" ||
      // Render's `/new` service-type chooser (w3/154).
      pathname === "/new" ||
      pathname === "/new/" ||
      // The create pages the Overview's New menu opens, at Render's URLs.
      currentCreateType(pathname) !== null ||
      PROJECTS_PREFIXES.some((p) => pathname.startsWith(p))
    );
  }
  return (
    pathname === to ||
    pathname.startsWith(`${to}/`) ||
    // Render's singular create URLs sit under Blueprints: the create page
    // and the Create Blueprint page Generate Blueprint opens (w3/m681).
    (to === "/blueprints" &&
      (pathname === "/blueprint/new" || pathname === "/blueprint/generate")) ||
    // Render's workspace-level New Environment Group route sits under
    // Environment Groups; project-scoped `/project/.../new/env-group` stays
    // under Projects via PROJECTS_PREFIXES (w3-routine/220).
    (to === "/env-groups" && pathname === "/new/env-group") ||
    // Render's singular create and direct sandbox/snapshot link URLs sit under
    // Sandbox Groups (w3/156, w3-routine/221).
    (to === "/sandbox-groups" &&
      (pathname === "/sandbox-group/new" ||
        pathname.startsWith("/sandboxes/") ||
        pathname.startsWith("/sandbox-snapshots/"))) ||
    // Render's singular webhook detail routes (`/webhook/$webhookId`,
    // `/activity`, `/settings`, and `/webhook/new`) sit under Webhooks
    // (w3-routine/220).
    (to === "/webhooks" && pathname.startsWith("/webhook/")) ||
    (to === "/billing" &&
      (pathname === "/i" ||
        pathname === "/usage" ||
        pathname === "/pending-invoice" ||
        BILLING_PREFIXES.some((p) => pathname.startsWith(p))))
  );
}
