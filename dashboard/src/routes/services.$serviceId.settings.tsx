import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { toServiceView } from "@/features/services/lib/status";
import { ServiceSettingsSkeleton } from "@/common/components/route-skeletons";
import { ServiceSettingsPage } from "@/features/services/components/service-settings-page";
import { prefetchServiceSettings } from "@/features/services/lib/service-settings-prefetch";

export const Route = createFileRoute("/services/$serviceId/settings")({
  head: serviceTabHead("services.navSettings", "/services/$serviceId"),
  // The page and its frame know which sections are Render's no-permission card.
  loader: ({ context, params }) =>
    prefetchServiceSettings(context.client, params.serviceId),
  component: RouteComponent,
  pendingComponent: ServiceSettingsPending,
});

function ServiceSettingsPending() {
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  return (
    <ServiceSettingsSkeleton
      service={
        parent?.state === "ready" ? toServiceView(parent.resource) : undefined
      }
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceSettingsPage serviceId={serviceId} />;
}
