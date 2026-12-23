import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { MonthToDateBandwidthDocument } from "@/graphql/definitions";

/** This month's outbound bandwidth by Render's traffic types, in MB. */
export interface MonthToDateBandwidthFigures {
  /** Composed public outbound bytes across every applicable source. */
  total: number;
  http: number;
  websocket: number;
  /** Service-Initiated: a service's direct egress, a datastore's all. */
  nat: number;
  privatelink: number;
}

export interface UseMonthToDateBandwidthResult {
  /** null until every figure is known, as Render's footer waits for all five. */
  figures: MonthToDateBandwidthFigures | null;
  /** Sources whose health product failed inside the month window (w1/m50) —
   * the figures still include what they recorded. */
  degradedSources: string[];
  loading: boolean;
  error: Error | undefined;
}

/**
 * Reads bex-api's monthToDateBandwidth(resourceId) — Render's "Usage this
 * month" bandwidth footer under the Outbound Bandwidth chart, the total and
 * each traffic type's figure (w6/m868), for a service, Postgres or Key Value.
 */
export function useMonthToDateBandwidth(
  resource: string,
): UseMonthToDateBandwidthResult {
  const { data, loading, error } = useKeptAnswer(
    useQuery(MonthToDateBandwidthDocument, {
      variables: { resourceId: resource },
      pollInterval: 60_000,
      skipPollAttempt: skipPollWhenHidden,
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
    }),
  );
  const m = data?.monthToDateBandwidth;
  const figures =
    m?.egressBandwidthMB != null &&
    m.httpEgressBandwidthMB != null &&
    m.websocketEgressBandwidthMB != null &&
    m.natEgressBandwidthMB != null &&
    m.privateLinkEgressBandwidthMB != null
      ? {
          total: m.egressBandwidthMB,
          http: m.httpEgressBandwidthMB,
          websocket: m.websocketEgressBandwidthMB,
          nat: m.natEgressBandwidthMB,
          privatelink: m.privateLinkEgressBandwidthMB,
        }
      : null;

  return {
    figures,
    degradedSources: (m?.degradedSources ?? []).filter((s): s is string => !!s),
    loading,
    error,
  };
}
