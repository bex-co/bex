import { currentCreateType } from "@/common/components/dashboard-layout/create-type-items";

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
    (to === "/sandbox-groups" && pathname === "/sandbox-group/new") ||
    (to === "/billing" &&
      (pathname === "/i" ||
        pathname === "/usage" ||
        pathname === "/pending-invoice" ||
        BILLING_PREFIXES.some((p) => pathname.startsWith(p))))
  );
}
