import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  AccountApiKeysDocument,
  ApiKeysDocument,
  type ApiKeysQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { isPermissionLevel } from "@/features/api-keys/lib/permissions";
import type { ApiKeyView } from "@/features/api-keys/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

// Derived from the generated query so new fields can't drift from the schema.
type RawKey = Omit<
  NonNullable<NonNullable<ApiKeysQuery["apiKeys"]>[number]>,
  "__typename"
>;

function toApiKeyView(
  key: RawKey | null,
  workspaceId: string,
  workspaceName: string,
): ApiKeyView[] {
  if (!key?.id) return [];
  return [
    {
      id: key.id,
      name: key.name ?? "",
      workspaceId,
      workspaceName,
      createdAt: key.createdAt,
      createdBy: key.createdBy,
      lastUsedAt: key.lastUsedAt,
      permissions: {
        all: key.permissions.all,
        grants: key.permissions.grants.flatMap(({ permission, level }) =>
          isPermissionLevel(level) ? [{ permission, level }] : [],
        ),
      },
    },
  ];
}

export interface UseApiKeysResult {
  keys: ApiKeyView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-run the list query (callers refresh after mint/revoke). */
  refetch: () => Promise<unknown>;
}

/** Reads personal account metadata or the current workspace's Admin list. */
export function useApiKeys(allMembers = false): UseApiKeysResult {
  const { currentWorkspaceId, currentWorkspace } = useWorkspace();
  const workspaceName = currentWorkspace?.name ?? "";
  const personal = useKeptAnswer(
    useQuery(AccountApiKeysDocument, {
      ...listOptions,
      skip: allMembers,
    }),
  );
  const workspace = useKeptAnswer(
    useQuery(ApiKeysDocument, {
      ...listOptions,
      variables: { ownerId: currentWorkspaceId, allMembers: true },
      skip: !allMembers || currentWorkspaceId == null,
    }),
  );
  const personalKeys = personal.data?.accountApiKeys;
  const workspaceKeys = workspace.data?.apiKeys;
  const keys = useMemo(
    () =>
      allMembers
        ? (workspaceKeys ?? []).flatMap((key) =>
            toApiKeyView(key, currentWorkspaceId ?? "", workspaceName),
          )
        : (personalKeys ?? []).flatMap(
            ({ apiKey, workspaceId, workspaceName }) =>
              toApiKeyView(apiKey, workspaceId, workspaceName),
          ),
    [
      allMembers,
      currentWorkspaceId,
      personalKeys,
      workspaceKeys,
      workspaceName,
    ],
  );
  const { loading, error, stale, refetch } = allMembers ? workspace : personal;
  return {
    keys,
    loading: (allMembers && currentWorkspaceId == null) || loading,
    error,
    stale,
    refetch,
  };
}

const listOptions = {
  fetchPolicy: "cache-and-network",
  errorPolicy: "none",
  pollInterval: RESOURCE_POLL_INTERVAL_MS,
  skipPollAttempt: skipPollWhenHidden,
} as const;
