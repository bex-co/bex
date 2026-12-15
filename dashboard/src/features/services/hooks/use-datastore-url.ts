import { useQuery } from "@apollo/client/react";
import type { ApolloClient } from "@apollo/client";
import {
  DatabaseConnectionInfoDocument,
  DatastoreUrlOptionsDocument,
  KeyValueConnectionInfoDocument,
} from "@/graphql/definitions";
import type { DatastoreUrlOptionsQuery } from "@/graphql/definitions";
import type { DatastoreOption } from "@/features/services/lib/datastore-url";

/**
 * The lists the Datastore URL picker filters (w4/m1190), read while it is
 * open, from the network each time it opens: Render's picker reads
 * `servicesForOwnerToLinkSearch` with `cache-and-network`.
 */
export function useDatastoreUrlSources(ownerId: string): {
  data: DatastoreUrlOptionsQuery | undefined;
  loading: boolean;
} {
  const { data, loading } = useQuery(DatastoreUrlOptionsDocument, {
    variables: { ownerId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  return { data, loading: loading && !data };
}

/**
 * A chosen datastore's Internal or External URL, read once through the
 * connection-info read its own page's Reveal uses, which bex-api authorizes
 * and records as Render's ViewConnectionInfoEvent (w4/m321, w4/m594).
 * `no-cache` keeps the password-bearing answer out of the Apollo cache. A
 * missing URL reads as "", as Render's editor adds it.
 */
export async function readDatastoreUrl(
  client: ApolloClient,
  read: Pick<DatastoreOption, "kind" | "sourceId" | "replicaName" | "internal">,
): Promise<string> {
  const pick = (
    strings:
      | {
          internalConnectionString?: string | null;
          externalConnectionString?: string | null;
        }
      | null
      | undefined,
  ) =>
    (read.internal
      ? strings?.internalConnectionString
      : strings?.externalConnectionString) ?? "";
  if (read.kind === "keyvalue") {
    const res = await client.query({
      query: KeyValueConnectionInfoDocument,
      variables: { id: read.sourceId },
      fetchPolicy: "no-cache",
      errorPolicy: "none",
    });
    return pick(res.data?.keyValueConnectionInfo);
  }
  const res = await client.query({
    query: DatabaseConnectionInfoDocument,
    variables: { id: read.sourceId },
    fetchPolicy: "no-cache",
    errorPolicy: "none",
  });
  const info = res.data?.databaseConnectionInfo;
  return pick(
    read.replicaName == null
      ? info
      : info?.readReplicaConnectionStrings?.find(
          (replica) => replica?.name === read.replicaName,
        ),
  );
}
