import { createElement, lazy, type ComponentType } from "react";
import { createPreloadable } from "@/common/lib/preloadable";
import { isNavItemActive } from "./nav-active";
import { isEnvironmentCreatePath } from "@/features/environments/lib/environment-create-paths";
import type { PageCrumbProps } from "./page-crumb";
import type { ResourceSidebarBack } from "./resource-sidebar";

// Render's back link from a Blueprint goes to the Blueprints list.
export const BACK_TO_BLUEPRINTS: ResourceSidebarBack = {
  to: "/blueprints",
  labelKey: "common.navBlueprints",
};

export type ContextualRailKind =
  | "project"
  | "service"
  | "database"
  | "keyValue"
  | "blueprint"
  | "sandboxGroup";

/** What has its open page at the end of the trail: the resources with a rail,
 *  and what has its pages as tabs. */
export type PageCrumbKind =
  ContextualRailKind | "webhook" | "buildSource" | "organization";

export interface ContextualRailParams {
  projectId?: string;
  serviceId?: string;
  databaseId?: string;
  keyValueId?: string;
  blueprintId?: string;
  sandboxGroupId?: string;
  webhookId?: string;
  buildSourceId?: string;
  orgId?: string;
}

export interface PreloadableRail<P extends object> {
  Component: ComponentType<P>;
  preload: () => Promise<void>;
}

/**
 * Wraps a dynamically imported rail so it stays out of the entry chunk, while
 * rendering synchronously once `preload()` has resolved. Plain `React.lazy()`
 * keeps `_status = Uninitialized` until its first render even when the module
 * is already cached, which throws a pending Promise on hydration and replaces
 * the server-rendered sidebar with `<Suspense>`'s fallback for a frame
 * (w3/170).
 */
export function createPreloadableRail<P extends object>(
  load: () => Promise<ComponentType<P>>,
): PreloadableRail<P> {
  const rail = createPreloadable(load);
  const Lazy = lazy(async () => ({ default: await rail.preload() }));

  function PreloadableRailComponent(props: P) {
    return createElement(rail.read() ?? Lazy, props);
  }

  return {
    Component: PreloadableRailComponent,
    preload: async () => {
      await rail.preload();
    },
  };
}

// The sessions list augments the global nav, so it has no replacement kind.
export const AGENT_SESSIONS_RAIL = createPreloadableRail(() =>
  import("./agent-sessions-nav-section").then((m) => m.AgentSessionsNavSection),
);

// Contextual rails are route-scoped; keep them out of the always-mounted chrome
// chunk until the matching pathname/param is active (vercel bundle-dynamic /
// bundle-conditional).
export const CONTEXTUAL_RAILS: {
  readonly project: PreloadableRail<{ projectId: string }>;
  readonly service: PreloadableRail<{ serviceId: string }>;
  readonly database: PreloadableRail<{ databaseId: string }>;
  readonly keyValue: PreloadableRail<{ keyValueId: string }>;
  readonly blueprint: PreloadableRail<{ blueprintId: string }>;
  readonly sandboxGroup: PreloadableRail<{ sandboxGroupId: string }>;
} = {
  project: createPreloadableRail<{ projectId: string }>(() =>
    import("./project-sidebar").then((m) => m.ProjectSidebar),
  ),
  service: createPreloadableRail<{ serviceId: string }>(() =>
    import("./service-sidebar").then((m) => m.ServiceSidebar),
  ),
  database: createPreloadableRail<{ databaseId: string }>(() =>
    import("./database-sidebar").then((m) => m.DatabaseSidebar),
  ),
  keyValue: createPreloadableRail<{ keyValueId: string }>(() =>
    import("./key-value-sidebar").then((m) => m.KeyValueSidebar),
  ),
  blueprint: createPreloadableRail<{ blueprintId: string }>(() =>
    import("./blueprint-sidebar").then((m) => m.BlueprintSidebar),
  ),
  sandboxGroup: createPreloadableRail<{ sandboxGroupId: string }>(() =>
    import("./sandbox-group-sidebar").then((m) => m.SandboxGroupSidebar),
  ),
};

