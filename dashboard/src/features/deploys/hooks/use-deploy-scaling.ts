import { useEffect, useRef, useState } from "react";
import { useQuery } from "@apollo/client/react";
import {
  AutoscalingConfigDocument,
  DeployInstancesDocument,
} from "@/graphql/definitions";
import {
  CONVERGING_POLL_INTERVAL_MS,
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import type { ServiceView } from "@/features/services/types";
import { supportsScaling } from "@/features/services/lib/service-type";
import {
  deployScaling,
  isInProgressDeployStatus,
  scalesOut,
  scalingBarShows,
  scalingShows,
  type DeployScaling,
  type ScalingInstance,
} from "../lib/deploy-scaling";
import { isCancelableDeployStatus } from "../lib/deploy-status";

/**
 * Render's count of a deploy's instances where a page shows it: the deploy
 * header's Scaling fact (w1/m661) and the service header's Instances fact
 * (w1/168). The count, "loading" while the instances of a service that scales
 * out are still on their way (so the page keeps the fact's place), or null
 * when the fact does not show.
 */
export type DeployScalingFact = DeployScaling | "loading" | null;

/** The deploy a fact counts for: its id and status. */
interface CountedDeploy {
  id: string;
  status: string;
}

/**
 * Reads what Render counts a deploy's instances from, for a fact that shows:
 * the service's autoscaling and, only when it autoscales or runs more than
 * one instance, its instances with the deploy each runs. They are read every
 * 3 seconds while the deploy is queued or in progress and at the page's
 * 25-second baseline once it is not, with one read as the rollout ends so the
 * count it ended on shows at once.
 */
function useScalingCount(
  serviceId: string,
  service: ServiceView | null,
  deploy: CountedDeploy | null,
  shows: boolean,
): DeployScalingFact {
  const status = deploy?.status ?? "";
  const deployId = deploy?.id ?? "";
  const counts =
    shows && deployId !== "" && service !== null && supportsScaling(service);

  const { data: autoscalingData } = useQuery(AutoscalingConfigDocument, {
    variables: { id: serviceId },
    skip: !counts,
  });
  const autoscaling = autoscalingData?.autoscalingConfig;
  const replicas = service?.replicas ?? null;
  const readsInstances = counts && scalesOut(replicas, autoscaling);

  const rolling = isCancelableDeployStatus(status);
  const interval = rolling
    ? CONVERGING_POLL_INTERVAL_MS
    : RESOURCE_POLL_INTERVAL_MS;
  const { data, previousData, error, startPolling, refetch } = useQuery(
    DeployInstancesDocument,
    {
      variables: { id: serviceId },
      skip: !readsInstances,
      fetchPolicy: "cache-and-network",
      errorPolicy: "all",
      pollInterval: interval,
      skipPollAttempt: skipPollWhenHidden,
    },
  );
  useEffect(() => {
    if (readsInstances) startPolling(interval);
  }, [readsInstances, interval, startPolling]);
  const wasRolling = useRef(rolling);
  useEffect(() => {
    if (wasRolling.current && !rolling && readsInstances) void refetch();
    wasRolling.current = rolling;
  }, [rolling, readsInstances, refetch]);

  if (!readsInstances) return null;
  const listed = (data ?? previousData)?.serviceInstances;
  // A first read that failed has no count to keep a place for.
  if (!listed) return error ? null : "loading";
  const instances: ScalingInstance[] = listed
    .filter((i): i is NonNullable<typeof i> => Boolean(i?.id))
    .map((i) => ({ deployId: i.deployId, status: i.status }));
  return deployScaling({ deployId, replicas, autoscaling, instances });
}

/**
 * The deploy header's Scaling fact (w1/m661): only a deploy the fact shows on
 * reads the instances, a live, queued or in-progress one or one the page saw
 * in progress. The route loader warms the autoscaling read
 * (deploy-page-prefetch.ts), so the page mounts knowing whether the fact
 * shows rather than growing by it.
 */
export function useDeployScaling(
  serviceId: string,
  service: ServiceView | null,
  deploy: CountedDeploy | null,
): DeployScalingFact {
  const status = deploy?.status ?? "";
  const deployId = deploy?.id ?? "";
  // A deploy the page saw in progress keeps its count after it ends.
  const [watched, setWatched] = useState<string | null>(null);
  if (deployId && isInProgressDeployStatus(status) && watched !== deployId) {
    setWatched(deployId);
  }
  return useScalingCount(
    serviceId,
    service,
    deploy,
    scalingShows(status, watched === deployId),
  );
}

/**
 * The service header's Instances fact (w1/168), for the newest deploy its
 * header names: where Render's most-recent-deploy bar shows, while that
 * deploy is queued, in progress or failed and from then on while the
 * service's pages stay open. `enabled` is false while the header is not on
 * the page, which then reads nothing.
 */
export function useLatestDeployScaling(
  serviceId: string,
  service: ServiceView | null,
  deploy: CountedDeploy | null,
  enabled: boolean,
): DeployScalingFact {
  // The service whose bar has shown: the layout stays mounted when another
  // service's pages open, and that service's bar starts unshown.
  const [shownFor, setShownFor] = useState<string | null>(null);
  const shows =
    enabled &&
    deploy !== null &&
    scalingBarShows(deploy.status, shownFor === serviceId);
  if (shows && shownFor !== serviceId) setShownFor(serviceId);
  return useScalingCount(serviceId, service, deploy, shows);
}
