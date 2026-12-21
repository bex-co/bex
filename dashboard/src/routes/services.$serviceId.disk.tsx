import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { NonStaticRoute } from "@/features/services/components/non-static-route";
import { ServiceDiskTab } from "@/features/services/components/service-disk-tab";
import { ServiceDiskSkeleton } from "@/common/components/route-skeletons";
import { opensDiskUpgradeDialog } from "@/features/services/lib/disk";

export const Route = createFileRoute("/services/$serviceId/disk")({
  head: serviceTabHead("services.navDisk", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceDiskPending,
});

// The frame draws what the page will for the service the parent loaded: the
// disk card, or on Free the description alone under the upgrade dialog
// (w1/m693).
function ServiceDiskPending() {
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  return (
    <ServiceDiskSkeleton
      upgrade={
        parent?.state === "ready" && opensDiskUpgradeDialog(parent.resource)
      }
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return (
    <NonStaticRoute serviceId={serviceId}>
      <ServiceDiskTab serviceId={serviceId} />
    </NonStaticRoute>
  );
}
