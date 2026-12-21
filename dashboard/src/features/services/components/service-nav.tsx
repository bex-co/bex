import type {
  SidebarNavGroup,
  SidebarNavItem,
} from "@/common/components/dashboard-layout/sidebar-nav-groups";
import { filterNavGroups } from "@/common/components/dashboard-layout/dashboard-nav";
import {
  Activity,
  ArrowRightLeft,
  Braces,
  ChartNoAxesCombined,
  Cpu,
  HardDrive,
  ListTodo,
  History,
  Rocket,
  ScrollText,
  Settings,
  SquareTerminal,
  Tags,
} from "lucide-react";
import type { ReactNode } from "react";
import type { ServiceTypeKey } from "@/features/services/types";
import type { ServiceBase } from "@/features/services/lib/service-base";
import { hasJobsPage } from "@/features/services/lib/service-jobs";
import { isCronType } from "@/features/services/lib/service-type";

// bex's subset of Render's service-page navigation, grouped the way Render's
// resource-scoped sidebar groups it (live captures 2026-07-16 + 2026-07-18 +
// 2026-07-29, docs/render-artifacts/dashboard-routes.md § Sidebar navigation):
// top-level items, then **Monitor** and **Manage** — and type-gated the way
// Render gates it (w5/m48, w5/m57). A static_site has no runtime instance (it
// serves from the object store via the shared static-server,
// docs/ADR029-static-sites.md), so it gets no Logs, Shell, or Compute;
// instead its Manage group carries Render's two dedicated edge-rule pages,
// Redirects/Rewrites and Headers. Every type but a cron job leads with
// Deploys, then Settings, with Events under Monitor, a static site's
// included, as Render's sidebar (`KW` in its public dashboard bundle, entry
// `index-srwP8GAU.js`, read 2026-12-11, w4/841) lists them for every type.
// A cron job leads with Runs, then Deploys, as Render's signed-in dashboard
// does (w3/m554, docs/render-artifacts/cron-dashboard.md; Render's docs still
// call its deploy list "Builds"). Compute is Render's page for the compute
// plan and scaling (w6/m483, docs/render-artifacts/compute-page.md); a cron
// job has none, its plan being its Settings' Compute section. Shell leads to
// bex's running-instance SSH instructions. Disk shipped with ADR082 (the
// stateless-first non-goal was reversed 2026-08-22); Previews remains a
// DO_NOT_DO non-goal. One-Off Jobs closes Manage for a web service, private
// service, background worker and cron job, as Render's does (w6/m999,
// docs/render-artifacts/one-off-jobs-page.md).
//
// One source of truth: the service sidebar
// (common/components/dashboard-layout/service-sidebar.tsx) renders these
// groups; nothing else may fork the list.

/** Build a service-nav item under `base` — its `to` stays within the current
 *  tree (`/services` or `/static`, Render parity w5/m57). `to` is a plain
 *  string on SidebarNavItem, so the base prefix needs no typed-route juggling. */
function navItem(
  base: ServiceBase,
  suffix: string,
  labelKey: SidebarNavItem["labelKey"],
  icon: SidebarNavItem["icon"],
): SidebarNavItem {
  return { labelKey, to: `${base}/$serviceId${suffix}`, icon };
}

/** The tabs of service activity — events (a cron job's runs among them),
 *  deploys, metrics and one-off jobs — which Render's Billing role does not view. */
const ACTIVITY_TABS = new Set<SidebarNavItem["labelKey"]>([
  "services.navDeploys",
  "services.navRuns",
  "services.navEvents",
  "services.navMetrics",
  "services.navJobs",
]);

type UpgradeTab = "shell" | "disk" | "jobs";

/** The items Render marks with its upgrade badge on a Free service. */
const UPGRADE_TABS: Partial<Record<SidebarNavItem["labelKey"], UpgradeTab>> = {
  "services.navShell": "shell",
  "services.navDisk": "disk",
  "services.navJobs": "jobs",
};

