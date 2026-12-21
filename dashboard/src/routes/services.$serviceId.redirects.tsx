import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceRedirectsPage } from "@/features/services/components/service-redirects-page";
import { StaticEdgeRulesSkeleton } from "@/common/components/route-skeletons";

export const Route = createFileRoute("/services/$serviceId/redirects")({
  head: serviceTabHead("services.navRedirects", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticEdgeRulesSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceRedirectsPage serviceId={serviceId} />;
}
