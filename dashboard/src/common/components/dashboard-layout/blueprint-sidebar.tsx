import { useRouterState } from "@tanstack/react-router";
import {
  BLUEPRINT_NAV_GROUPS,
  isBlueprintNavItemActive,
} from "@/features/blueprints/components/blueprint-nav";
import { useBlueprint } from "@/features/blueprints/hooks/use-blueprint";
import { canonicalBlueprintLinkId } from "@/features/blueprints/lib/link-id";
import { BACK_TO_BLUEPRINTS } from "./contextual-rails";
import { NavPageCrumb, type PageCrumbProps } from "./page-crumb";
import { useShownPathname } from "./resource-page-nav";
import { ResourceSidebar } from "./resource-sidebar";
import { SidebarNavGroups, type SidebarNav } from "./sidebar-nav-groups";

/**
 * The Blueprint's name and its pages, which the sidebar and the top bar's last
 * crumb draw; no nav for an id the caller cannot see.
 *
 * Reads the Blueprint through `useBlueprint` with the id the layout reads
 * (the API's exs- spelling of a `blp-` bookmark), cache-first and without a
 * second poll, so Apollo serves it with no extra request and the sidebar
 * agrees with the layout on whether the Blueprint exists. The entries never
 * depend on the Blueprint, so the loading sidebar already draws them all.
 */
function useBlueprintNav(
  blueprintId: string,
  pathname: string,
): { name: string | null; nav: SidebarNav | null } {
  const { blueprint, loading } = useBlueprint(
    canonicalBlueprintLinkId(blueprintId),
    { poll: false },
  );
  // An id the caller can't see gets no nav — the layout renders its not-found
  // state, and a sidebar of dead links would contradict it. While the read
  // loads, draw a skeleton title matching the header frame instead of the raw
  // exs- id (w3/139).
  const showNav = loading || blueprint !== null;
  const name = blueprint?.name ?? (loading ? null : blueprintId);

  return {
    name,
    nav: showNav
      ? {
          groups: [...BLUEPRINT_NAV_GROUPS],
          linkParams: { blueprintId },
          isItemActive: (to) =>
            isBlueprintNavItemActive(pathname, blueprintId, to),
        }
      : null,
  };
}

/**
 * Render parity (w3/m677): a Blueprint's pages swap the workspace nav for a
 * resource sidebar, as a database's and a Key Value instance's do: the
 * Blueprints back link, the name, then Resources, Syncs and Settings (the
 * list lives in features/blueprints/components/blueprint-nav.tsx).
 */
export function BlueprintSidebar({ blueprintId }: { blueprintId: string }) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { name, nav } = useBlueprintNav(blueprintId, pathname);
  return (
    <ResourceSidebar name={name} back={BACK_TO_BLUEPRINTS}>
      {nav ? <SidebarNavGroups {...nav} /> : null}
    </ResourceSidebar>
  );
}

/** The top bar's last crumb on a Blueprint's pages. */
export function BlueprintPageCrumb({ id }: PageCrumbProps) {
  return <NavPageCrumb nav={useBlueprintNav(id, useShownPathname()).nav} />;
}
