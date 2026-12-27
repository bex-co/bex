import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { listFetchPolicy, type RefreshOption } from "@/common/lib/fetch-policy";
import { KeyValuesDocument } from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { toKeyValueViews } from "@/features/keyvalue/lib/status";
import type { KeyValueView } from "@/features/keyvalue/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface UseKeyValuesResult {
  keyValues: KeyValueView[];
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
 * Reads bex-api's `keyValues` query and maps each Render-shaped `KeyValue` onto
 * a normalized KeyValueView. Presentation only — the list is the operator's real
 * KeyValue CRs (docs/ADR021-keyvalue-management.md); mirrors `useDatabases`.
 * Scoped to the switcher's selected workspace (w6/m14) — the create side already
 * writes into it, so the list has to read from it too, or a store created in
 * workspace B lands in a list showing every workspace's stores. Skipped until
 * the selection resolves, exactly like useServices/useDatabases.
 */
export function useKeyValues({
  poll = true,
  refresh = false,
}: RefreshOption & {
  /** Poll for out-of-band changes (default `true`); a secondary reader that
   *  mounts beside a polling one passes `false`, as `useServices` takes it. */
  poll?: boolean;
} = {}): UseKeyValuesResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error, stale, refetch, startPolling, stopPolling } =
    useKeptAnswer(
      useQuery(KeyValuesDocument, {
        variables: { ownerId: currentWorkspaceId },
        skip: !resolved,
        fetchPolicy: listFetchPolicy(refresh),
        errorPolicy: "none",
        pollInterval: poll ? RESOURCE_POLL_INTERVAL_MS : 0,
        skipPollAttempt: skipPollWhenHidden,
      }),
    );

  const keyValues = useMemo(() => toKeyValueViews(data?.keyValues), [data]);

  return {
    keyValues,
    // A refresh keeps the rows it has: only the first read is loading.
    loading: !resolved || (loading && data === undefined),
    error,
    stale,
    refetch,
    startPolling,
    stopPolling,
  };
}
