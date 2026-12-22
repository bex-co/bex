import type {
  SidebarNavGroup,
  SidebarNavItem,
} from "@/common/components/dashboard-layout/sidebar-nav-groups";
import { filterNavGroups } from "@/common/components/dashboard-layout/dashboard-nav";
import {
  resourcePageNav,
  resourcePageNavItem,
} from "@/common/components/dashboard-layout/resource-page-nav";
import { readReplicaPrimaryId } from "@/features/databases/lib/read-replicas";
import {
  AppWindow,
  ChartNoAxesCombined,
  History,
  Info,
  ScrollText,
  SlidersHorizontal,
} from "lucide-react";

// A Postgres database's pages, as Render's sidebar lists them (w3/m641,
// docs/render-artifacts/postgres-dashboard.md): Info, then **Monitor** (Logs,
// Metrics) and **Manage** (Plan, Apps, Recovery). Render's Sharing page is a
// legacy page behind a flag and stays out. A read replica's id opens its own
// pages, as Render's `/d/<replica id>` does (w6/m1158): Info, also open on
// `/plan`, and Monitor, with no Manage group. A replica's id names it
// (`<database id>-ro-<name>`), so its sidebar is right before it loads.
//
// One source of truth: the database sidebar
// (common/components/dashboard-layout/database-sidebar.tsx) draws these groups
// and the detail layout names each page with its entry's label.

/** A page's path under the database, e.g. `/recovery`. */
export type DatabasePagePath =
  "/info" | "/logs" | "/metrics" | "/plan" | "/apps" | "/recovery";

/** A page's route, typed for links and redirects. */
export function databasePageRoute<P extends DatabasePagePath>(page: P) {
  return `/databases/$databaseId${page}` as const;
}

function navItem(
  page: DatabasePagePath,
  labelKey: SidebarNavItem["labelKey"],
  icon: SidebarNavItem["icon"],
  alsoActiveOn: readonly string[] = [],
) {
  return resourcePageNavItem(
    databasePageRoute(page),
    labelKey,
    icon,
    alsoActiveOn,
  );
}

// Info is also the bare URL's page, as on Render (`hrefPatterns: [/d/<id>]`).
// Plan is also the open page on Render's plan sub-pages, which land on it.
const INFO = navItem("/info", "databases.navInfo", Info, [""]);
const LOGS = navItem("/logs", "databases.navLogs", ScrollText);
const METRICS = navItem(
  "/metrics",
  "databases.navMetrics",
  ChartNoAxesCombined,
);
const PLAN = navItem("/plan", "databases.navPlan", SlidersHorizontal, [
  "/upgrade",
  "/high-availability-upgrade",
]);
const APPS = navItem("/apps", "databases.navApps", AppWindow);
const RECOVERY = navItem("/recovery", "databases.navRecovery", History);

const GROUPS: readonly SidebarNavGroup[] = [
  { items: [INFO] },
  { labelKey: "common.navMonitorGroup", items: [LOGS, METRICS] },
  { labelKey: "common.navManageGroup", items: [PLAN, APPS, RECOVERY] },
];

// A read replica's Info is also the open page on its `/plan`, Render's
// `hrefPatterns: [t, t/plan]` for a replica.
const REPLICA_INFO = navItem("/info", "databases.navInfo", Info, ["", "/plan"]);

const REPLICA_GROUPS: readonly SidebarNavGroup[] = [
  { items: [REPLICA_INFO] },
  { labelKey: "common.navMonitorGroup", items: [LOGS, METRICS] },
];

/**
 * The database's nav groups. `logsDenied` is a confirmed can_view_logs denial
 * (a Viewer's or a Billing member's, w9/145) and drops Logs, as Render drops
 * it without `viewDatabaseLogs`; `metricsDenied` is a confirmed
 * can_view_activity denial (a Billing member's, w9/m621) and drops Metrics,
 * as Render drops it without `viewDatabaseMetrics`. A group left empty is
 * dropped. While capabilities are still checking both are false, so an
 * allowed member's nav never shifts.
 */
export function databaseNavGroups({
  replica = false,
  logsDenied = false,
  metricsDenied = false,
}: {
  /** A read replica's pages: Info and Monitor (w6/m1158). */
  replica?: boolean;
  logsDenied?: boolean;
  metricsDenied?: boolean;
} = {}): SidebarNavGroup[] {
  return filterNavGroups(
    [...(replica ? REPLICA_GROUPS : GROUPS)],
    (item) =>
      !(logsDenied && item === LOGS) && !(metricsDenied && item === METRICS),
  );
}

const NAV = resourcePageNav("/databases/$databaseId", GROUPS);
const REPLICA_NAV = resourcePageNav("/databases/$databaseId", REPLICA_GROUPS);

/** Whether the sidebar entry `to` is the page `pathname` is on. */
export function isDatabaseNavItemActive(
  pathname: string,
  databaseId: string,
  to: string,
): boolean {
  const nav = readReplicaPrimaryId(databaseId) ? REPLICA_NAV : NAV;
  return nav.isActive(pathname, databaseId, to);
}

/**
 * The open page's sidebar label, which is also its heading. Null off the
 * database's pages.
 */
export function databasePageLabelKey(
  pathname: string,
  databaseId: string,
): SidebarNavItem["labelKey"] | null {
  return NAV.labelKey(pathname, databaseId);
}
