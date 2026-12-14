import { AutoDeployOffBanner } from "@/features/deploys/components/auto-deploy-off-banner";
import { DeploysListPage } from "@/features/deploys/components/deploys-list-page";
import { showsManualOnlyBanner } from "@/features/deploys/lib/auto-deploy-off";
import { FreeSpinDownNotice } from "@/features/services/components/free-service-notices";
import { useServer } from "@/features/services/hooks/use-server";
import { showsFreeSpinDownNotice } from "@/features/services/lib/idle-timeout";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import {
  deployListFiltersFromSearch,
  deployListFiltersToSearch,
  type DeployListSearch,
} from "@/features/deploys/lib/deploy-list-search";

/** A service's deploy history bound to its route's URL search: the Deploys
 *  tab, a static site's history, and a cron job's Builds page (w2/m360),
 *  behind the role's service-activity gate (w9/m621). */
export function DeployHistoryView({
  serviceId,
  search,
  replaceSearch,
}: {
  serviceId: string;
  search: DeployListSearch;
  /** Writes the next search with `replace`, so typing adds no history entries. */
  replaceSearch: (next: DeployListSearch) => void;
}) {
  // The layout already holds the service, so the banner is known on the
  // first paint and never shifts the list.
  const { service } = useServer(serviceId, { poll: false });
  const list = (
    <DeploysListPage
      // Filters belong to one service's history.
      key={serviceId}
      serviceId={serviceId}
      urlFilters={deployListFiltersFromSearch(search)}
      onFiltersChange={(filters) =>
        replaceSearch(deployListFiltersToSearch(filters))
      }
    />
  );
  // Render's spin-down notice opens a Free web service's history (w4/m727).
  const spinDown = showsFreeSpinDownNotice(service);
  // Render's Deploys page (`HW`) has no auto-deploy-off banner; keep only
  // w10/m375's manual-only notice for unreachable repositories (w35/m1083).
  const bannered = showsManualOnlyBanner(service);
  return (
    <ActivityGate>
      {spinDown || bannered ? (
        <div className="space-y-4">
          {spinDown ? <FreeSpinDownNotice serviceId={serviceId} /> : null}
          {bannered ? <AutoDeployOffBanner /> : null}
          {list}
        </div>
      ) : (
        list
      )}
    </ActivityGate>
  );
}
