import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { WorkspaceMembersDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface SelfSubjects {
  /** The caller's identity ids, empty until the roster resolves (fail-closed). */
  subjects: ReadonlySet<string>;
  /** True while the roster has not answered yet. */
  resolving: boolean;
}

/**
 * Who the caller is in the selected workspace: the user id of their own
 * roster row, which a resource's `createdBy` (a `usr-` id on every surface,
 * w9/m1015-m1019) is matched against to tell the caller's own automations and
 * API keys.
 */
export function useSelfSubjects(enabled = true): SelfSubjects {
  const { currentWorkspaceId } = useWorkspace();
  const { data, loading } = useQuery(WorkspaceMembersDocument, {
    variables: { workspaceId: currentWorkspaceId ?? "" },
    skip: !enabled || !currentWorkspaceId,
    fetchPolicy: "cache-first",
    errorPolicy: "all",
  });
  return useMemo(() => {
    const self = (data?.workspaceMembers ?? []).find((m) => m?.isSelf);
    return {
      subjects: new Set(self?.userId ? [self.userId] : []),
      resolving: loading && data == null,
    };
  }, [data, loading]);
}
