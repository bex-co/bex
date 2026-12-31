import { useRouterState } from "@tanstack/react-router";
import { shownName } from "@/common/lib/utils/shown-name";
import {
  databaseNavGroups,
  isDatabaseNavItemActive,
} from "@/features/databases/components/database-nav";
import { useDatabase } from "@/features/databases/hooks/use-database";
import { readReplicaPrimaryId } from "@/features/databases/lib/read-replicas";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { NavPageCrumb, type PageCrumbProps } from "./page-crumb";
import { useShownPathname } from "./resource-page-nav";
import { ResourceSidebar } from "./resource-sidebar";
import { SidebarNavGroups, type SidebarNav } from "./sidebar-nav-groups";

/**
 * The Postgres database's name and its pages, which the sidebar and the top
 * bar's last crumb draw; no nav for an id the caller cannot see.
 *
 * Reads the database through `useDatabase(databaseId)` — the same document
 * and variables the detail layout reads, cache-first and without a second
 * poll, so Apollo serves it with no extra request and the sidebar agrees with
 * the layout on whether the database exists. The entries never depend on the
 * database itself, only on its id, which names a read replica, so the loading
 * sidebar already draws them all.
 */
function useDatabaseNav(
  databaseId: string,
  pathname: string,
): { name: string | null; nav: SidebarNav | null } {
  const { database, loading } = useDatabase(databaseId, { poll: false });
  // An id the caller can't see gets no nav — the layout renders its
  // not-found state, and a sidebar of dead links would contradict it. While
  // the read loads, draw a skeleton title matching the header frame instead of
  // the raw dpg- id (w3/139).
  const showNav = loading || database !== null;
  const name =
    database || !loading ? shownName(database?.name, databaseId) : null;
  const { denied } = useCapabilities();

  return {
    name,
    nav: showNav
      ? {
          groups: databaseNavGroups({
            replica: readReplicaPrimaryId(databaseId) !== null,
            logsDenied: denied("can_view_logs"),
            metricsDenied: denied("can_view_activity"),
          }),
          linkParams: { databaseId },
          isItemActive: (to) =>
            isDatabaseNavItemActive(pathname, databaseId, to),
        }
      : null,
  };
}

/**
 * Render parity (w3/m641): a Postgres database's pages swap the workspace nav
 * for a resource sidebar, as a service's do (service-sidebar.tsx): Info /
 * Monitor: Logs, Metrics / Manage: Plan, Apps, Recovery, and a read replica's
 * Info / Monitor alone (w6/m1158; the lists live in
 * features/databases/components/database-nav.tsx).
 */
export function DatabaseSidebar({ databaseId }: { databaseId: string }) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { name, nav } = useDatabaseNav(databaseId, pathname);
  return (
    <ResourceSidebar name={name}>
      {nav ? <SidebarNavGroups {...nav} /> : null}
    </ResourceSidebar>
  );
}

/** The top bar's last crumb on a Postgres database's pages. */
export function DatabasePageCrumb({ id }: PageCrumbProps) {
  return <NavPageCrumb nav={useDatabaseNav(id, useShownPathname()).nav} />;
}
