import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { isThrottledError } from "@/common/lib/graphql-error";
import { MetricsDocument } from "@/graphql/definitions";
import {
  RENDER_METRIC_NAMES,
  type MetricId,
  type ChartSeries,
} from "@/features/metrics/types";
import { useHeldRead } from "@/features/metrics/hooks/use-held-read";
import {
  degradedSourcesOf,
  isMetricsUnavailable,
  toChartSeries,
} from "@/features/metrics/lib/graphql-series";
import { isLogStoreUnavailable } from "@/features/logs/lib/log-store";

export interface UseMetricsOptions {
  startTime?: string;
  endTime?: string;
  resolutionSeconds?: number;
  /** `useLiveRange`'s: what the window is, whichever moment it has slid to. */
  windowKey?: string;
  quantile?: number;
  /**
   * Several http_latency percentiles to read together — the percentile "All"
   * overlay (w5/m56). When non-empty, takes precedence over `quantile`: bex-api
   * returns one series per quantile, each tagged with a `quantile` label so the
   * chart can name the overlaid p50/p75/p90/p99 lines.
   */
  quantiles?: number[];
  /**
   * aggregateAllMethod: MAX — collapses a per-instance series (cpu_limit/
   * memory_limit) into one series holding the max across instances at each
   * timestamp, the same as aggregateMethod "MAX". Kept for
   * Render-shaped callers; the Application Metrics card no longer uses it
   * (w5/m90 reads per-instance limits to tell a uniform limit from mixed
   * ones, and server-side percentages instead of dividing client-side).
   */
  aggregateMax?: boolean;
  /**
   * Server-side per-instance percentages (w5/m90, bex extension — no Render
   * equivalent): cpu/memory as 0..100, each replica normalized by its own
   * trustworthy limit before any replica aggregation. Replaces the old
   * client-side division of raw usage by one latest aggregate limit, which
   * misreported mixed-limit replicas.
   */
  percentage?: boolean;
  /**
   * Replica aggregate across selected instances at each timestamp (w5/m89):
   * MIN | MAX | AVG. A read with no per-instance series (requests, latency)
   * answers its series unchanged under every method (w22/154). Distinct from
   * REST aggregationMethod and MCP cpuUsageAggregationMethod, which collapse
   * every resource's series into one (w6/m1168).
   */
  aggregateMethod?: "MIN" | "MAX" | "AVG";
  /** Public instance ids (m87) to keep; omit for all instances (w5/m89). */
  instances?: string[];
  /**
   * Render's Network-card Status Code filter: classes ("2xx"/"5xx") and exact
   * codes ("500"), sent as one STATUS_CODE filters entry alongside RESOURCE,
   * whose values bex-api ORs as Render does (w6/m870).
   */
  statusCodes?: readonly string[];
  /**
   * Render's per-chart "Group by": breaks the series out per status code,
   * method or request host, sent as aggregateBy (the captured vocabulary —
   * bex-api maps it onto Core's groupBy exactly like REST's `aggregateBy`).
   * The host breakdown reads the request-log store, so with none wired it
   * reports storeUnavailable (503) like the Host filter (w5/m140).
   */
  groupBy?: "status" | "method" | "host";
  /**
   * Render's Network-card Host / Path filters (w5/m58), several values each
   * (w6/m870). Sent as HOST / PATH filters entries alongside RESOURCE, each
   * ORing its values; they apply only to http_requests / http_latency.
   * Traefik's Prometheus counters carry no host/path axis, so bex-api serves a
   * host/path-filtered read from the request-log store (Loki) instead — with
   * no store wired the read reports storeUnavailable (503), never a
   * silently-unfiltered result.
   */
  hosts?: readonly string[];
  paths?: readonly string[];
  /**
   * Bandwidth split by traffic type (w6/m868): Render's ENRICHED_BANDWIDTH,
   * the name its Outbound Bandwidth chart reads, one series per type, each
   * labelled TRAFFIC_SOURCE and TRAFFIC_DIRECTION. Without it, bandwidth is
   * the one BANDWIDTH total.
   */
  byTrafficType?: boolean;
  /** Polling cadence; 0 disables polling. Defaults to the resource baseline (RESOURCE_POLL_INTERVAL_MS). */
  pollIntervalMs?: number;
  /** Skip the network request entirely (inactive tab series, etc.). */
  skip?: boolean;
}

export interface UseMetricsResult {
  series: ChartSeries[];
  /** The selection has no answer yet; false while a live window's tick reads
   *  the next one behind the series shown (w39/m2). */
  loading: boolean;
  /** The series are an earlier window's or selection's, and the next answer is
   *  on its way (w39/001). */
  refetching?: boolean;
  /** true when bex-api reported ErrMetricsUnavailable (no backend wired) and
   *  there is no earlier answer to show. */
  unavailable: boolean;
  /**
   * true when a host/path-filtered request read hit a deployment with no durable
   * log store (bex-api's ErrLogStoreUnavailable → 503, w5/m58). The Network card
   * renders this as an explicit "needs the log store" state, never a silently
   * unfiltered chart — the Logs-tab 503 pattern.
   */
  storeUnavailable: boolean;
  /**
   * true when the read was shed for throttling (RATE_LIMITED / AUTH_OVERLOADED).
   * Distinct from unavailable — transient, retryable (w4/m100).
   */
  throttled: boolean;
  /** Any other error (network, auth, ...). The series beside it, if any, are
   *  the last ones read. */
  error: Error | undefined;
  /**
   * Egress sources whose health product failed inside the window — bex-api's
   * `degraded_sources` series label on BANDWIDTH and each traffic type's
   * ENRICHED_BANDWIDTH series (w1/m50, ADR023 §
   * Observability reads vs billing reads). Empty for healthy windows and for
   * every non-bandwidth metric. The series still carries data; it may be
   * undercounted around the gap.
   */
  degradedSources: string[];
}

