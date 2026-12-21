import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceRedirectsPage } from "@/features/services/components/service-redirects-page";
import { StaticEdgeRulesSkeleton } from "@/common/components/route-skeletons";

/** Static-site Redirects/Rewrites tab — shared page under the /static base (w5/m57). */
export const Route = createFileRoute("/static/$serviceId/redirects")({
  head: serviceTabHead("services.navRedirects", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticEdgeRulesSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceRedirectsPage serviceId={serviceId} />;
}
