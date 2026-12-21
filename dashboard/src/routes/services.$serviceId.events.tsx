import { createFileRoute } from "@tanstack/react-router";
import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { parseEventsSearch } from "@/features/events/service-event-catalog";
import { ServiceEventsPending } from "@/features/services/components/service-events-pending";
import { ServiceEventsPage } from "@/features/services/components/service-events-page";

export const Route = createFileRoute("/services/$serviceId/events")({
  head: serviceTabHead("services.navEvents", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceEventsPending,
  validateSearch: parseEventsSearch,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  const { et } = Route.useSearch();
  return <ServiceEventsPage serviceId={serviceId} eventTypes={et} />;
}
