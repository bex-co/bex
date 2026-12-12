import {
  Activity,
  Bell,
  Bot,
  Box,
  Boxes,
  CalendarClock,
  CreditCard,
  FolderKanban,
  Layers,
  Network,
  Package,
  Settings,
  Shield,
  Webhook,
} from "lucide-react";
import type { SidebarNavGroup, SidebarNavItem } from "./sidebar-nav-groups";

// Render parity: one "Projects" entry groups every resource type (services,
// databases, key value) on a single page (`routes/index.tsx`), rather than a
// separate nav item per resource kind — `/databases`/`/keyvalue` still exist as
// routes (detail pages, deep links) but no longer get their own sidebar entry.
// The sidebar sits under the workspace switcher, so every entry in it is
// workspace-scoped — Settings included, pointing at the workspace's own settings
// (team, plan, integrations). Account settings (`/settings`) belong to the
// user, not the workspace, and hang off the header's user menu instead —
// Render's own split.
//
// Grouping mirrors Render's live sidebar (docs/render-artifacts/dashboard-routes.md
// § Sidebar navigation): an unlabeled top group (Projects/Blueprints/Environment
// Groups/...), then **Integrations** (Observability, Webhooks, Notifications, in Render's
// order), **Networking** (Network Access — w3/155;
// Private Links waits on w7/071, Dedicated IPs is a DO_NOT_DO non-goal), and
// **Workspace** (Billing — ADR023 — plus Settings).
export const NAV_GROUPS: SidebarNavGroup[] = [
  {
    items: [
      { labelKey: "common.navProjects", to: "/", icon: FolderKanban },
      { labelKey: "common.navBlueprints", to: "/blueprints", icon: Layers },
      { labelKey: "common.navRouter", to: "/router", icon: Network },
      { labelKey: "common.navAgents", to: "/agents", icon: Bot },
      {
        labelKey: "common.navAutomations",
        to: "/automations",
        icon: CalendarClock,
      },
      { labelKey: "common.navEnvGroups", to: "/env-groups", icon: Boxes },
      {
        labelKey: "common.navBuildSources",
        to: "/build-sources",
        icon: Package,
      },
      { labelKey: "common.navSandboxGroups", to: "/sandbox-groups", icon: Box },
    ],
  },
  {
    labelKey: "common.navIntegrationsGroup",
    items: [
      {
        labelKey: "common.navObservability",
        to: "/observability",
        icon: Activity,
      },
      { labelKey: "common.navWebhooks", to: "/webhooks", icon: Webhook },
      { labelKey: "common.navNotifications", to: "/notifications", icon: Bell },
    ],
  },
  {
    labelKey: "common.navNetworkingGroup",
    items: [
      {
        labelKey: "common.navNetworkAccess",
        to: "/network-access",
        icon: Shield,
      },
    ],
  },
  {
    labelKey: "common.navWorkspaceGroup",
    items: [
      { labelKey: "common.navUsage", to: "/billing", icon: CreditCard },
      {
        labelKey: "common.navSettings",
        to: "/workspace/settings",
        icon: Settings,
      },
    ],
  },
];

/**
 * The destinations a workspace sees: Agents and Automations only behind the
 * agents flag, Router only where `useRouterNavAvailable` says the workspace is
 * offered it (flag on and the companion service reachable), and Billing unless
 * the member's role is confirmed unable to view billing details (a Contributor
 * or a Viewer, as on Render, w9/m620; while capabilities load it stays, so an
 * Admin's sidebar never shifts). The sidebar and the ⌘K palette both read
 * this, so a destination added to NAV_GROUPS is searchable without a second
 * edit and never leaks past its gate (w21/031, w21/042).
 */
export function visibleNavGroups(
  groups: SidebarNavGroup[],
  flags: {
    agentsEnabled: boolean;
    routerAvailable: boolean;
    billingDenied?: boolean;
  },
): SidebarNavGroup[] {
  return filterNavGroups(
    groups,
    (item) =>
      ((item.to !== "/agents" && item.to !== "/automations") ||
        flags.agentsEnabled) &&
      (item.to !== "/router" || flags.routerAvailable) &&
      (item.to !== "/billing" || !flags.billingDenied),
  );
}

/** `groups` keeping only the items `keep` passes, and no group left empty. */
export function filterNavGroups(
  groups: SidebarNavGroup[],
  keep: (item: SidebarNavItem) => boolean,
): SidebarNavGroup[] {
  return groups
    .map((group) => ({ ...group, items: group.items.filter(keep) }))
    .filter((group) => group.items.length > 0);
}
