import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { EnvGroupScopeIndexDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  mapPlacement,
  type WorkspacePlacement,
} from "@/features/environments/lib/workspace-placement";

export interface UseWorkspacePlacementResult {
  /** Null until it has been read; a failed later read keeps the last one. */
  placement: WorkspacePlacement | null;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
}

/**
 * Where each of the workspace's resources is. It follows the cache, so every
 * move and every other read of an environment updates it. A row menu reads it
 * `cache-first`, so opening one costs no request once it has been read: the
 * move itself reads where everything is before it writes.
 */
export function useWorkspacePlacement(
  fetchPolicy: "cache-and-network" | "cache-first" = "cache-and-network",
): UseWorkspacePlacementResult {
  const { currentWorkspaceId } = useWorkspace();
  const ownerId = currentWorkspaceId ?? "";
  const { data, error, refetch } = useQuery(EnvGroupScopeIndexDocument, {
    variables: { ownerId },
    skip: !currentWorkspaceId,
    fetchPolicy,
  });
  const placement = useMemo(() => mapPlacement(data, ownerId), [data, ownerId]);
  return { placement, error, refetch };
}