/**
 * The service's nav groups. `activityDenied` (w9/m621) is a confirmed
 * can_view_activity denial, a Billing member's, and drops the activity tabs;
 * `logsDenied` (w9/145) is a confirmed can_view_logs denial, a Viewer's or a
 * Billing member's, and drops Logs. Either drops any group it leaves empty.
 * While capabilities are still checking both are false, so an allowed
 * member's nav never shifts. `upgradeBadges` are drawn beside Shell, Disk and
 * One-Off Jobs, each given while its tab opens Render's upgrade dialog
 * (w1/m693, w6/m999): Shell's on the plan the instances run, Disk's and One-Off
 * Jobs' on the saved plan (w5/m928).
 */
export function serviceNavGroups(
  type: ServiceTypeKey | null,
  base: ServiceBase = "/services",
  {
    activityDenied = false,
    logsDenied = false,
    upgradeBadges = {},
  }: {
    activityDenied?: boolean;
    logsDenied?: boolean;
    upgradeBadges?: Partial<Record<UpgradeTab, ReactNode>>;
  } = {},
): SidebarNavGroup[] {
  const groups = filterNavGroups(
    serviceNavGroupsForType(type, base),
    (item) =>
      !(activityDenied && ACTIVITY_TABS.has(item.labelKey)) &&
      !(logsDenied && item.labelKey === "services.navLogs"),
  );
  if (!Object.values(upgradeBadges).some(Boolean)) return groups;
  return groups.map((group) => ({
    ...group,
    items: group.items.map((item) => {
      const tab = UPGRADE_TABS[item.labelKey];
      const badge = tab ? upgradeBadges[tab] : undefined;
      return badge ? { ...item, badge } : item;
    }),
  }));
}

function serviceNavGroupsForType(
  type: ServiceTypeKey | null,
  base: ServiceBase,
): SidebarNavGroup[] {
  const DEPLOYS = navItem(base, "/deploys", "services.navDeploys", Rocket);
  // A cron job's run history, beside its deploys (w2/m360, w3/m554).
  const RUNS = navItem(base, "/runs", "services.navRuns", History);
  const SETTINGS = navItem(base, "/settings", "services.navSettings", Settings);
  const DISK = navItem(base, "/disk", "services.navDisk", HardDrive);
  const EVENTS = navItem(base, "/events", "services.navEvents", Activity);
  const LOGS = navItem(base, "/logs", "services.navLogs", ScrollText);
  const METRICS = navItem(
    base,
    "/metrics",
    "services.navMetrics",
    ChartNoAxesCombined,
  );
  const ENVIRONMENT = navItem(base, "/env", "services.navEnvironment", Braces);
  const SHELL = navItem(base, "/shell", "services.navShell", SquareTerminal);
  const JOBS = navItem(base, "/jobs", "services.navJobs", ListTodo);
  const COMPUTE = navItem(base, "/compute", "services.navCompute", Cpu);
  const REDIRECTS = navItem(
    base,
    "/redirects",
    "services.navRedirects",
    ArrowRightLeft,
  );
  const HEADERS = navItem(base, "/headers", "services.navHeaders", Tags);

  // A static_site has no runtime Logs/Shell/Compute, and its Manage group
  // carries Render's two dedicated edge-rule pages (w5/m57, w4/841).
  if (type === "static") {
    return [
      { items: [DEPLOYS, SETTINGS] },
      { labelKey: "common.navMonitorGroup", items: [EVENTS, METRICS] },
      {
        labelKey: "common.navManageGroup",
        items: [ENVIRONMENT, REDIRECTS, HEADERS],
      },
    ];
  }
  // While the type is still unknown (null), show only the entries that sit in
  // the same place for every type, so nothing type-specific flashes then
  // moves or vanishes once it resolves — a cron job puts Runs above Deploys,
  // and a static site must never flash Shell/Compute, so those wait for the
  // type.
  const topLevel =
    type === null
      ? [SETTINGS]
      : type === "cron"
        ? [RUNS, DEPLOYS, SETTINGS]
        : [DEPLOYS, SETTINGS];
  // Render's sidebar (`KW`, entry `index-srwP8GAU.js`, read 2026-12-11,
  // w4/843) orders Manage as Compute, Environment, Shell, Previews, Disk,
  // One-Off Jobs; bex has no Previews, so Disk follows Shell directly and
  // One-Off Jobs follows Disk. Disk is type-gated to exactly what the API
  // accepts — web, private, and worker (validateDisk in lego/backend/internal/apps/disks.go).
  // A cron job's own sidebar on Render (cron-dashboard.md) has Environment
  // and Shell, and no Disk or Compute: it has no long-running instance to
  // mount a volume on, and its plan is its Settings' Compute section.
  // While the type is unknown Manage shows Environment alone: every type has
  // it, and the entries the type adds around it never reorder it.
  const diskEligible =
    type === "web" || type === "private" || type === "worker";
  const manage =
    type === null
      ? [ENVIRONMENT]
      : type === "cron"
        ? [ENVIRONMENT, SHELL, JOBS]
        : [
            COMPUTE,
            ENVIRONMENT,
            SHELL,
            ...(diskEligible ? [DISK] : []),
            ...(hasJobsPage(type) ? [JOBS] : []),
          ];
  return [
    { items: topLevel },
    { labelKey: "common.navMonitorGroup", items: [EVENTS, LOGS, METRICS] },
    { labelKey: "common.navManageGroup", items: manage },
  ];
}

