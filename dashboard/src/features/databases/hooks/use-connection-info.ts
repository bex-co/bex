import type { ApolloClient } from "@apollo/client";
import { DatabaseConnectionInfoDocument } from "@/graphql/definitions";
import type { ConnectionInfoView } from "@/features/databases/types";
import {
  useConnectionReveal,
  type ConnectionReveal,
} from "@/features/capabilities/hooks/use-connection-reveal";

export type UseConnectionInfoResult = ConnectionReveal<ConnectionInfoView>;

// `no-cache` so a reveal is always fresh and its password never enters Apollo's
// cache; `errorPolicy: none` so an authz/not-provisioned error surfaces to the
// panel (docs/ADR006-bex-api.md: connection-info requires the sensitive-read
// scope and 404s until CNPG has generated the Secret).
export async function fetchConnectionInfo(
  client: ApolloClient,
  id: string,
): Promise<ConnectionInfoView> {
  const res = await client.query({
    query: DatabaseConnectionInfoDocument,
    variables: { id },
    fetchPolicy: "no-cache",
    errorPolicy: "none",
  });
  const ci = res.data?.databaseConnectionInfo;
  return {
    password: ci?.password ?? "",
    internalConnectionString: ci?.internalConnectionString ?? "",
    externalConnectionString: ci?.externalConnectionString ?? "",
    psqlCommand: ci?.psqlCommand ?? "",
    serverCaCertificate: ci?.serverCaCertificate ?? "",
    externalCertificate: ci?.externalCertificate ?? "",
    internalConnectionPoolString: ci?.internalConnectionPoolString ?? "",
    externalConnectionPoolString: ci?.externalConnectionPoolString ?? "",
    replicaConnectionPoolStrings: (
      ci?.readReplicaConnectionStrings ?? []
    ).flatMap((r) =>
      r?.internalConnectionPoolString || r?.externalConnectionPoolString
        ? [
            {
              name: r.name ?? "",
              internal: r.internalConnectionPoolString ?? "",
              external: r.externalConnectionPoolString ?? "",
            },
          ]
        : [],
    ),
    readReplicaConnectionStrings: (
      ci?.readReplicaConnectionStrings ?? []
    ).flatMap((r) =>
      r?.name && (r.internalConnectionString || r.externalConnectionString)
        ? [
            {
              name: r.name,
              internalConnectionString: r.internalConnectionString || null,
              externalConnectionString: r.externalConnectionString || null,
            },
          ]
        : [],
    ),
  };
}

/** A database's connection info and password, fetched only on Reveal. */
export function useConnectionInfo(id: string): UseConnectionInfoResult {
  return useConnectionReveal(id, fetchConnectionInfo);
}
