import { Box, Camera, KeyRound, Layers, Settings } from "lucide-react";
import type {
  SidebarNavGroup,
  SidebarNavItem,
} from "@/common/components/dashboard-layout/sidebar-nav-groups";
import {
  resourcePageNav,
  resourcePageNavItem,
} from "@/common/components/dashboard-layout/resource-page-nav";

// A sandbox group's pages, as Render's group sidebar lists them (w1/m658,
// w6/m865, docs/render-artifacts/sandbox-groups.md § Credentials): Sandboxes
// (the group's index) and Settings, then under Manage: Credentials,
// Snapshots and Custom images. Render's `/sandbox-group/<id>` and its
// `sandboxes/*`, `credentials`, `snapshots/*` and `builds/*` are bex's
// `/sandbox-groups/<id>`, `credentials`, `snapshots` and `images`; a drawer
// is a search parameter of its page.
//
// One source of truth: the group sidebar
// (common/components/dashboard-layout/sandbox-group-sidebar.tsx) draws these
// groups and the group layout names each page with its entry's label.

export type SandboxGroupPagePath =
  "" | "/credentials" | "/snapshots" | "/images" | "/settings";

/** A page's route, typed for links and redirects. */
export function sandboxGroupPageRoute<P extends SandboxGroupPagePath>(page: P) {
  return `/sandbox-groups/$sandboxGroupId${page}` as const;
}

const SANDBOXES = resourcePageNavItem(
  sandboxGroupPageRoute(""),
  "sandboxGroupPages.navSandboxes",
  Box,
);
const CREDENTIALS = resourcePageNavItem(
  sandboxGroupPageRoute("/credentials"),
  "sandboxGroupPages.navCredentials",
  KeyRound,
);
const SNAPSHOTS = resourcePageNavItem(
  sandboxGroupPageRoute("/snapshots"),
  "sandboxGroupPages.navSnapshots",
  Camera,
);
const IMAGES = resourcePageNavItem(
  sandboxGroupPageRoute("/images"),
  "sandboxGroupPages.navImages",
  Layers,
);
const SETTINGS = resourcePageNavItem(
  sandboxGroupPageRoute("/settings"),
  "sandboxGroupPages.navSettings",
  Settings,
);

export const SANDBOX_GROUP_NAV_GROUPS: readonly SidebarNavGroup[] = [
  { items: [SANDBOXES, SETTINGS] },
  {
    labelKey: "common.navManageGroup",
    items: [CREDENTIALS, SNAPSHOTS, IMAGES],
  },
];

const NAV = resourcePageNav(
  "/sandbox-groups/$sandboxGroupId",
  SANDBOX_GROUP_NAV_GROUPS,
);

/** Whether the sidebar entry `to` is the page `pathname` is on. */
export function isSandboxGroupNavItemActive(
  pathname: string,
  sandboxGroupId: string,
  to: string,
): boolean {
  return NAV.isActive(pathname, sandboxGroupId, to);
}

/**
 * The open page's sidebar label, which is also its heading except on
 * Credentials (sandboxGroupPageHeadingKey). Null off the group's pages.
 */
export function sandboxGroupPageLabelKey(
  pathname: string,
  sandboxGroupId: string,
): SidebarNavItem["labelKey"] | null {
  return NAV.labelKey(pathname, sandboxGroupId);
}

/**
 * The open page's heading: its sidebar label, except Credentials, whose page
 * Render titles "Credential Brokering" under a sidebar entry "Credentials"
 * (w6/m865). Null off the group's pages.
 */
export function sandboxGroupPageHeadingKey(
  pathname: string,
  sandboxGroupId: string,
): SidebarNavItem["labelKey"] | null {
  const labelKey = sandboxGroupPageLabelKey(pathname, sandboxGroupId);
  return labelKey === "sandboxGroupPages.navCredentials"
    ? "sandboxGroupPages.credentialsTitle"
    : labelKey;
}
