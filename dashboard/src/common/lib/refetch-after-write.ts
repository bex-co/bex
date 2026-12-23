import type { ObservableQuery } from "@apollo/client";

/**
 * Mutation options that re-read the named mounted queries and wait for them,
 * so the busy state ends on fresh data. A read that fails never fails the
 * write: `awaitRefetchQueries` alone rejects the mutation when a query with
 * `errorPolicy: "none"` (`useKeptAnswer`'s) cannot refetch, and the page would
 * say a committed write failed (w39/m1).
 */
export function refetchAfterWrite(queries: string[]) {
  return {
    refetchQueries: queries,
    awaitRefetchQueries: true,
    onQueryUpdated: async (query: ObservableQuery) => {
      // Apollo also asks about each query whose cached answer the write
      // changed; those only re-render.
      if (!query.queryName || !queries.includes(query.queryName)) return;
      try {
        await query.refetch().retain();
      } catch {
        // The query reports its own failure.
      }
    },
  };
}
