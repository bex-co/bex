import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceDiskTab } from "@/features/services/components/service-disk-tab";
import { ServiceDiskSkeleton } from "@/common/components/route-skeletons";

/**
 * A static site's Disk (w4/840). Render's service route tree draws its Disk
 * page at `/static/<id>/disks` for every type, with no static-site check; its
 * sidebar links none for a static site, and neither does bex's. bex-api gives
 * a static site no disk, so the shared page explains why over a disabled Add
 * Disk, as it does a cron job's, and reads no snapshots, as Render's does not
 * for a static site. Render's `disks` lands here (`serviceSubpathLanding`).
 */
export const Route = createFileRoute("/static/$serviceId/disk")({
  head: serviceTabHead("services.navDisk", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticDiskPending,
});

function StaticDiskPending() {
  return <ServiceDiskSkeleton />;
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceDiskTab serviceId={serviceId} />;
}
