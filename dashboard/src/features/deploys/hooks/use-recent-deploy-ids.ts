import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { DeploysDocument } from "@/graphql/definitions";
import { DEPLOYS_PAGE_SIZE } from "@/features/deploys/lib/deploy-list-search";

export interface RecentDeployIds {
  /** Newest first; empty until the read answers. */
  deployIds: string[];
  /** The read is in flight and nothing is cached yet. */
  loading: boolean;
  /** The read failed and left nothing to list. */
  error: Error | undefined;
  /** Reads the list again after it failed. */
  retry: () => void;
}

/**
 * The deploys a deploy page's breadcrumb offers to switch to (w1/165):
 * Render's "Switch Deploy" menu lists the service's recent deploys. It is the
 * Deploys list's own first page, the same variables `useDeploys` reads with no
 * filter, so a deploy opened from that list finds it in the cache and the menu
 * costs no request. Cache-first and unpolled: the list page's poll keeps the
 * entry fresh while it is mounted. `skip` holds the read until the menu is
 * wanted, so the deploy page's own load never waits on it.
 */
export function useRecentDeployIds(
  serviceId: string,
  { skip }: { skip: boolean },
): RecentDeployIds {
  const { data, loading, error, refetch } = useQuery(DeploysDocument, {
    variables: { serviceId, limit: DEPLOYS_PAGE_SIZE },
    fetchPolicy: "cache-first",
    errorPolicy: "all",
    skip,
  });
  const deployIds = useMemo(
    () => (data?.deploys ?? []).flatMap((deploy) => deploy?.id ?? []),
    [data],
  );
  return {
    deployIds,
    loading: loading && data === undefined,
    error: data?.deploys ? undefined : error,
    retry: () => void refetch().catch(() => undefined),
  };
}
