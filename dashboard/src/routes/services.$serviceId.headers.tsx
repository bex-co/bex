import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceHeadersPage } from "@/features/services/components/service-headers-page";
import { StaticEdgeRulesSkeleton } from "@/common/components/route-skeletons";

export const Route = createFileRoute("/services/$serviceId/headers")({
  head: serviceTabHead("services.navHeaders", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticEdgeRulesSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceHeadersPage serviceId={serviceId} />;
}
