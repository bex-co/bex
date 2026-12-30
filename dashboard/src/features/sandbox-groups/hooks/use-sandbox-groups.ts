import { useMemo } from "react";
import { useFragment, useQuery } from "@apollo/client/react";
import {
  SandboxGroupDocument,
  SandboxGroupFieldsFragmentDoc,
  SandboxGroupsDocument,
  type SandboxGroupQuery,
  type SandboxGroupsQuery,
} from "@/graphql/definitions";
import { isSandboxGroupNotFoundError } from "@/common/lib/graphql-error";
import {
  PRIMED_FETCH_POLICY,
  workspaceReadPolicy,
  type PrimedOption,
} from "@/common/lib/fetch-policy";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export type SandboxGroupItem = NonNullable<
  NonNullable<SandboxGroupsQuery["sandboxGroups"]>[number]
>;

export type SandboxGroupDetail = NonNullable<SandboxGroupQuery["sandboxGroup"]>;

/**
 * The workspace's sandbox groups. `primed` on the pages whose route loader
 * reads them (Sandbox Groups and the Overview), which then mount from that
 * read; a project's environment cards read them afresh. Nothing is read while
 * `enabled` is false.
 */
export function useSandboxGroups({
  primed = false,
  enabled = true,
}: PrimedOption & { enabled?: boolean } = {}) {
  const { currentWorkspaceId } = useWorkspace();
  const { data, loading, error, refetch } = useQuery(SandboxGroupsDocument, {
    variables: { ownerId: currentWorkspaceId ?? undefined },
    skip: currentWorkspaceId == null || !enabled,
    ...workspaceReadPolicy(primed),
    errorPolicy: "all",
  });

  // Memoized: the project page's environment cards derive their rows from it.
  const groups = useMemo(
    () =>
      (data?.sandboxGroups ?? []).filter(
        (g): g is SandboxGroupItem => g != null,
      ),
    [data],
  );

  return {
    groups,
    // Gate initial loading on having no data yet so background refetches never
    // unmount open dialogs or lose form drafts.
    loading: (loading && data === undefined) || currentWorkspaceId == null,
    error,
    refetch,
  };
}

/**
 * A group by id alone, as the other resource pages read theirs: bex-api
 * answers it from whichever of the caller's workspaces holds it, and its
 * `ownerId` is what the page adopts as the selection (w1/227). Naming the
 * selected workspace answered a group of the caller's other workspace as not
 * found. Every reader sits under the group's layout, whose loader reads the
 * same group on every entry, so it mounts from that read.
 */
export function useSandboxGroup(id: string) {
  const { data, loading, error, refetch } = useQuery(SandboxGroupDocument, {
    variables: { id },
    skip: !id,
    fetchPolicy: PRIMED_FETCH_POLICY,
    errorPolicy: "all",
  });

  return {
    group: data?.sandboxGroup ?? null,
    loading: loading && data === undefined,
    error,
    notFound: isSandboxGroupNotFoundError(error),
    refetch,
  };
}

/**
 * A group's name and Default as the cache already holds them, without a
 * request: a group opened from the Sandbox Groups list (or a project's
 * environment cards) is cached under its id whichever read wrote it, so the
 * page's frame lays the ready header out from it and wraps where the ready
 * header does (w1/245). Null while no read has named the group: the frame
 * then reserves a one-line header.
 */
export function useCachedSandboxGroup(id: string) {
  const { data } = useFragment({
    fragment: SandboxGroupFieldsFragmentDoc,
    from: id ? { __typename: "SandboxGroup", id } : null,
  });
  const name = data?.name;
  return name?.trim() ? { name, isDefault: data?.isDefault === true } : null;
}
