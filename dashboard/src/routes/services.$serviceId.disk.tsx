import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";

import { DiskSection } from "@/features/services/components/disk-section";
import { NonStaticRoute } from "@/features/services/components/non-static-route";
import { useServer } from "@/features/services/hooks/use-server";
import { ServiceDiskSkeleton } from "@/common/components/route-skeletons";
import { opensDiskUpgradeDialog } from "@/features/services/lib/disk";
import {
  RECENT_METRICS_RANGE_PRESET,
  parseRangeSearch,
  rangeFromSearch,
  rangeToSearch,
  type RangeSearch,
} from "@/features/metrics/lib/range";

export const Route = createFileRoute("/services/$serviceId/disk")({
  head: serviceTabHead("services.navDisk", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceDiskPending,
  // The disk chart's time range persists to the URL in the service Metrics
  // tab's shape (`range`, `rangeStart`/`rangeEnd` — w6/065, w4/703), so a
  // picked window survives a reload and can be linked.
  validateSearch: parseRangeSearch,
});

// The frame draws what the page will for the service the parent loaded: the
// disk card, or on Free the description alone under the upgrade dialog
// (w1/m693).
function ServiceDiskPending() {
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  return (
    <ServiceDiskSkeleton
      upgrade={
        parent?.state === "ready" && opensDiskUpgradeDialog(parent.resource)
      }
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <NonStaticRoute serviceId={serviceId}>
      <ServiceDiskTab
        serviceId={serviceId}
        search={search}
        navigate={(next) =>
          // Functional form: committed verbatim, so rangeToSearch's explicit
          // undefineds clear stale custom bounds (w7/m42).
          void navigate({ search: () => next, replace: true })
        }
      />
    </NonStaticRoute>
  );
}

/**
 * The Disk tab bound to its URL's chart range: a service's under `/services`
 * and a static site's under `/static` (w4/840), where DiskSection explains
 * that its type has no disk. `navigate` commits `next` as the URL's query.
 */
export function ServiceDiskTab({
  serviceId,
  search,
  navigate,
}: {
  serviceId: string;
  search: RangeSearch;
  navigate: (next: RangeSearch) => void;
}) {
  const { service, autoscaling } = useServer(serviceId);
  return (
    // No padding of its own: the detail layout's tab column already pads,
    // and a second inset made Disk the one tab narrower than its siblings.
    <DiskSection
      serviceId={serviceId}
      plan={service?.plan ?? null}
      runningPlan={service?.runningPlan ?? null}
      serviceType={service?.type ?? null}
      numInstances={service?.replicas ?? 1}
      autoscalingEnabled={autoscaling?.enabled ?? false}
      range={rangeFromSearch(search, RECENT_METRICS_RANGE_PRESET)}
      onRangeChange={(range) => navigate(rangeToSearch(range))}
    />
  );
}