/**
 * The nav label of the tab `pathname` is exactly on — the tab's heading in
 * the detail layout, so every tab names itself with the same words as its
 * sidebar entry (on a phone the sidebar is in a drawer, and nothing else on
 * the page said which tab was open). The Shell on one instance is still the
 * Shell tab (w1/m691). Null below any other tab (a deploy's detail page
 * carries its own title) or off the service tree.
 */
export function serviceTabLabelKey(
  pathname: string,
  serviceId: string,
  base: ServiceBase = "/services",
): SidebarNavItem["labelKey"] | null {
  const trimmed = pathname.replace(/\/+$/, "");
  const shell = `${base}/${serviceId}/shell`;
  const onInstance = trimmed.slice(0, trimmed.lastIndexOf("/")) === shell;
  const path = onInstance ? shell : trimmed;
  for (const type of ["web", "cron", "static"] as const) {
    for (const group of serviceNavGroups(type, base)) {
      for (const item of group.items) {
        if (item.to.replace("$serviceId", serviceId) === path) {
          return item.labelKey;
        }
      }
    }
  }
  return null;
}

/**
 * The heading of the tab a bare service URL lands on, while its pending frame
 * previews that tab (`ServiceRouteContentSkeleton`'s choice): Runs on a cron
 * job, Deploys otherwise, a static site's included (w4/841), and while the
 * type is unknown (service-root-redirect.ts). Without it that frame had no
 * heading and the tab dropped 52px when the landing page replaced it
 * (w4/m727). Null anywhere but the bare URL.
 */
export function serviceRootLandingLabelKey(
  pathname: string,
  serviceId: string,
  base: ServiceBase,
  serviceType: string | null,
): SidebarNavItem["labelKey"] | null {
  if (pathname.replace(/\/+$/, "") !== `${base}/${serviceId}`) return null;
  return serviceType && isCronType(serviceType)
    ? "services.navRuns"
    : "services.navDeploys";
}

/**
 * Whether `pathname` is a page Render draws without the service header (w3/106):
 * Logs, Metrics and Shell, and a deploy's detail and its Confirm Rollback
 * page (w1/m646, the same DeployContainer). Render's service and cron
 * layouts pass `hideResourceHeader` there (`CronJob-*.js` `ya`, walked signed
 * in 2026-11-25), giving the log explorer, the charts, the terminal and the
 * deploy's log the page's full height. Every other page keeps the header.
 */
export function serviceHeaderHidden(
  pathname: string,
  serviceId: string,
  base: ServiceBase = "/services",
): boolean {
  const prefix = `${base}/${serviceId}/`;
  const path = pathname.replace(/\/+$/, "");
  if (!path.startsWith(prefix)) return false;
  return /^(?:logs|metrics|shell(?:\/[^/]+)?|deploys\/[^/]+(?:\/rollback)?)$/.test(
    path.slice(prefix.length),
  );
}
