import type { ApolloClient } from "@apollo/client";
import { ServerDocument } from "@/graphql/definitions";

/**
 * Reads a service again after a committed write (w4/276), following the rename
 * ordering in use-rename-project: settle this service's in-flight Server reads first —
 * refetchQueries dedupes onto a read already in flight, and each result is
 * settled on its own because the aggregate rejects on the first failure
 * while others may still be writing the pre-save snapshot — and only then
 * re-read by id. queryDeduplication:false keeps that last read from joining
 * an older in-flight one. Whatever it returns is authoritative, including a
 * newer configuration another actor saved in the meantime.
 */
export async function refreshServer(client: ApolloClient, id: string) {
  const reads = client.refetchQueries({
    include: [ServerDocument],
    onQueryUpdated: (query) =>
      query.variables.id === id && query.getCurrentResult().loading,
  });
  reads.catch(() => undefined); // each result is settled below
  await Promise.allSettled(reads.results);
  await client.query({
    query: ServerDocument,
    variables: { id },
    fetchPolicy: "network-only",
    context: { queryDeduplication: false },
  });
}
