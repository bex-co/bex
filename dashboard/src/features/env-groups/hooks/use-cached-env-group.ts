import { useQuery } from "@apollo/client/react";
import { EnvGroupsDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { mapEnvGroup } from "@/features/env-groups/hooks/use-env-groups";
import type { EnvGroupView } from "@/features/env-groups/types";

/**
 * The group as the Environment Groups list in Apollo's cache has it (w1/214).
 * The list drew the group's row before a hover or a click opened it, so the
 * group's loading frame draws as many variables, secret files and linked
 * services. Null while no list read has named the group. Cache only: the
 * frame never fetches, and the watch draws it again if the list lands.
 */
export function useCachedEnvGroup(groupId: string): EnvGroupView | null {
  const { currentWorkspaceId } = useWorkspace();
  const { data } = useQuery(EnvGroupsDocument, {
    variables: { ownerId: currentWorkspaceId },
    skip: currentWorkspaceId == null,
    fetchPolicy: "cache-only",
  });
  return mapEnvGroup(data?.envGroups?.find((group) => group?.id === groupId));
}
