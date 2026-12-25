import { useCallback } from "react";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import {
  mergeServiceMetricsSearch,
  parseServiceMetricsSearch,
  type ServiceMetricsSearch,
} from "@/features/metrics/lib/metrics-search";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";
import { rawRunsInstances } from "@/features/services/lib/status";
import { ServiceMetricsSkeleton } from "@/features/services/components/service-metrics-skeleton";
import { ServiceMetricsPage } from "@/features/services/components/service-metrics-page";

export const Route = createFileRoute("/services/$serviceId/metrics")({
  head: serviceTabHead("services.navMetrics", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceMetricsPending,
  // Persists the time range (`range`, `rangeStart`/`rangeEnd` — w6/065) plus
  // Render's short Metrics keys (`i`, `u`, `a`, `r`, `l`, `s`, `h`, `p`, and
  // inbound `t` — w3/m707, w3/161), picked event types (`et` — w37/020) and
  // selected `event` (w37/006) so deep links and reloads open the same state.
  validateSearch: parseServiceMetricsSearch,
});

// The frame takes the page's shape from the service the parent loaded, and
// has no instance filter while it is suspended or asleep (w3/124).
function ServiceMetricsPending() {
  const { serviceId } = Route.useParams();
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  const service = parent?.state === "ready" ? parent.resource : null;
  return (
    <ServiceMetricsSkeleton
      service={service}
      serviceId={serviceId}
      runsInstances={rawRunsInstances(service) ?? true}
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const viewerEmail = useViewerEmail();
  const onSearchChange = useCallback(
    (patch: Partial<ServiceMetricsSearch>) => {
      // Functional form, deliberately: its return is committed verbatim, so
      // explicit undefineds actually clear stale custom bounds and cleared
      // filter keys (w7/m42, w3/161).
      void navigate({
        search: (prev) => mergeServiceMetricsSearch(prev, patch),
        replace: true,
      });
    },
    [navigate],
  );
  return (
    <ServiceMetricsPage
      serviceId={serviceId}
      viewerEmail={viewerEmail}
      search={search}
      onSearchChange={onSearchChange}
    />
  );
}
