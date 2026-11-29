import { lazy, Suspense, useCallback, useMemo } from "react";
import { useParams, useRouterState } from "@tanstack/react-router";
import {
  Sidebar,
  SidebarContent,
  SidebarHeader,
} from "@/common/components/ui/sidebar.tsx";
import { useAgentsFeatureEnabled } from "@/config/use-growthbook";
import { isNavItemActive } from "./nav-active";
import { SidebarBrand } from "./sidebar-brand";
import { SidebarNavGroups } from "./sidebar-nav-groups";
import { NAV_GROUPS, visibleNavGroups } from "./dashboard-nav";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useRouterNavAvailable } from "./use-router-nav-available";
import { isEnvironmentCreatePath } from "@/features/environments/lib/environment-create-paths";

// Contextual rails are route-scoped; keep them out of the always-mounted chrome
// chunk until the matching pathname/param is active (vercel bundle-dynamic /
// bundle-conditional).
const AgentSessionsNavSection = lazy(() =>
  import("./agent-sessions-nav-section").then((m) => ({
    default: m.AgentSessionsNavSection,
  })),
);
const ProjectSidebar = lazy(() =>
  import("./project-sidebar").then((m) => ({ default: m.ProjectSidebar })),
);
const ServiceSidebar = lazy(() =>
  import("./service-sidebar").then((m) => ({ default: m.ServiceSidebar })),
);
const DatabaseSidebar = lazy(() =>
  import("./database-sidebar").then((m) => ({ default: m.DatabaseSidebar })),
);
const KeyValueSidebar = lazy(() =>
  import("./key-value-sidebar").then((m) => ({ default: m.KeyValueSidebar })),
);
const BlueprintSidebar = lazy(() =>
  import("./blueprint-sidebar").then((m) => ({ default: m.BlueprintSidebar })),
);
const SandboxGroupSidebar = lazy(() =>
  import("./sandbox-group-sidebar").then((m) => ({
    default: m.SandboxGroupSidebar,
  })),
);

export function DashboardSidebar() {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const {
    projectId,
    serviceId,
    databaseId,
    keyValueId,
    blueprintId,
    sandboxGroupId,
  } = useParams({
    strict: false,
  });
  const agentsEnabled = useAgentsFeatureEnabled();
  const isItemActive = useCallback(
    (to: string) => isNavItemActive(pathname, to),
    [pathname],
  );

  // An environment's create pages keep the create pages' own sidebar, as
  // `/web/new` does (w1/m684).
  if (projectId && !isEnvironmentCreatePath(pathname)) {
    return (
      <Suspense fallback={<SidebarShell />}>
        <ProjectSidebar projectId={projectId} />
      </Suspense>
    );
  }
  if (serviceId) {
    return (
      <Suspense fallback={<SidebarShell />}>
        <ServiceSidebar serviceId={serviceId} />
      </Suspense>
    );
  }
  if (databaseId) {
    return (
      <Suspense fallback={<SidebarShell />}>
        <DatabaseSidebar databaseId={databaseId} />
      </Suspense>
    );
  }
  if (keyValueId) {
    return (
      <Suspense fallback={<SidebarShell />}>
        <KeyValueSidebar keyValueId={keyValueId} />
      </Suspense>
    );
  }
  if (blueprintId) {
    return (
      <Suspense fallback={<SidebarShell />}>
        <BlueprintSidebar blueprintId={blueprintId} />
      </Suspense>
    );
  }
  if (sandboxGroupId) {
    return (
      <Suspense fallback={<SidebarShell />}>
        <SandboxGroupSidebar sandboxGroupId={sandboxGroupId} />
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
        {agentsEnabled && isNavItemActive(pathname, "/agents") ? (
          <Suspense fallback={null}>
            <AgentSessionsNavSection />
          </Suspense>
        ) : null}
      </SidebarContent>
    </Sidebar>
  );
}

/** Minimal chrome while a contextual rail chunk loads. */
function SidebarShell() {
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarBrand />
      </SidebarHeader>
      <SidebarContent className="gap-0" />
    </Sidebar>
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
