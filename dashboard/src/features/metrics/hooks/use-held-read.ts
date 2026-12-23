import { useEffect, useRef, useState } from "react";
import type { ApolloClient, ErrorLike } from "@apollo/client";
import { isTransientReadError } from "@/common/lib/resource-read-state";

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
  /** Its series, or the ones it kept when a refresh failed. */
  data?: D;
  error?: ErrorLike;
}

/** How many mounted charts read each window (its `windowId`). */
const readers = new Map<string, number>();

/**
 * A chart's read held while its live window slides (w39/m2). Each tick moves
 * `start` and `end`, which makes a new query with no data yet, so the last
 * answer stands until the new one lands. Only a tick is bridged: `windowKey`
 * (`useLiveRange`'s) and every other variable name the selection, and another
 * selection starts with nothing. A caller with no `windowKey` holds nothing
 * across windows.
 *
 * A tick that fails keeps the held data beside its error until a read
 * succeeds, unless it was refused (`isTransientReadError` is false), which
 * drops it. The query sets `errorPolicy: "none"`.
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
    windowKey,
    skip,
  }: {
    /** The query's root field, which takes `input` as its `query`. */
    field: "metrics" | "datastoreMetrics";
    input: { start?: string; end?: string };
    windowKey: string | undefined;
    skip: boolean;
  },
): { data?: D; loading: boolean; error?: ErrorLike; answered: boolean } {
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

  // Adjusted during render, as `useLastAnswer`'s state is.
  const [last, setLast] = useState<Outcome<D> | null>(null);
  let outcome = !skip && last?.key === key ? last : null;
  if (!skip && error) {
    const kept = isTransientReadError(error)
      ? (outcome ?? { data }).data
      : undefined;
    if (outcome?.error !== error || outcome.data !== kept)
      outcome = { key, data: kept, error };
  } else if (!skip && data !== undefined && !(loading && outcome?.error)) {
    if (outcome?.data !== data || outcome.error) outcome = { key, data };
  }
  if (outcome !== last) setLast(outcome);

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
    data: outcome?.data,
    loading: outcome === null && !skip && loading,
    error: outcome?.error,
    answered: skip || outcome !== null,
  };
}
