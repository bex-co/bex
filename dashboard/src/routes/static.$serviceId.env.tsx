import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceEnvPage } from "@/features/services/components/service-env-page";
import { ServiceEnvironmentSkeleton } from "@/features/services/components/service-environment-skeleton";

/** Static-site Environment tab — the shared page under the /static base (w5/m57). */
export const Route = createFileRoute("/static/$serviceId/env")({
  head: serviceTabHead("services.navEnvironment", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceEnvironmentSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceEnvPage key={serviceId} serviceId={serviceId} />;
}