/**
 * Every chart read goes in a request of its own, as Render's dashboard sends
 * each GraphQL operation (its Apollo client has an HttpLink and no
 * BatchHttpLink). bex-api runs a batch's members one after another, so a batch
 * answers after the sum of its members: the Network card's log-store reads
 * held the CPU and memory charts for seconds (w22/m1176), and with their nine
 * reads batched beside the page's own, those charts drew 1.1 to 1.6 s after
 * the page opened (w22/118). Alone, each read answers in its own time.
 *
 * Each request is one Kratos whoami for a session, which the session's
 * admission budget counts (BEX_AUTH_FAILURE_LIMIT, 60 a minute on each
 * replica). A Metrics page polls about a dozen of these every 25 s, about
 * 30 a minute.
 */
const READ_ALONE = { unbatched: true } as const;

/**
 * Reads one bex-api metric for one App via GraphQL, polling by default so the
 * page reflects a live cluster. Mirrors the REST/MCP adapters' shared Core
 * read (docs/ADR010-observability.md) — this hook is presentation only.
 *
 * The GraphQL query shape mirrors Render's dashboard MetricsQueryInput
 * (captured live): a filters array carrying the RESOURCE entry, rather than a
 * flat `resource` argument.
 */
export function useMetrics(
  resource: string,
  metric: MetricId,
  opts: UseMetricsOptions = {},
): UseMetricsResult {
  const {
    pollIntervalMs = RESOURCE_POLL_INTERVAL_MS,
    startTime,
    endTime,
    resolutionSeconds,
    windowKey,
    quantile,
    quantiles,
    aggregateMax,
    aggregateMethod,
    instances,
    statusCodes,
    groupBy,
    hosts,
    paths,
    percentage,
    byTrafficType,
    skip = false,
  } = opts;

  const input = {
    filters: [
      { field: "RESOURCE", values: [resource] },
      ...listFilter("STATUS_CODE", statusCodes),
      ...listFilter("HOST", hosts),
      ...listFilter("PATH", paths),
      ...listFilter("INSTANCE", instances),
    ],
    name:
      byTrafficType && metric === "bandwidth"
        ? "ENRICHED_BANDWIDTH"
        : RENDER_METRIC_NAMES[metric],
    start: startTime,
    end: endTime,
    resolution: resolutionSeconds,
    // Several quantiles => the percentile "All" overlay (one series each);
    // otherwise the single picked percentile. Render's `parameters` is a list.
    parameters:
      quantiles && quantiles.length > 0
        ? quantiles.map((q) => ({ quantile: q }))
        : quantile != null
          ? [{ quantile }]
          : undefined,
    aggregateBy:
      groupBy === "status"
        ? ["STATUS_CODE"]
        : groupBy === "method"
          ? ["METHOD"]
          : groupBy === "host"
            ? ["HOST"]
            : undefined,
    aggregateAllMethod: aggregateMethod ?? (aggregateMax ? "MAX" : undefined),
    percentage: percentage ?? undefined,
  };
  const query = useQuery(MetricsDocument, {
    variables: { query: input },
    skip,
    pollInterval: pollIntervalMs,
    skipPollAttempt: skipPollWhenHidden,
    fetchPolicy: "cache-and-network",
    errorPolicy: "none",
    context: READ_ALONE,
  });
  const { data, loading, refetching, error } = useHeldRead(query, {
    field: "metrics",
    input,
    chart: [resource, input.name, percentage],
    windowKey,
    skip,
  });

  const unavailable = data === undefined && isMetricsUnavailable(error);
  const storeUnavailable =
    data === undefined && !unavailable && isLogStoreUnavailable(error);
  const throttled =
    !unavailable && !storeUnavailable && isThrottledError(error);

  // Memoized on data identity: a stable series identity is what lets the
  // charts' geometry useMemos actually cache across poll-tick re-renders.
  const series: ChartSeries[] = useMemo(
    () => toChartSeries(data?.metrics?.series),
    [data],
  );

  // Each traffic type's series names its own degraded source, so the read's
  // are all of theirs.
  const degradedSources = useMemo(() => degradedSourcesOf(series), [series]);

  return {
    series,
    loading,
    refetching,
    unavailable,
    storeUnavailable,
    throttled,
    error: unavailable || storeUnavailable || throttled ? undefined : error,
    degradedSources,
  };
}

/** One filters entry carrying every value, or none when there are none. */
function listFilter(field: string, values: readonly string[] | undefined) {
  return values && values.length > 0 ? [{ field, values: [...values] }] : [];
}
