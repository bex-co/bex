import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { DeployBuildAvailabilityDocument } from "@/graphql/definitions";
import { rollbackBuildAvailable } from "../lib/deploy-status";

/**
 * The ids of a service's recent deploys whose build cannot be rolled back
 * to: the registry no longer holds it (w8/m156), or it is a Free web
 * service's build 7 days old or one built for another runtime (w41/m5,
 * rollbackBuildAvailable). The Events feed carries no per-deploy build state,
 * so its rows hide Rollback for these. A deploy that is not in the set, because it
 * is older than the newest 100 or the read has not answered, keeps its
 * action: the server refuses a missing build when the rollback is requested.
 * The read also caches each deploy as the deploy page's frame reads it
 * (CachedDeploy, w1/238), so a deploy opened from the feed frames its title.
 */
export function useGoneBuilds(serviceId: string | null): ReadonlySet<string> {
  const { data } = useQuery(DeployBuildAvailabilityDocument, {
    variables: { serviceId: serviceId ?? "" },
    skip: !serviceId,
    fetchPolicy: "cache-and-network",
  });
  return useMemo(() => {
    const gone = new Set<string>();
    for (const deploy of data?.deploys ?? []) {
      if (deploy?.id && rollbackBuildAvailable(deploy) === false) {
        gone.add(deploy.id);
      }
    }
    return gone;
  }, [data]);
}
