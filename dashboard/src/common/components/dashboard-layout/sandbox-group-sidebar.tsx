import { useRouterState } from "@tanstack/react-router";
import {
  isSandboxGroupNavItemActive,
  SANDBOX_GROUP_NAV_GROUPS,
} from "@/features/sandbox-group-pages/lib/nav";
import { useSandboxGroup } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { NavPageCrumb, type PageCrumbProps } from "./page-crumb";
import { useShownPathname } from "./resource-page-nav";
import { ResourceSidebar } from "./resource-sidebar";
import { SidebarNavGroups, type SidebarNav } from "./sidebar-nav-groups";

/**
 * The sandbox group's name and its pages, which the sidebar and the top bar's
 * last crumb draw; no nav for an id the caller cannot see.
 *
 * Reads the group through the same document and variables as the group
 * layout, so Apollo serves it from the cache.
 */
function useSandboxGroupNav(
  sandboxGroupId: string,
  pathname: string,
): { name: string | null; nav: SidebarNav | null } {
  const { group, loading } = useSandboxGroup(sandboxGroupId);
  // An id the caller can't see gets no nav — the layout renders its
  // not-found state. While the read loads, draw a skeleton title matching the
  // header frame instead of the raw sbg- id (w3/139).
  const showNav = loading || group !== null;
  const name = group?.name ?? (loading ? null : sandboxGroupId);

  return {
    name,
    nav: showNav
      ? {
          groups: [...SANDBOX_GROUP_NAV_GROUPS],
          linkParams: { sandboxGroupId },
          isItemActive: (to) =>
            isSandboxGroupNavItemActive(pathname, sandboxGroupId, to),
        }
      : null,
  };
}

/**
 * Render parity (w1/m658): a sandbox group's pages swap the workspace nav for
 * the group's own sidebar, as Render's do: Sandboxes, Snapshots, Custom
 * images, then Settings (features/sandbox-group-pages/lib/nav.ts).
 */
export function SandboxGroupSidebar({
  sandboxGroupId,
}: {
  sandboxGroupId: string;
}) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { name, nav } = useSandboxGroupNav(sandboxGroupId, pathname);
  return (
    <ResourceSidebar name={name}>
      {nav ? <SidebarNavGroups {...nav} /> : null}
    </ResourceSidebar>
  );
}

/** The top bar's last crumb on a sandbox group's pages. */
export function SandboxGroupPageCrumb({ id }: PageCrumbProps) {
  return <NavPageCrumb nav={useSandboxGroupNav(id, useShownPathname()).nav} />;
}
