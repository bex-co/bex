import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceEnvPage } from "@/features/services/components/service-env-page";
import { ServiceEnvironmentSkeleton } from "@/features/services/components/service-environment-skeleton";

export const Route = createFileRoute("/services/$serviceId/env")({
  head: serviceTabHead("services.navEnvironment", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceEnvironmentSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceEnvPage key={serviceId} serviceId={serviceId} />;
}
