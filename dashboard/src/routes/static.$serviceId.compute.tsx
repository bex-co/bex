import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { ServiceComputePage } from "@/features/services/components/service-compute-page";
import { ServiceComputeSkeleton } from "@/common/components/route-skeletons";

/**
 * A static site's Compute page (w4/840). Render's service route tree draws
 * its Compute page at `/static/<id>/compute` for every type, with no
 * static-site check, and `scaling` replaces itself with it; its sidebar
 * links none for a static site, and neither does bex's. bex-api gives a
 * static site no plan and no instances, so the shared page draws its Compute
 * section saying so, with no Edit and no scaling cards.
 */
export const Route = createFileRoute("/static/$serviceId/compute")({
  head: serviceTabHead("services.navCompute", "/static/$serviceId"),
  component: RouteComponent,
  pendingComponent: StaticComputePending,
});

function StaticComputePending() {
  return <ServiceComputeSkeleton serviceType="static_site" />;
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceComputePage serviceId={serviceId} />;
}
