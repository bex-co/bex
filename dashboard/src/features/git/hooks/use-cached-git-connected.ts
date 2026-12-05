import { useQuery } from "@apollo/client/react";
import { GitConnectionsDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * Whether the workspace holds a GitHub connection, from the cache only, for
 * the create pages' loading frames (w1/189): `undefined` until their loader's
 * `GitConnections` read lands (`prefetchCreatePage`), then whether it listed
 * any. The frame never fetches; the cache-only watch draws it again when the
 * loader's read arrives.
 */
export function useCachedGitConnected(): boolean | undefined {
  const { currentWorkspaceId } = useWorkspace();
  const { data } = useQuery(GitConnectionsDocument, {
    variables: { ownerId: currentWorkspaceId },
    skip: currentWorkspaceId == null,
    fetchPolicy: "cache-only",
  });
  const rows = data?.gitConnections;
  return rows ? rows.length > 0 : undefined;
}
