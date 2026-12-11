import { createFileRoute } from "@tanstack/react-router";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import { routeJoinHint } from "@/common/lib/resource-read-state";
import { DeployDetailPage } from "@/features/deploys/components/deploy-detail-page";
import { deployPageHead } from "@/features/deploys/lib/deploy-page-head";
import { parseLogRange, type LogRange } from "@/features/deploys/lib/log-range";
import { DeployDetailSkeleton } from "@/common/components/route-skeletons";
import { prefetchDeployPage } from "@/features/deploys/lib/deploy-page-prefetch";

/**
 * Static-site per-deploy page under the /static base (w5/m57) — the twin of
 * `services.$serviceId.deploys.$deployId`, reached from a static site's
 * Deploys and Events. Same `?r=<range>` log-window param.
 */
export const Route = createFileRoute("/static/$serviceId/deploys/$deployId")({
  component: RouteComponent,
  pendingComponent: DeployDetailSkeleton,
  // The page mounts with the deploy and its Notices read (w1/m659), and with
  // the loader's state so a dead deploy draws its not-found page on SSR (w3/171).
  loader: ({ context, params }) =>
    prefetchDeployPage(context.client, params.serviceId, params.deployId),
  head: deployPageHead("/static/$serviceId"),
  validateSearch: (search: Record<string, unknown>): { r?: LogRange } => ({
    r: parseLogRange(search.r),
  }),
});

function RouteComponent() {
  const { serviceId, deployId } = Route.useParams();
  const { r } = Route.useSearch();
  const loaderData = Route.useLoaderData();
  const navigate = Route.useNavigate();
  useLoaderErrorRetry(loaderData, deployId);
  return (
    <DeployDetailPage
      serviceId={serviceId}
      deployId={deployId}
      range={r}
      routeState={loaderData?.state}
      routeJoinHintWorkspaceId={routeJoinHint(loaderData)}
      onRangeChange={(range) =>
        void navigate({ search: range ? { r: range } : {}, replace: true })
      }
    />
  );
}
