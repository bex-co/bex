import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { useCallback } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceMetricsPage } from "@/features/services/components/service-metrics-page";
import {
  mergeServiceMetricsSearch,
  parseServiceMetricsSearch,
  type ServiceMetricsSearch,
} from "@/features/metrics/lib/metrics-search";
import { ServiceMetricsSkeleton } from "@/features/services/components/service-metrics-skeleton";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";

/** Static-site Metrics tab — the shared page under the /static base (w5/m57). */
export const Route = createFileRoute("/static/$serviceId/metrics")({
  head: serviceTabHead("services.navMetrics", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticMetricsPending,
  // Same URL-persisted range + Render filter keys as services.$serviceId.metrics (w6/065, w3/161).
  validateSearch: parseServiceMetricsSearch,
});

function StaticMetricsPending() {
  return <ServiceMetricsSkeleton service={{ type: "static_site" }} />;
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const viewerEmail = useViewerEmail();
  const onSearchChange = useCallback(
    (patch: Partial<ServiceMetricsSearch>) => {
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
