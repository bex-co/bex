import { useQuery } from "@apollo/client/react";
import { ServicesDocument } from "@/graphql/definitions";
import { toServiceViews } from "@/features/services/lib/status";
import type { ServiceView } from "@/features/services/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { isLinkableServiceType } from "@/features/build-sources/lib/create-build-source-input";

/**
 * The services New Build Source's Link Services card lists, from the
 * workspace's services list in Apollo's cache (w1/247): the route's loader
 * reads that list, so the page's loading frame draws the card's own rows.
 * Undefined until a read lands. Cache only: the frame never fetches, and the
 * watch draws it again when the loader's read arrives.
 */
export function useCachedLinkableServices(): ServiceView[] | undefined {
  const { currentWorkspaceId } = useWorkspace();
  const { data } = useQuery(ServicesDocument, {
    variables: { ownerId: currentWorkspaceId },
    skip: currentWorkspaceId == null,
    fetchPolicy: "cache-only",
  });
  if (!data?.services) return undefined;
  return toServiceViews(data.services).filter((service) =>
    isLinkableServiceType(service.type),
  );
}
