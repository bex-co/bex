import { useEffect, useRef, useState } from "react";
import type { ApolloClient, ErrorLike } from "@apollo/client";
import { isTransientReadError } from "@/common/lib/resource-read-state";
import { isLogStoreUnavailable } from "@/features/logs/lib/log-store";
import { isMetricsUnavailable } from "@/features/metrics/lib/graphql-series";

/** The parts of a `useQuery` result `useHeldRead` reads. */
interface MetricQuery<D> {
  data?: D;
  loading: boolean;
  error?: ErrorLike;
  client: ApolloClient;
}

/** What a selection's last finished read said. */
interface Outcome<D> {
  key: string;
  /** Its chart's `chartKey`. */
  chartKey: string;
  /** Its series, or the ones it kept when a refresh failed. */
  data?: D;
  error?: ErrorLike;
}

/** bex-api has no backend for this read: no metrics source or no log store. */
const hasNoSource = (error: ErrorLike) =>
  isMetricsUnavailable(error) || isLogStoreUnavailable(error);

/** How many mounted charts read each window (its `windowId`). */
const readers = new Map<string, number>();

/**
 * A chart's read held until its next answer lands, as Render's is (w39/m2,
 * w39/001). A tick of the live window moves `start` and `end`, and a new range
 * or filter changes the selection (`windowKey`, `useLiveRange`'s, and every
 * other variable). Either makes a new query with no data yet, so the last
 * answer stands with `refetching` true. Another `chart` starts with nothing,
 * and a caller with no `windowKey` holds nothing across windows.
 *
 * A read that fails keeps the held data beside its error until one succeeds,
 * unless it was refused (`isTransientReadError` is false), which drops it. A
 * new selection no backend can answer (`hasNoSource`) drops it too, so a Host
 * filter without the log store never reads as an unfiltered chart. The query
 * sets `errorPolicy: "none"`.
 *
 * It also evicts the window a tick left from the Apollo cache once no mounted
 * chart reads it: its bounds are never asked for again, so a page left open
 * would otherwise keep every past window.
 */
export function useHeldRead<D>(
  query: MetricQuery<D>,
  {
    field,
    input,
    chart,
    windowKey,
    dropFailedSelection = false,
    skip,
  }: {
    /** The query's root field, which takes `input` as its `query`. */
    field: "metrics" | "datastoreMetrics";
    input: { start?: string; end?: string };
    /** What the chart is of: the resource, the metric and its unit. */
    chart: readonly unknown[];
    windowKey: string | undefined;
    /** A new selection whose read fails shows its error alone, as Render's
     *  project page does; its service pages keep the old chart. */
    dropFailedSelection?: boolean;
    skip: boolean;
  },
): {
  data?: D;
  /** Nothing to show yet. */
  loading: boolean;
  /** `data` is an earlier window's or selection's, and the next is on its way. */
  refetching: boolean;
  error?: ErrorLike;
  /** This selection's own read has finished, or was never sent. */
  answered: boolean;
} {
  const { client, data, error, loading } = query;
  const windowId = JSON.stringify([field, input]);
  const key =
    windowKey === undefined
      ? windowId
      : JSON.stringify([
          field,
          windowKey,
          { ...input, start: undefined, end: undefined },
        ]);
  const chartKey =
    windowKey === undefined ? windowId : JSON.stringify([field, chart]);

  // Adjusted during render, as `useLastAnswer`'s state is.
  const [last, setLast] = useState<Outcome<D> | null>(null);
  let outcome = !skip && last?.key === key ? last : null;
  // Another selection's answer for the same chart, until this one has its own.
  const held =
    !skip &&
    last !== null &&
    last.key !== key &&
    last.chartKey === chartKey &&
    last.data !== undefined
      ? last
      : null;
  if (!skip && error) {
    const before =
      outcome ?? (dropFailedSelection || hasNoSource(error) ? null : held);
    const kept = isTransientReadError(error)
      ? (before ?? { data }).data
      : undefined;
    if (outcome?.error !== error || outcome.data !== kept)
      outcome = { key, chartKey, data: kept, error };
  } else if (!skip && data !== undefined && !(loading && outcome?.error)) {
    if (outcome?.data !== data || outcome.error)
      outcome = { key, chartKey, data };
  }
  const shown = outcome ?? held;
  if (shown !== last) setLast(shown);

  const previous = useRef<{ key: string; windowId: string }>(undefined);
  useEffect(() => {
    if (skip) return;
    readers.set(windowId, (readers.get(windowId) ?? 0) + 1);
    const left = previous.current;
    previous.current = { key, windowId };
    // Every chart's cleanup in this commit has run, so a window still counted
    // is one another chart has not left.
    if (
      left?.key === key &&
      left.windowId !== windowId &&
      !readers.has(left.windowId)
    ) {
      const [fieldName, input] = JSON.parse(left.windowId) as [string, object];
      client.cache.evict({
        id: "ROOT_QUERY",
        fieldName,
        args: { query: input },
        broadcast: false,
      });
    }
    return () => {
      const others = (readers.get(windowId) ?? 1) - 1;
      if (others > 0) readers.set(windowId, others);
      else readers.delete(windowId);
    };
  }, [client, key, windowId, skip]);

  return {
    data: shown?.data,
    loading: shown === null && !skip && loading,
    refetching: shown?.data !== undefined && loading && data === undefined,
    error: outcome?.error,
    answered: skip || outcome !== null,
  };
}
