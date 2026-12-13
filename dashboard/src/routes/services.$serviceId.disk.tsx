import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";

import { DiskSection } from "@/features/services/components/disk-section";
import { NonStaticRoute } from "@/features/services/components/non-static-route";
import { useServer } from "@/features/services/hooks/use-server";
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

/**
 * The Disk tab: a service's under `/services` and a static site's under
 * `/static` (w4/840), where DiskSection explains that its type has no disk.
 */
export function ServiceDiskTab({ serviceId }: { serviceId: string }) {
  const { service, autoscaling } = useServer(serviceId);
  return (
    // No padding of its own: the detail layout's tab column already pads,
    // and a second inset made Disk the one tab narrower than its siblings.
    <DiskSection
      serviceId={serviceId}
      plan={service?.plan ?? null}
      runningPlan={service?.runningPlan ?? null}
      serviceType={service?.type ?? null}
      numInstances={service?.replicas ?? 1}
      autoscalingEnabled={autoscaling?.enabled ?? false}
    />
  );
}
