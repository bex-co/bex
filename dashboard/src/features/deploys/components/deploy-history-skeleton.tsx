import { useParams } from "@tanstack/react-router";

import { DeploysListSkeleton } from "@/common/components/route-skeletons";
import { AutoDeployOffBanner } from "@/features/deploys/components/auto-deploy-off-banner";
import { showsManualOnlyBanner } from "@/features/deploys/lib/auto-deploy-off";
import { FreeSpinDownNotice } from "@/features/services/components/free-service-notices";
import { useCachedFreeSpinDown } from "@/features/services/hooks/use-cached-service-type";
import { useServer } from "@/features/services/hooks/use-server";
import { isCron } from "@/features/services/lib/service-type";

/**
 * The deploy history's pending state: the list's skeleton, below the same
 * manual-only banner the ready page shows for an unreachable repository
 * (w10/m375, w35/m1083) and the spin-down notice it opens on for a Free web
 * service (w4/m727; the skeleton-matches-content rule).
 *
 * Its own module, apart from `DeployHistoryView`: the routes keep their
 * `pendingComponent` in the route tree loaded up front (w3/066), and only the
 * skeleton, not the history page, should come with it.
 */
export function DeployHistorySkeleton() {
  const { serviceId = "" } = useParams({ strict: false }) as {
    serviceId?: string;
  };
  const { service } = useServer(serviceId, { poll: false });
  const spinDown = useCachedFreeSpinDown(serviceId);
  const cron = Boolean(service && isCron(service));
  return (
    <DeploysListSkeleton
      notice={
        spinDown ? <FreeSpinDownNotice serviceId={serviceId} /> : undefined
      }
      commits={!service || Boolean(service.repo)}
      manualBuild={cron && Boolean(service?.repo)}
      manualDeploy={cron && Boolean(service?.buildSourceId)}
      banner={
        showsManualOnlyBanner(service) ? (
          <AutoDeployOffBanner cron={cron} />
        ) : undefined
      }
    />
  );
}
