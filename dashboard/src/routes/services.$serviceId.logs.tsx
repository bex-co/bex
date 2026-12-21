import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { NonStaticRoute } from "@/features/services/components/non-static-route";
import { ServiceLogsTab } from "@/features/services/components/service-logs-page";
import { parseLogSearch } from "@/features/logs/lib/log-search";
import { useCachedServiceType } from "@/features/services/hooks/use-cached-service-type";
import { servesRequestLogs } from "@/features/services/lib/service-type";
import {
  ServiceLogsBodySkeleton,
  ServiceLogsSkeleton,
} from "@/common/components/route-skeletons";

export const Route = createFileRoute("/services/$serviceId/logs")({
  head: serviceTabHead("services.navLogs", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceLogsPending,
  validateSearch: parseLogSearch,
  // NOTE: no `search.middlewares` alias-strip here, deliberately — a
  // middleware rewrites the URL during hydration for alias-carrying deep
  // links, which re-enters TanStack Start's full-document reload path
  // (observed live, w7/m42). The aliases instead leave the URL on the first
  // interaction, via `write`'s CLEARED_LOG_SEARCH spread in ServiceLogsTab.
});

// The frames take the bar's shape from the service's type: a private
// service, worker, cron job or static site has no type dropdown (w3/122,
// w4/828). The route's frame reads the service the parent loaded, the tab's
// own hold the cache.
function ServiceLogsPending() {
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  const type = parent?.state === "ready" ? parent.resource.type : null;
  return (
    <ServiceLogsSkeleton
      servesRequests={type == null || servesRequestLogs(type)}
    />
  );
}

function ServiceLogsLoading({ serviceId }: { serviceId: string }) {
  const type = useCachedServiceType(serviceId);
  return (
    <ServiceLogsBodySkeleton
      servesRequests={type == null || servesRequestLogs(type)}
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    // holdWhileLoading: the viewer fires its history query + SSE tail on
    // mount — don't spend them before the type decides whether request logs
    // are offered, or whether a static site belongs on its own Logs (w4/828).
    // A log-shaped skeleton holds the space so the tab never flashes blank
    // (w9/m63 t003).
    <NonStaticRoute
      serviceId={serviceId}
      holdWhileLoading
      loadingFallback={<ServiceLogsLoading serviceId={serviceId} />}
    >
      <ServiceLogsTab
        serviceId={serviceId}
        search={search}
        navigate={(next) =>
          // Functional form, deliberately: its return value is committed
          // verbatim, so the explicit undefineds actually clear; a plain
          // search object treats undefined keys as "no opinion" and the raw
          // params survive (both observed live, w7/m42).
          void navigate({ search: () => next, replace: true })
        }
      />
    </NonStaticRoute>
  );
}
