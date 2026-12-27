import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { listFetchPolicy, type RefreshOption } from "@/common/lib/fetch-policy";
import { DatabasesDocument } from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { toDatabaseViews } from "@/features/databases/lib/status";
import type { DatabaseView } from "@/features/databases/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface UseDatabasesResult {
  databases: DatabaseView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-run the query (fire-and-forget; callers refresh the list after a write). */
  refetch: () => Promise<unknown>;
  /** Begin Apollo polling at the given cadence (while a row is still creating). */
  startPolling: (ms: number) => void;
  stopPolling: () => void;
}

/**
 * Reads bex-api's `databases` query and maps each Render-shaped `Database` onto
 * a normalized DatabaseView. Presentation only — the list is the operator's real
 * Database CRs (docs/ADR006-bex-api.md §Managed Postgres); mirrors `useServices`.
 * Scoped to the switcher's selected workspace (w6/m3) — see useServices.
 */
export function useDatabases({
  poll = true,
  refresh = false,
}: RefreshOption & {
  /** Poll for out-of-band changes (default `true`); a secondary reader that
   *  mounts beside a polling one passes `false`, as `useServices` takes it. */
  poll?: boolean;
} = {}): UseDatabasesResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, stale, refetch, startPolling, stopPolling } =
    useKeptAnswer(
      useQuery(DatabasesDocument, {
        variables: { ownerId: currentWorkspaceId },
        skip: !resolved,
        fetchPolicy: listFetchPolicy(refresh),
        errorPolicy: "none",
        pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
        skipPollAttempt: skipPollWhenHidden,
      }),
    );

  const databases = useMemo(() => toDatabaseViews(data?.databases), [data]);

  return {
    databases,
    // A refresh keeps the rows it has: only the first read is loading.
    loading: !resolved || (loading && data === undefined),
    error,
    stale,
    refetch,
    startPolling,
    stopPolling,
  };
}
