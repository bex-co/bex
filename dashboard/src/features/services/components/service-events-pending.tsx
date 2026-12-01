import { useParams } from "@tanstack/react-router";

import { ServiceEventsSkeleton } from "@/common/components/route-skeletons";
import { FreeSpinDownNotice } from "@/features/services/components/free-service-notices";
import { useCachedFreeSpinDown } from "@/features/services/hooks/use-cached-service-type";

/**
 * The Events feed's pending state: the feed's skeleton, under the spin-down
 * notice the ready page opens on when the cached service is a Free web
 * service (w4/m727; the skeleton-matches-content rule, dashboard/AGENTS.md).
 *
 * A skeleton-only module, like `DeployHistorySkeleton`: the routes keep their
 * `pendingComponent` in the route tree loaded up front (w3/066).
 */
export function ServiceEventsPending() {
  const { serviceId = "" } = useParams({ strict: false }) as {
    serviceId?: string;
  };
  const spinDown = useCachedFreeSpinDown(serviceId);
  return (
    <ServiceEventsSkeleton
      notice={
        spinDown ? <FreeSpinDownNotice serviceId={serviceId} /> : undefined
      }
    />
  );
}
