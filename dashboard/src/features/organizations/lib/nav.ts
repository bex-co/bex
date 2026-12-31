import { LayoutDashboard, Settings, Users } from "lucide-react";
import {
  resourcePageNav,
  resourcePageNavItem,
} from "@/common/components/dashboard-layout/resource-page-nav";

// An organization's pages, in the order and with the icons of Render's sidebar
// (its entry chunk `index-D8BgFBVb.js`, 2026-12-30). Render has Billing before
// Settings, behind a flag; bex bills each workspace on its own
// (docs/ADR115-organizations.md D2). One source of truth: the organization's
// tab bar (organization-page-header.tsx) and the top bar's last crumb draw it.
export const ORGANIZATION_PAGES = [
  resourcePageNavItem(
    "/org/$orgId/workspaces",
    "organizations.navWorkspaces",
    LayoutDashboard,
  ),
  resourcePageNavItem("/org/$orgId/members", "organizations.navMembers", Users),
  resourcePageNavItem(
    "/org/$orgId/settings",
    "organizations.navSettings",
    Settings,
  ),
];

const NAV = resourcePageNav("/org/$orgId", [{ items: ORGANIZATION_PAGES }]);

/** Whether the entry `to` is the page `pathname` is on. */
export function isOrganizationPageOpen(
  pathname: string,
  organizationId: string,
  to: string,
): boolean {
  return NAV.isActive(pathname, organizationId, to);
}
