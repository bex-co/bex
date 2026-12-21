import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceLogsTab } from "@/features/services/components/service-logs-page";
import { parseLogSearch } from "@/features/logs/lib/log-search";
import { ServiceLogsSkeleton } from "@/common/components/route-skeletons";

/**
 * A static site's Logs (w4/828). Render's service route tree serves `logs`
 * (its ServerLogs) for every type, a static site at `/static/<id>/logs`, and
 * its explorer gives a static site its application logs alone, with no type
 * dropdown. Render's sidebar lists no Logs for a static site and neither does
 * bex's: its Metrics' Open in logs opens it. The shared page under the
 * /static base (w5/m57).
 */
export const Route = createFileRoute("/static/$serviceId/logs")({
  head: serviceTabHead("services.navLogs", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticLogsPending,
  validateSearch: parseLogSearch,
});

function StaticLogsPending() {
  return <ServiceLogsSkeleton servesRequests={false} />;
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <ServiceLogsTab
      serviceId={serviceId}
      search={search}
      navigate={(next) => void navigate({ search: () => next, replace: true })}
    />
  );
}
