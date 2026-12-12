import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { NonStaticRoute } from "@/features/services/components/non-static-route";
import { ServiceJobsPage } from "@/features/services/components/service-jobs-page";
import { ServiceJobsSkeleton } from "@/common/components/route-skeletons";

/**
 * A service's One-Off Jobs (w6/m999), Render's `/{web|pserv|worker|cron}/<id>/jobs`.
 * A static site has no jobs: Render's sidebar omits the entry and its URL lands
 * on the site's root, which is where `/static/<id>/jobs` goes from here.
 */
export const Route = createFileRoute("/services/$serviceId/jobs")({
  head: serviceTabHead("services.navJobs", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceJobsSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return (
    <NonStaticRoute serviceId={serviceId}>
      <ServiceJobsPage key={serviceId} serviceId={serviceId} />
    </NonStaticRoute>
  );
}
