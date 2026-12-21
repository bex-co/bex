import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceHeadersPage } from "@/features/services/components/service-headers-page";
import { StaticEdgeRulesSkeleton } from "@/common/components/route-skeletons";

/** Static-site Headers tab — the shared page under the /static base (w5/m57). */
export const Route = createFileRoute("/static/$serviceId/headers")({
  head: serviceTabHead("services.navHeaders", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticEdgeRulesSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceHeadersPage serviceId={serviceId} />;
}
