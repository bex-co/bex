import { lazy, Suspense, useCallback, useMemo } from "react";
import { useParams, useRouterState } from "@tanstack/react-router";
import {
  Sidebar,
  SidebarContent,
  SidebarHeader,
} from "@/common/components/ui/sidebar.tsx";
import { useAgentsFeatureEnabled } from "@/config/use-growthbook";
import { isCatchAllRouteMatch, isNavItemActive } from "./nav-active";
import { SidebarBrand } from "./sidebar-brand";
import { SidebarNavGroups } from "./sidebar-nav-groups";
import { NAV_GROUPS, visibleNavGroups } from "./dashboard-nav";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useRouterNavAvailable } from "./use-router-nav-available";
import { ResourceSidebar } from "./resource-sidebar";
import {
  BACK_TO_BLUEPRINTS,
  CONTEXTUAL_RAILS,
  contextualRailKind,
  type ContextualRailKind,
} from "./contextual-rails";

// Contextual rails are route-scoped; keep them out of the always-mounted chrome
// chunk until the matching pathname/param is active (vercel bundle-dynamic /
// bundle-conditional).
const AgentSessionsNavSection = lazy(() =>
  import("./agent-sessions-nav-section").then((m) => ({
    default: m.AgentSessionsNavSection,
  })),
);
const ProjectSidebar = CONTEXTUAL_RAILS.project.Component;
const ServiceSidebar = CONTEXTUAL_RAILS.service.Component;
const DatabaseSidebar = CONTEXTUAL_RAILS.database.Component;
const KeyValueSidebar = CONTEXTUAL_RAILS.keyValue.Component;
const BlueprintSidebar = CONTEXTUAL_RAILS.blueprint.Component;
const SandboxGroupSidebar = CONTEXTUAL_RAILS.sandboxGroup.Component;

export function DashboardSidebar() {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const onCatchAll = useRouterState({
    select: (s) => isCatchAllRouteMatch(s.matches),
  });
  // routes/$.tsx renders HomePage (Overview) while keeping the URL intact
  // (w3/146); normalize to "/" so unrouted subpaths under section prefixes
  // highlight Projects and do not mount section chrome (w3-routine/218).
  const navPathname = onCatchAll ? "/" : pathname;
  const params = useParams({
    strict: false,
  });
  const agentsEnabled = useAgentsFeatureEnabled();
  const isItemActive = useCallback(
    (to: string) => isNavItemActive(navPathname, to),
    [navPathname],
  );

  const rail = contextualRailKind(navPathname, params);
  if (rail === "project" && params.projectId) {
    return (
      <Suspense fallback={<ContextualSidebarFallback kind={rail} />}>
        <ProjectSidebar projectId={params.projectId} />
      </Suspense>
    );
  }
  if (rail === "service" && params.serviceId) {
    return (
      <Suspense fallback={<ContextualSidebarFallback kind={rail} />}>
        <ServiceSidebar serviceId={params.serviceId} />
      </Suspense>
    );
  }
  if (rail === "database" && params.databaseId) {
    return (
      <Suspense fallback={<ContextualSidebarFallback kind={rail} />}>
        <DatabaseSidebar databaseId={params.databaseId} />
      </Suspense>
    );
  }
  if (rail === "keyValue" && params.keyValueId) {
    return (
      <Suspense fallback={<ContextualSidebarFallback kind={rail} />}>
        <KeyValueSidebar keyValueId={params.keyValueId} />
      </Suspense>
    );
  }
  if (rail === "blueprint" && params.blueprintId) {
    return (
      <Suspense fallback={<ContextualSidebarFallback kind={rail} />}>
        <BlueprintSidebar blueprintId={params.blueprintId} />
      </Suspense>
    );
  }
  if (rail === "sandboxGroup" && params.sandboxGroupId) {
    return (
      <Suspense fallback={<ContextualSidebarFallback kind={rail} />}>
        <SandboxGroupSidebar sandboxGroupId={params.sandboxGroupId} />
      </Suspense>
    );
  }

  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarBrand />
      </SidebarHeader>
      <SidebarContent className="gap-0">
        <TopLevelNavGroups
          agentsEnabled={agentsEnabled}
          isItemActive={isItemActive}
        />
        {/* The contextual list slot (w5/m64). Unlike ProjectSidebar,
            ServiceSidebar, DatabaseSidebar, KeyValueSidebar and
            BlueprintSidebar above — which
            REPLACE the rail for a deep hierarchy and offer a back link — an
            agents-context section AUGMENTS the nav, Devin's own shape: global
            nav on top, the section's working set beneath. Section-scoped on purpose: sessions never follow you onto
            Projects/Services/Settings. See ADR047 D9. */}
        {agentsEnabled && isNavItemActive(navPathname, "/agents") ? (
          <Suspense fallback={null}>
            <AgentSessionsNavSection />
          </Suspense>
        ) : null}
      </SidebarContent>
    </Sidebar>
  );
}

/**
 * Fallback while a contextual rail chunk is still loading (e.g. a direct mount
 * outside the router's preload/hydration path, or a retry after a chunk error):
 * keeps the resource rail's back link and title slot instead of an empty rail
 * (w3/170).
 */
function ContextualSidebarFallback({ kind }: { kind: ContextualRailKind }) {
  return (
    <ResourceSidebar
      name={null}
      back={kind === "blueprint" ? BACK_TO_BLUEPRINTS : undefined}
    >
      {null}
    </ResourceSidebar>
  );
}

/**
 * The top-level destinations. It sits below the project and service rails so
 * only the rail that shows them asks whether the workspace is offered Router.
 */
function TopLevelNavGroups({
  agentsEnabled,
  isItemActive,
}: {
  agentsEnabled: boolean;
  isItemActive: (to: string) => boolean;
}) {
  const routerAvailable = useRouterNavAvailable();
  const billingDenied = useCapabilities().denied("can_view_billing");
  const groups = useMemo(
    () =>
      visibleNavGroups(NAV_GROUPS, {
        agentsEnabled,
        routerAvailable,
        billingDenied,
      }),
    [agentsEnabled, routerAvailable, billingDenied],
  );
  return <SidebarNavGroups groups={groups} isItemActive={isItemActive} />;
}
