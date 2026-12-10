import { useQuery } from "@apollo/client/react";
import { ServerVerifiedDomainsDocument } from "@/graphql/definitions";

/**
 * A service's verified domains: its platform subdomain and verified custom
 * domains, read as Render's Logs page reads them (`ServerVerifiedDomains`,
 * `cache-and-network`). The Request host filter's example names them
 * whatever traffic the window holds (w4/817). Undefined until the read
 * answers, and when it fails.
 */
export function useVerifiedDomains(
  id: string,
  { skip = false }: { skip?: boolean } = {},
): readonly string[] | undefined {
  const { data } = useQuery(ServerVerifiedDomainsDocument, {
    variables: { id },
    skip,
    fetchPolicy: "cache-and-network",
  });
  return data?.server?.verifiedDomains;
}
