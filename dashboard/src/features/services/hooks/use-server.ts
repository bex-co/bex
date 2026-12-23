import { useCallback, useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { ServerDocument, type ServerQuery } from "@/graphql/definitions";
import { skipPollWhenHidden, useConvergingPoll } from "@/common/lib/polling";
import {
  deriveStatus,
  hasServed,
  isConvergingPhase,
  toServiceView,
} from "@/features/services/lib/status";
import { supportsScaling } from "@/features/services/lib/service-type";
import { scalingPlanState } from "@/features/services/lib/autoscaling-lock";
import type { ServiceView } from "@/features/services/types";

export interface UseServerOptions {
  /**
   * Poll for out-of-band changes (default `true`). Pass `false` on a secondary
   * consumer mounted alongside a polling one: every `useQuery` gets its own
   * timer, and two timers reschedule off their own responses, so they drift
   * apart into separate round trips instead of deduplicating. The designated
   * polling owner is the service-detail layout (service-detail-layout.tsx);
   * the sidebar, breadcrumbs, and tab pages all read the same cached document.
   */
  poll?: boolean;
  /** Use the existing fast cadence for a manual scale on Compute. */
  trackScaling?: boolean;
}

export interface UseServerResult {
  /** The service, or null while loading / when no such App exists. */
  service: ServiceView | null;
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /**
   * Re-run the query, resolving the fresh view as a one-element list (empty when
   * the App is gone). Shaped as a list so it plugs straight into
   * `useServiceLifecycle`'s poll-to-converge, which finds by id.
   */
  refetch: () => Promise<ServiceView[]>;
  /** The owning workspace id, or null until the service loads (w6/091). */
  ownerId?: string | null;
  autoscaling?: NonNullable<ServerQuery["server"]>["autoscaling"];
}

/**
 * Reads bex-api's `server(id)` query (Render's dashboard name for a single
 * service) and maps the Render-shaped `Service` onto a normalized ServiceView.
 * Presentation only — the same shared Core read the `services` list uses
 * (docs/ADR006-bex-api.md); mirrors `useServices` for one App.
 *
 * Cadence follows the service's own phase — see isConvergingPhase for why the
 * poll is the only thing that can move this document (w6/m46 t005).
 */
export function useServer(
  id: string,
  { poll = true, trackScaling = false }: UseServerOptions = {},
): UseServerResult {
  const { data, loading, error, stale, refetch, startPolling, stopPolling } =
    useKeptAnswer(
      useQuery(ServerDocument, {
        variables: { id },
        fetchPolicy: "cache-first",
        errorPolicy: "none",
        skipPollAttempt: skipPollWhenHidden,
      }),
    );

  const service = useMemo(
    () => (data?.server ? toServiceView(data.server) : null),
    [data],
  );

  // Autoscaling can legitimately run a different count from the saved manual
  // count. It stays on the baseline poll, which also serves the header.
  const manualScalePending = Boolean(
    trackScaling &&
    service &&
    supportsScaling(service) &&
    !service.hasDisk &&
    deriveStatus(service).key === "running" &&
    hasServed(service) &&
    scalingPlanState(service.plan, service.runningPlan).canScale &&
    !data?.server?.autoscaling?.enabled &&
    service.runningInstances != null &&
    service.replicas != null &&
    service.runningInstances !== service.replicas,
  );

  // Not yet loaded counts as converging, matching useDatabase: an App whose
  // first read is still in flight is exactly the one whose phase is about to
  // move.
  useConvergingPoll(
    startPolling,
    stopPolling,
    service ? isConvergingPhase(service) : true,
    poll,
    manualScalePending ? `${id}:${service?.replicas}` : undefined,
  );

  const refetchViews = useCallback(async () => {
    const res = await refetch();
    return res.data?.server ? [toServiceView(res.data.server)] : [];
  }, [refetch]);

  return {
    service,
    loading,
    error,
    stale,
    refetch: refetchViews,
    ownerId: data?.server?.ownerId ?? null,
    autoscaling: data?.server?.autoscaling,
  };
}
