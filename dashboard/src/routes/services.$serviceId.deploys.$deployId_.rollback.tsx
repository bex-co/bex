import { createFileRoute } from "@tanstack/react-router";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import { routeJoinHint } from "@/common/lib/resource-read-state";
import { DeployDetailPage } from "@/features/deploys/components/deploy-detail-page";
import { deployPageHead } from "@/features/deploys/lib/deploy-page-head";
import { DeployRollbackSkeleton } from "@/common/components/route-skeletons";
import { prefetchRollbackPage } from "@/features/deploys/lib/deploy-page-prefetch";
import { redirectCronRollback } from "@/features/services/lib/service-root-redirect";

/**
 * A deploy's Confirm Rollback page (w1/m646): Render's
 * `/<type>/srv-…/deploys/dep-…/rollback`, the deploy page with the
 * configuration the rollback changes in place of its log
 * (docs/render-artifacts/rollback-comparison.md). Un-nested from the deploy
 * route, so it renders into the `services.$serviceId` layout itself.
 */
export const Route = createFileRoute(
  "/services/$serviceId/deploys/$deployId_/rollback",
)({
  // A cron job has no Confirm Rollback page (w1/157).
  beforeLoad: ({ context, params }) =>
    redirectCronRollback(context.client, params.serviceId, params.deployId),
  component: RouteComponent,
  pendingComponent: DeployRollbackSkeleton,
  // The page mounts with the deploy, its Notices (w1/m659) and the rollback
  // comparison (w1/m660) read, plus its loader state for SSR (w3/171).
  loader: ({ context, params, cause }) =>
    prefetchRollbackPage(
      context.client,
      params.serviceId,
      params.deployId,
      cause,
    ),
  head: deployPageHead("/services/$serviceId"),
});

function RouteComponent() {
  const { serviceId, deployId } = Route.useParams();
  const loaderData = Route.useLoaderData();
  useLoaderErrorRetry(loaderData, deployId);
  return (
    <DeployDetailPage
      serviceId={serviceId}
      deployId={deployId}
      rollback
      routeState={loaderData?.state}
      routeJoinHintWorkspaceId={routeJoinHint(loaderData)}
    />
  );
}
