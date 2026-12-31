import { useRouterState } from "@tanstack/react-router";
import { shownName } from "@/common/lib/utils/shown-name";
import {
  isKeyValueNavItemActive,
  keyValueNavGroups,
} from "@/features/keyvalue/components/key-value-nav";
import { useKeyValue } from "@/features/keyvalue/hooks/use-key-value";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { NavPageCrumb, type PageCrumbProps } from "./page-crumb";
import { useShownPathname } from "./resource-page-nav";
import { ResourceSidebar } from "./resource-sidebar";
import { SidebarNavGroups, type SidebarNav } from "./sidebar-nav-groups";

/**
 * The Key Value instance's name and its pages, which the sidebar and the top
 * bar's last crumb draw; no nav for an id the caller cannot see.
 *
 * Reads the instance through `useKeyValue(keyValueId)` — the same document
 * and variables the detail layout reads, cache-first and without a second
 * poll, so Apollo serves it with no extra request and the sidebar agrees with
 * the layout on whether the instance exists. The entries never depend on the
 * instance itself, so the loading sidebar already draws them all.
 */
function useKeyValueNav(
  keyValueId: string,
  pathname: string,
): { name: string | null; nav: SidebarNav | null } {
  const { keyValue, loading } = useKeyValue(keyValueId, { poll: false });
  // An id the caller can't see gets no nav — the layout renders its
  // not-found state, and a sidebar of dead links would contradict it. While
  // the read loads, draw a skeleton title matching the header frame instead of
  // the raw red- id (w3/139).
  const showNav = loading || keyValue !== null;
  const name =
    keyValue || !loading ? shownName(keyValue?.name, keyValueId) : null;
  const { denied } = useCapabilities();

  return {
    name,
    nav: showNav
      ? {
          groups: keyValueNavGroups({
            logsDenied: denied("can_view_logs"),
            metricsDenied: denied("can_view_activity"),
          }),
          linkParams: { keyValueId },
          isItemActive: (to) =>
            isKeyValueNavItemActive(pathname, keyValueId, to),
        }
      : null,
  };
}

/**
 * Render parity (w3/m649): a Key Value instance's pages swap the workspace nav
 * for a resource sidebar, as a Postgres database's do (database-sidebar.tsx):
 * Info / Monitor: Logs, Metrics (the list lives in
 * features/keyvalue/components/key-value-nav.tsx).
 */
export function KeyValueSidebar({ keyValueId }: { keyValueId: string }) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { name, nav } = useKeyValueNav(keyValueId, pathname);
  return (
    <ResourceSidebar name={name}>
      {nav ? <SidebarNavGroups {...nav} /> : null}
    </ResourceSidebar>
  );
}

/** The top bar's last crumb on a Key Value instance's pages. */
export function KeyValuePageCrumb({ id }: PageCrumbProps) {
  return <NavPageCrumb nav={useKeyValueNav(id, useShownPathname()).nav} />;
}
