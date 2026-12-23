import { useCallback, useEffect, useMemo, useState } from "react";
import type { ApolloClient, ErrorLike } from "@apollo/client";
import { isTransientReadError } from "@/common/lib/resource-read-state";

/**
 * The current answer for `key`, or — while a refresh of it is pending or has
 * failed — the last answer that key gave. Never another key's: a resource or
 * label change starts with nothing. Adjusted during render, React's pattern
 * for state derived from props; an identical answer does not churn state.
 * `same` compares two values, such as objects read anew each time.
 *
 * For a read whose key is not its query's variables, or whose failure can come
 * with part of its data. Every other polled query goes through `useKeptAnswer`.
 */
export function useLastAnswer<T>(
  key: string,
  answered: T[] | null,
  same: (a: T, b: T) => boolean = Object.is,
): T[] | null {
  const [last, setLast] = useState<{ key: string; values: T[] } | null>(null);
  const kept = last?.key === key ? last.values : null;
  if (!answered) return kept;
  if (kept && sameValues(kept, answered, same)) return kept;
  setLast({ key, values: answered });
  return answered;
}

function sameValues<T>(a: T[], b: T[], same: (a: T, b: T) => boolean): boolean {
  return a.length === b.length && a.every((v, i) => same(v, b[i]!));
}

/** The parts of a `useQuery` result `useKeptAnswer` reads. */
interface PolledQuery {
  data?: unknown;
  error?: ErrorLike;
  client: ApolloClient;
  refetch: (...args: never[]) => Promise<{ data?: unknown }>;
}

/**
 * A polled `useQuery` whose loaded answer outlives a failed refresh (w39/m1).
 * The query sets `errorPolicy: "none"`: Apollo then keeps the data beside the
 * error, for the same variables only, and writes no null to the cache that
 * another reader would take for a missing resource. ("all" does neither.)
 *
 * This hook adds what that policy leaves out:
 * - An answer that access or the resource is gone (`isTransientReadError` is
 *   false) replaces the data. It stays replaced until a read succeeds, and
 *   leaves the cache, so no other reader or later mount shows it.
 * - `stale` says the data shown is older than a refresh that failed.
 * - `refetch` resolves with the error instead of rejecting, as under "all".
 */
export function useKeptAnswer<Q extends PolledQuery>(
  query: Q,
): Omit<Q, "data"> & { data: Q["data"] | undefined; stale: boolean } {
  const { client, data, error, refetch } = query;
  // Apollo still holds the refused data, so a transport failure after the
  // refusal must not bring it back.
  const [wasRefused, setWasRefused] = useState(false);
  const refused = error ? wasRefused || !isTransientReadError(error) : false;
  if (refused !== wasRefused) setWasRefused(refused);

  useEffect(() => {
    if (!refused || !data) return;
    for (const fieldName of Object.keys(data)) {
      if (fieldName !== "__typename") {
        client.cache.evict({ id: "ROOT_QUERY", fieldName });
      }
    }
  }, [refused, data, client]);

  const settledRefetch = useCallback(
    async (...args: never[]) => {
      try {
        return await refetch(...args);
      } catch (failure) {
        return { data: undefined, error: failure };
      }
    },
    [refetch],
  );

  const kept = refused ? undefined : data;
  // One object per change, as `useQuery` returns, for callers that list the
  // whole query as a dependency.
  return useMemo(
    () => ({
      ...query,
      data: kept,
      stale: error !== undefined && kept !== undefined,
      refetch: settledRefetch as Q["refetch"],
    }),
    [query, kept, error, settledRefetch],
  );
}
