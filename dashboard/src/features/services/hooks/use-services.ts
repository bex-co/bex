import { useCallback, useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { listFetchPolicy, type RefreshOption } from "@/common/lib/fetch-policy";
import { ServicesDocument } from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { toServiceViews } from "@/features/services/lib/status";
import type { ServiceView } from "@/features/services/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface UseServicesOptions extends RefreshOption {
  /**
   * Poll for out-of-band changes (default `true`). Pass `false` on a secondary
   * consumer mounted alongside a polling one: every `useQuery` gets its own
   * timer, and two timers reschedule off their own responses, so they drift
   * apart into separate round trips instead of deduplicating.
   */
  poll?: boolean;
  /**
   * Read nothing while false (default `true`): a menu that lists the services
   * only once it is wanted, such as the service breadcrumb's switcher.
   */
  enabled?: boolean;
}

export interface UseServicesResult {
  services: ServiceView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-run the query, resolving to the fresh list (used to poll to convergence). */
  refetch: () => Promise<ServiceView[]>;
}

/**
 * Reads bex-api's `services` query and maps each Render-shaped `Service` onto a
 * normalized ServiceView. Presentation only — the list is the operator's real
 * Apps (docs/ADR006-bex-api.md); this mirrors the metrics hook's shared-Core read.
 * Scoped to the switcher's selected workspace (w6/m3): skipped until the
 * selection resolves to an id, so this never fires the fetch-then-refetch
 * pair a still-null ownerId would cause — `loading` stays true for that same
 * window, so callers don't see a flash of the empty state first.
 */
export function useServices({
  poll = true,
  enabled = true,
  refresh = false,
}: UseServicesOptions = {}): UseServicesResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(ServicesDocument, {
      variables: { ownerId: currentWorkspaceId },
      skip: !resolved || !enabled,
      fetchPolicy: listFetchPolicy(refresh),
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  // Memoized on Apollo's `data` identity (stable between poll ticks / unrelated
  // re-renders), so the mapped list keeps a stable identity and downstream
  // `computeStats` doesn't recompute on every lifecycle-`pending` flip.
  const services = useMemo(() => toServiceViews(data?.services), [data]);

  const refetchViews = useCallback(async () => {
    const res = await refetch();
    return toServiceViews(res.data?.services);
  }, [refetch]);

  return {
    services,
    // A refresh keeps the rows it has: only the first read is loading.
    loading: !resolved || (loading && data === undefined),
    error,
    stale,
    refetch: refetchViews,
  };
}
