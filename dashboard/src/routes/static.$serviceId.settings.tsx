import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { ServiceSettingsPage } from "@/features/services/components/service-settings-page";
import { ServiceSettingsSkeleton } from "@/common/components/route-skeletons";
import { toServiceView } from "@/features/services/lib/status";
import { prefetchServiceSettings } from "@/features/services/lib/service-settings-prefetch";

/** Static-site Settings tab — the shared page under the /static base (w5/m57). */
export const Route = createFileRoute("/static/$serviceId/settings")({
  head: serviceTabHead("services.navSettings", "/static/$serviceId"),
  // The page and its frame know which sections are Render's no-permission card.
  loader: ({ context, params }) =>
    prefetchServiceSettings(context.client, params.serviceId),
  component: RouteComponent,
  pendingComponent: StaticSettingsPending,
});

function StaticSettingsPending() {
  const parent = getRouteApi("/static/$serviceId").useLoaderData();
  return (
    <ServiceSettingsSkeleton
      service={
        parent?.state === "ready" ? toServiceView(parent.resource) : undefined
      }
      staticSite
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceSettingsPage serviceId={serviceId} />;
}
