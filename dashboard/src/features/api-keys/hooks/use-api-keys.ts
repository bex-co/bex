import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import {
  AccountApiKeysDocument,
  type AccountApiKeysQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { isPermissionLevel } from "@/features/api-keys/lib/permissions";
import type { ApiKeyView } from "@/features/api-keys/types";

function toApiKeyView({
  apiKey: key,
  workspaceId,
  workspaceName,
}: AccountApiKeysQuery["accountApiKeys"][number]): ApiKeyView[] {
  if (!key.id) return [];
  return [
    {
      id: key.id,
      name: key.name ?? "",
      workspaceId,
      workspaceName,
      createdAt: key.createdAt,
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

/**
 * The API keys the caller created, across their workspaces, whatever their
 * role: as on Render's Account Settings, no one reads another member's.
 */
export function useApiKeys(): UseApiKeysResult {
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(AccountApiKeysDocument, {
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const accountKeys = data?.accountApiKeys;
  const keys = useMemo(
    () => (accountKeys ?? []).flatMap(toApiKeyView),
    [accountKeys],
  );
  return { keys, loading, error, stale, refetch };
}
