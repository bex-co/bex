import {
  AutoscalingConfigDocument,
  BuildSourceDocument,
  type DeployQuery,
  DeploysDocument,
  ServerDocument,
} from "@/graphql/definitions";
import { prefetchInParallel } from "@/common/lib/prefetch";
import {
  loadRouteResource,
  titleLoaderFetchPolicy,
  type RouteResource,
} from "@/common/lib/document-head";
import type { RouterContext } from "@/common/types/router-context";
import {
  deriveServiceType,
  supportsScalingType,
} from "@/features/services/lib/service-type";
import {
  inProgressDeploysVariables,
  latestDeployVariables,
  noticeReads,
} from "./deploy-notices";
import { scalingShows } from "./deploy-scaling";

/**
 * Warms a deploy page's reads from its route loader (prefetch.ts, w9/m68): the
 * deploy, then what its Notices read beyond it (w1/m659) — a queued deploy's
 * in-progress blocker, the workspace's Overlapping Deploy Policy, and for a
 * failed deploy of a Build Source's build the build, the Build Source and the
 * service's latest deploy (w3/177) — and,
 * where the header can carry the Scaling fact (w1/m661), the service's
 * autoscaling, with the variables the page's hooks use. Hover intent
 * prefetches them, a direct navigation waits on them, and the page mounts with
 * its Notices drawn and its facts in place: no frame has to guess whether a
 * deploy has any Notices, or whether an autoscaled service counts its
 * instances, and then grow by them.
 *
 * cache-first throughout: a deploy the session already read opens at once,
 * and the page's own cache-and-network reads refresh it on mount. Best effort:
 * a failed read is swallowed, and the page's hooks surface it.
 */
export async function prefetchDeployPage(
  client: RouterContext["client"],
  serviceId: string,
  deployId: string,
): Promise<RouteResource<{ id: string }>> {
  let deploy: NonNullable<DeployQuery["deploy"]> | null = null;
  const [deployResult, server] = await Promise.all([
    loadRouteResource(
      () =>
        import("@/graphql/documents/DeployDocument").then(
          ({ DeployDocument }) =>
            client.query({
              query: DeployDocument,
              variables: { serviceId, deployId },
              fetchPolicy: "cache-first",
              errorPolicy: "all",
            }),
        ),
      (data) => {
        const id = data?.deploy?.id;
        if (!id) return null;
        deploy = data.deploy ?? null;
        return { id };
      },
    ),
    // The service layout's loader reads it too; the Notices read the
    // workspace it belongs to.
    client
      .query({
        query: ServerDocument,
        variables: { id: serviceId },
        fetchPolicy: "cache-first",
        errorPolicy: "all",
      })
      .then(
        (result) => result.data?.server ?? null,
        () => null,
      ),
  ]);
  if (!deploy) return deployResult;
  const readyDeploy: NonNullable<DeployQuery["deploy"]> = deploy;
  const ownerId = server?.ownerId ?? null;
  const buildSourceId = server?.buildSourceId ?? null;
  const reads = noticeReads(readyDeploy, buildSourceId);
  const thunks: Array<() => Promise<unknown>> = [];
  // An autoscaled service's Scaling fact stands on its autoscaling, not on its
  // instance count: read here, the page mounts with the fact in place rather
  // than growing a row of facts when it lands. useDeployScaling reads it
  // cache-first.
  if (
    server &&
    supportsScalingType(deriveServiceType(server.type ?? "")) &&
    scalingShows(readyDeploy.status ?? "", false)
  ) {
    thunks.push(() =>
      client.query({
        query: AutoscalingConfigDocument,
        variables: { id: serviceId },
        fetchPolicy: "cache-first",
        errorPolicy: "all",
      }),
    );
  }
  if (reads.blocker) {
    thunks.push(() =>
      client.query({
        query: DeploysDocument,
        variables: inProgressDeploysVariables(serviceId),
        fetchPolicy: "cache-first",
        errorPolicy: "all",
      }),
    );
  }
  if (reads.policy && ownerId) {
    thunks.push(async () => {
      const { WorkspaceOverlappingDeployPolicyDocument } =
        await import("@/graphql/documents/WorkspaceOverlappingDeployPolicyDocument");
      return client.query({
        query: WorkspaceOverlappingDeployPolicyDocument,
        variables: { id: ownerId },
        fetchPolicy: "cache-first",
        errorPolicy: "all",
      });
    });
  }
  if (reads.rebuild && buildSourceId) {
    // The Rebuild and deploy entry stands on all three, so the page mounts
    // with it drawn or without it, never growing by it.
    thunks.push(
      () =>
        client.query({
          query: DeploysDocument,
          variables: latestDeployVariables(serviceId),
          fetchPolicy: "cache-first",
          errorPolicy: "all",
        }),
      async () => {
        const { BuildSourceBuildDocument } =
          await import("@/graphql/documents/BuildSourceBuildDocument");
        return client.query({
          query: BuildSourceBuildDocument,
          variables: { buildSourceId, id: readyDeploy.buildId ?? "" },
          fetchPolicy: "cache-first",
          errorPolicy: "all",
        });
      },
      () =>
        client.query({
          query: BuildSourceDocument,
          variables: { id: buildSourceId },
          fetchPolicy: "cache-first",
          errorPolicy: "all",
        }),
    );
  }
  await prefetchInParallel(thunks);
  return deployResult;
}

/**
 * Warms a deploy's Confirm Rollback page (w1/m660): the deploy page's reads,
 * and beside them the rollback comparison, which the page then reads from the
 * cache. The page mounts with its comparison drawn, rather than over the
 * comparison's spinner frame that then grows by the changes the rollback
 * reverts. The comparison is read fresh on entering or hovering the route,
 * since it compares against whatever is live now; a retained match answers
 * from the cache. Best effort, like the deploy page's reads.
 */
export async function prefetchRollbackPage(
  client: RouterContext["client"],
  serviceId: string,
  deployId: string,
  cause: "preload" | "enter" | "stay" = "enter",
): Promise<RouteResource<{ id: string }>> {
  const [deployResult] = await Promise.all([
    prefetchDeployPage(client, serviceId, deployId),
    import("@/graphql/documents/RollbackComparisonDocument")
      .then(({ RollbackComparisonDocument }) =>
        client.query({
          query: RollbackComparisonDocument,
          variables: { serviceId, deployId },
          fetchPolicy: titleLoaderFetchPolicy(cause),
          errorPolicy: "all",
        }),
      )
      .catch(() => undefined),
  ]);
  return deployResult;
}
