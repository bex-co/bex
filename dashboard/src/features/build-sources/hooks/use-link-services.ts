import { useCallback } from "react";
import { useMutation } from "@apollo/client/react";
import { relayableReason } from "@/common/lib/graphql-error";
import type { LinkServicesEntry } from "@/features/build-sources/lib/linkable-services";
import { LinkServicesToBuildSourceDocument } from "@/graphql/definitions";

/** What one Link services call answered. */
export interface LinkServicesOutcome {
  /** One entry per requested service, in request order; none when refused. */
  entries: LinkServicesEntry[];
  /**
   * Null when the call ran. Otherwise its refusal, through which nothing
   * linked: the server's reason, "" when it gave none worth showing.
   */
  error: string | null;
}

/**
 * Render's link-services-to-build-source (w2/m914): links the services to a
 * Build Source in one call, each on its own, and deploys the newly linked
 * ones with auto-deploy on from one shared build.
 */
export function useLinkServicesToBuildSource(): (
  buildSourceId: string,
  serviceIds: string[],
) => Promise<LinkServicesOutcome> {
  const [mutate] = useMutation(LinkServicesToBuildSourceDocument);
  return useCallback(
    async (buildSourceId, serviceIds) => {
      try {
        const { data } = await mutate({
          variables: { buildSourceId, serviceIds },
        });
        return {
          entries: data?.linkServicesToBuildSource.services ?? [],
          error: null,
        };
      } catch (err) {
        return { entries: [], error: relayableReason(err) };
      }
    },
    [mutate],
  );
}
