import { createElement, lazy, type ComponentType } from "react";
import { createPreloadable } from "@/common/lib/preloadable";
import { isNavItemActive } from "./nav-active";
import { isEnvironmentCreatePath } from "@/features/environments/lib/environment-create-paths";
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

export interface ContextualRailParams {
  projectId?: string;
  serviceId?: string;
  databaseId?: string;
  keyValueId?: string;
  blueprintId?: string;
  sandboxGroupId?: string;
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
 * Resolves the contextual rail chunk for the matched route before hydration or
 * navigation commits, so the rail renders synchronously with no blank frame
 * (w3/170).
 */
export function preloadContextualRail(
  pathname: string,
  params: ContextualRailParams,
): Promise<void> {
  const kind = contextualRailKind(pathname, params);
  if (kind) return CONTEXTUAL_RAILS[kind].preload();
  if (isNavItemActive(pathname, "/agents"))
    return AGENT_SESSIONS_RAIL.preload();
  return Promise.resolve();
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
