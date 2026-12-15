import { createFileRoute } from "@tanstack/react-router";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import { routeJoinHint } from "@/common/lib/resource-read-state";
import { DeployDetailPage } from "@/features/deploys/components/deploy-detail-page";
import { deployPageHead } from "@/features/deploys/lib/deploy-page-head";
import {
  parseDeployLogSearch,
  deployLogRange,
} from "@/features/deploys/lib/log-range";
import { DeployDetailSkeleton } from "@/common/components/route-skeletons";
import { prefetchDeployPage } from "@/features/deploys/lib/deploy-page-prefetch";

export const Route = createFileRoute("/services/$serviceId/deploys/$deployId")({
  component: RouteComponent,
  pendingComponent: DeployDetailSkeleton,
  // The page mounts with the deploy and its Notices read (w1/m659), and with
  // the loader's state so a dead deploy draws its not-found page on SSR (w3/171).
  loader: ({ context, params }) =>
    prefetchDeployPage(context.client, params.serviceId, params.deployId),
  head: deployPageHead("/services/$serviceId"),
  validateSearch: parseDeployLogSearch,
});

// The per-deploy page (w9/m1): Render's `/web/srv-…/deploys/dep-…` twin.
// Nests under the `services.$serviceId` layout route, so the sidebar's tab nav
// stays in place — only the deploy-specific header + log viewer render into
// the shared `<Outlet/>`. The layout leaves the service header out here, as
// Render does on a deploy's page (w3/106).
function RouteComponent() {
  const { serviceId, deployId } = Route.useParams();
  const search = Route.useSearch();
  const loaderData = Route.useLoaderData();
  const navigate = Route.useNavigate();
  useLoaderErrorRetry(loaderData, deployId);
  return (
    <DeployDetailPage
      serviceId={serviceId}
      deployId={deployId}
      range={deployLogRange(search)}
      routeState={loaderData?.state}
      routeJoinHintWorkspaceId={routeJoinHint(loaderData)}
      onRangeChange={(range) =>
        // `replace` keeps range tweaks out of the back-button history.
        void navigate({ search: range ? { r: range } : {}, replace: true })
      }
    />
  );
}
