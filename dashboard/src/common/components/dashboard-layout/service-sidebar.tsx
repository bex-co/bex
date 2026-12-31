import { useRouterState } from "@tanstack/react-router";
import { shownName } from "@/common/lib/utils/shown-name";
import { serviceNavGroups } from "@/features/services/components/service-nav";
import { deriveServiceType } from "@/features/services/lib/service-type";
import {
  useServiceBase,
  type ServiceBase,
} from "@/features/services/lib/service-base";
import { useServer } from "@/features/services/hooks/use-server";
import {
  useCachedServiceName,
  useCachedServiceShellAccess,
  useCachedServiceType,
  useCachedUpgradeDialog,
} from "@/features/services/hooks/use-cached-service-type";
import {
  opensShellUpgradeDialog,
  opensUpgradeDialog,
} from "@/features/services/lib/free-upgrade";
import { UpgradeBadge } from "@/features/services/components/upgrade-badge";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { isNavItemActive } from "./nav-active";
import { NavPageCrumb, type PageCrumbProps } from "./page-crumb";
import { useShownPathname } from "./resource-page-nav";
import { ResourceSidebar } from "./resource-sidebar";
import { SidebarNavGroups, type SidebarNav } from "./sidebar-nav-groups";

export interface ServiceSidebarProps {
  serviceId: string;
}

/**
 * The service's name and its pages, which the sidebar and the top bar's last
 * crumb draw; no nav for an id the caller cannot see.
 *
 * Reads the service through `useServer(serviceId)` — the same document +
 * variables the detail layout already fetches, so Apollo dedupes this to zero
 * extra requests AND the sidebar's existence signal agrees with the shell's
 * not-found state by construction.
 */
function useServiceNav(
  serviceId: string,
  pathname: string,
): { name: string; nav: SidebarNav | null } {
  // The sidebar and the top bar mount inside the root DashboardLayout, above
  // ServiceDetailLayout's ServiceBaseProvider, so keep a /static/* route on
  // its canonical base instead of bouncing every tab click through /services.
  const contextBase = useServiceBase();
  const base: ServiceBase = pathname.startsWith("/static/")
    ? "/static"
    : contextBase;
  const { service, loading } = useServer(serviceId, { poll: false });
  // An id the caller can't see gets no service nav — the shell renders its
  // not-found state, and a sidebar of dead links would contradict it. While
  // still loading, keep the nav (a legit id must not flash empty→full).
  const showNav = loading || service !== null;
  // While the read loads, the cache the header's frame reads (the workspace's
  // service list, after a click from it) already names and types the
  // service, so the title and the nav are the ready page's from the first
  // frame (w3/119). With nothing cached the nav stays type-less: a static
  // site never flashes Shell or Compute.
  const pending = loading && service === null;
  const cachedName = useCachedServiceName(serviceId);
  const cachedType = useCachedServiceType(serviceId);
  const name = shownName(
    service?.name ?? (pending ? cachedName : null),
    serviceId,
  );
  const type = service?.type ?? (pending ? cachedType : null);
  // A Billing member views no service events, deploys or metrics (w9/m621),
  // and neither a Viewer nor a Billing member views logs (w9/145).
  const { denied } = useCapabilities();
  const activityDenied = denied("can_view_activity");
  const logsDenied = denied("can_view_logs");
  // A Free service's Shell, Disk and One-Off Jobs carry Render's upgrade
  // badge (w1/m693, w6/m999), from the cache while the read loads, as the
  // type does. Shell's follows the plan the instances run, as its tab does
  // (w5/m928); Disk's and One-Off Jobs' the saved plan, as theirs do.
  const cachedUpgrade = useCachedUpgradeDialog(serviceId);
  const cachedShellAccess = useCachedServiceShellAccess(serviceId);
  const savedPlanUpgrade = service
    ? opensUpgradeDialog(service)
    : pending && cachedUpgrade;
  const shellUpgrade = service
    ? opensShellUpgradeDialog(service)
    : pending &&
      cachedShellAccess?.eligible === false &&
      cachedShellAccess.upgrade;
  const badge = <UpgradeBadge serviceId={serviceId} />;

  return {
    name,
    nav: showNav
      ? {
          groups: serviceNavGroups(
            type ? deriveServiceType(type) : null,
            base,
            {
              activityDenied,
              logsDenied,
              upgradeBadges: {
                shell: shellUpgrade ? badge : undefined,
                disk: savedPlanUpgrade ? badge : undefined,
                jobs: savedPlanUpgrade ? badge : undefined,
              },
            },
          ),
          linkParams: { serviceId },
          isItemActive: (to) =>
            isNavItemActive(pathname, to.replace("$serviceId", serviceId)),
        }
      : null,
  };
}

/**
 * Render parity (w1/m45): a service's pages swap the global workspace nav for
 * a resource-scoped sidebar — a back link to the workspace overview, the
 * service name, then the service's own navigation in Render's grouping
 * (top-level items, Monitor, Manage — the item list lives in
 * features/services/components/service-nav.tsx, the single source of truth).
 * Same contextual-sidebar pattern the project pages established
 * (project-sidebar.tsx); the logo + workspace switcher stay pinned on top.
 */
export function ServiceSidebar({ serviceId }: ServiceSidebarProps) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { name, nav } = useServiceNav(serviceId, pathname);
  return (
    <ResourceSidebar name={name}>
      {nav ? <SidebarNavGroups {...nav} /> : null}
    </ResourceSidebar>
  );
}

/** The top bar's last crumb on a service's pages. */
export function ServicePageCrumb({ id }: PageCrumbProps) {
  return <NavPageCrumb nav={useServiceNav(id, useShownPathname()).nav} />;
}
