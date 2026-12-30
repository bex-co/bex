import { useCallback, useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  EnvGroupDocument,
  EnvGroupsDocument,
  type EnvGroupQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { listFetchPolicy, type RefreshOption } from "@/common/lib/fetch-policy";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { EnvVarKey, SecretFileName } from "@/features/services/types";
import { compareEnvName } from "@/features/services/lib/env-sort";

type RawGroup = NonNullable<EnvGroupQuery["envGroup"]>;

/** Maps bex-api's deeply nullable EnvGroup wire shape to the UI view. */
export function mapEnvGroup(
  raw: RawGroup | null | undefined,
): EnvGroupView | null {
  if (!raw?.id || !raw.name) return null;
  return {
    id: raw.id,
    name: raw.name,
    ownerId: raw.ownerId ?? null,
    environmentId: raw.environmentId || null,
    createdAt: raw.createdAt ?? null,
    updatedAt: raw.updatedAt ?? null,
    revision: raw.revision ?? null,
    availability:
      raw.availability === "busy" || raw.availability === "repair_required"
        ? raw.availability
        : null,
    serviceLinks: (raw.serviceLinks ?? []).filter(
      (serviceId): serviceId is string => serviceId != null,
    ),
    envVarKeys: (raw.envVars ?? [])
      .map((variable) => variable?.key)
      .filter((key): key is string => key != null)
      .sort(compareEnvName),
    secretFileNames: (raw.secretFiles ?? [])
      .map((file) => file?.name)
      .filter((name): name is string => name != null)
      .sort(compareEnvName),
  };
}

function mapEnvGroups(
  raw: Array<RawGroup | null> | null | undefined,
): EnvGroupView[] {
  return (raw ?? [])
    .map((group) => mapEnvGroup(group))
    .filter((group): group is EnvGroupView => group != null);
}

export interface UseEnvGroupsResult {
  groups: EnvGroupView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  refetch: () => Promise<EnvGroupView[]>;
}

/**
 * Reads every environment group in the switcher-selected workspace (w6/m24):
 * skipped until the selection resolves to an id, mirroring useApiKeys/useServices.
 * `poll: false` reads once, for a form that re-reads when its picker opens.
 * `enabled: false` reads nothing.
 */
export function useEnvGroups({
  poll = true,
  refresh = false,
  enabled = true,
}: {
  poll?: boolean;
  enabled?: boolean;
} & RefreshOption = {}): UseEnvGroupsResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(EnvGroupsDocument, {
      variables: { ownerId: currentWorkspaceId },
      skip: !resolved || !enabled,
      fetchPolicy: listFetchPolicy(refresh),
      errorPolicy: "none",
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const refetchGroups = useCallback(async () => {
    const result = await refetch();
    return mapEnvGroups(result.data?.envGroups);
  }, [refetch]);

  // One array per answer, so a consumer's memo over it holds across renders.
  const groups = useMemo(() => mapEnvGroups(data?.envGroups), [data]);

  return {
    groups,
    // A mount over a warm cache reports `loading` with the cached result
    // present (polls no longer do, w1/m153). Keep rendering that result —
    // especially the empty list after a delete — and reserve the page skeleton
    // for the true first load.
    loading: !resolved || (loading && data === undefined),
    error,
    stale,
    refetch: refetchGroups,
  };
}

export interface UseEnvGroupResult {
  group: EnvGroupView | null;
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  refetch: () => Promise<EnvGroupView | null>;
}

/** Reads one group by id, including keys/names and linked service ids. */
export function useEnvGroup(
  id: string,
  { poll = true }: { poll?: boolean } = {},
): UseEnvGroupResult {
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(EnvGroupDocument, {
      variables: { id },
      fetchPolicy: "cache-first",
      errorPolicy: "none",
      // The topbar reads with poll off: it follows the page's polled cache.
      pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const refetchGroup = useCallback(async () => {
    const result = await refetch();
    return mapEnvGroup(result.data?.envGroup);
  }, [refetch]);

  return {
    group: mapEnvGroup(data?.envGroup),
    // First-load only (w1/m153): the detail page's editors disable their
    // controls and swap rows for a skeleton on this flag.
    loading: loading && data === undefined,
    error,
    stale,
    refetch: refetchGroup,
  };
}

export function envVarKeys(group: EnvGroupView | null): EnvVarKey[] {
  return [...(group?.envVarKeys ?? [])]
    .sort(compareEnvName)
    .map((key) => ({ id: key, key }));
}

export function secretFileNames(group: EnvGroupView | null): SecretFileName[] {
  return [...(group?.secretFileNames ?? [])]
    .sort(compareEnvName)
    .map((name) => ({ id: name, name }));
}