/**
 * The top bar's last crumb, the open page of a resource with a menu of its
 * pages (w3-routine/346). It sits in the chunk of the rail that draws the
 * same list, and out of the entry chunk as that is.
 */
export const PAGE_CRUMBS: Readonly<
  Record<PageCrumbKind, PreloadableRail<PageCrumbProps>>
> = {
  project: createPreloadableRail(() =>
    import("./project-sidebar").then((m) => m.ProjectPageCrumb),
  ),
  service: createPreloadableRail(() =>
    import("./service-sidebar").then((m) => m.ServicePageCrumb),
  ),
  database: createPreloadableRail(() =>
    import("./database-sidebar").then((m) => m.DatabasePageCrumb),
  ),
  keyValue: createPreloadableRail(() =>
    import("./key-value-sidebar").then((m) => m.KeyValuePageCrumb),
  ),
  blueprint: createPreloadableRail(() =>
    import("./blueprint-sidebar").then((m) => m.BlueprintPageCrumb),
  ),
  sandboxGroup: createPreloadableRail(() =>
    import("./sandbox-group-sidebar").then((m) => m.SandboxGroupPageCrumb),
  ),
  webhook: createPreloadableRail(() =>
    import("./tabbed-page-crumbs").then((m) => m.WebhookPageCrumb),
  ),
  buildSource: createPreloadableRail(() =>
    import("./tabbed-page-crumbs").then((m) => m.BuildSourcePageCrumb),
  ),
  organization: createPreloadableRail(() =>
    import("./tabbed-page-crumbs").then((m) => m.OrganizationPageCrumb),
  ),
};

/**
 * Which contextual rail replaces the global workspace nav for this pathname and
 * route params, or `null` when the workspace nav stays mounted. Shared by
 * `DashboardSidebar` and the preloader so the two cannot disagree.
 */
export function contextualRailKind(
  pathname: string,
  params: ContextualRailParams,
): ContextualRailKind | null {
  // An environment's create pages keep the create pages' own sidebar, as
  // `/web/new` does (w1/m684).
  if (params.projectId && !isEnvironmentCreatePath(pathname)) return "project";
  if (params.serviceId) return "service";
  if (params.databaseId) return "database";
  if (params.keyValueId) return "keyValue";
  if (params.blueprintId) return "blueprint";
  if (params.sandboxGroupId) return "sandboxGroup";
  return null;
}

/**
 * Resolves the contextual rail and page crumb chunk for the matched route
 * before hydration or navigation commits, so both render synchronously with no
 * blank frame (w3/170).
 */
export async function preloadContextualRail(
  pathname: string,
  params: ContextualRailParams,
): Promise<void> {
  const kind = contextualRailKind(pathname, params);
  if (kind) {
    await Promise.all([
      CONTEXTUAL_RAILS[kind].preload(),
      PAGE_CRUMBS[kind].preload(),
    ]);
    return;
  }
  if (params.webhookId) return PAGE_CRUMBS.webhook.preload();
  if (params.buildSourceId) return PAGE_CRUMBS.buildSource.preload();
  // An organization's New Workspace page, elsewhere, has no such crumb.
  if (params.orgId && isNavItemActive(pathname, "/org"))
    return PAGE_CRUMBS.organization.preload();
  if (isNavItemActive(pathname, "/agents"))
    return AGENT_SESSIONS_RAIL.preload();
}

export function preloadContextualRailForMatches(
  pathname: string,
  matches: ReadonlyArray<{ params?: unknown }>,
): Promise<void> {
  const params: ContextualRailParams = {};
  for (const match of matches) {
    if (match.params && typeof match.params === "object") {
      Object.assign(params, match.params);
    }
  }
  return preloadContextualRail(pathname, params);
}
