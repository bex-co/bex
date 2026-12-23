import { useCallback, useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { KeyValueDocument } from "@/graphql/definitions";
import {
  eagerRefetch,
  skipPollWhenHidden,
  useConvergingPoll,
} from "@/common/lib/polling";
import { toKeyValueView, isConverging } from "@/features/keyvalue/lib/status";
import type { KeyValueView } from "@/features/keyvalue/types";

export interface UseKeyValueResult {
  keyValue: KeyValueView | null;
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-read the store now (used after a lifecycle verb converges the state). */
  refetch: () => void;
}

/**
 * Reads bex-api's `keyValue(id)` query for the detail page. Polls fast while the
 * row is still provisioning (or not yet loaded) so the header converges to
 * Available on its own, then at the baseline cadence — and that refresh also
 * carries the persistence mode and eviction policy the configuration editors
 * observe (w4/m226). Connection info is NOT fetched here — it's revealed on
 * demand from the detail page (docs/ADR021-keyvalue-management.md).
 */
export function useKeyValue(
  id: string,
  {
    poll = true,
  }: {
    /**
     * Pass `false` on a secondary consumer (the topbar breadcrumb) mounted
     * beside the page that owns polling: it reads the same cached query, and a
     * second timer would drift into its own round trips.
     */
    poll?: boolean;
  } = {},
): UseKeyValueResult {
  const { data, loading, error, stale, refetch, startPolling, stopPolling } =
    useKeptAnswer(
      useQuery(KeyValueDocument, {
        variables: { id },
        fetchPolicy: "cache-first",
        errorPolicy: "none",
        skipPollAttempt: skipPollWhenHidden,
      }),
    );

  const keyValue = useMemo(
    () => (data?.keyValue ? toKeyValueView(data.keyValue) : null),
    [data],
  );

  // Poll fast until we know the store is settled: while it hasn't loaded yet,
  // or while it's still creating. Once available/unavailable, fall back to the
  // baseline cadence so out-of-band changes still show up.
  useConvergingPoll(
    startPolling,
    stopPolling,
    keyValue ? isConverging(keyValue) : true,
    poll,
  );

  // Stable, so the detail layout's memoized context holds (w36/m1148).
  const refetchNow = useCallback(
    () => eagerRefetch(startPolling, refetch),
    [startPolling, refetch],
  );

  return {
    keyValue,
    loading,
    error,
    stale,
    refetch: refetchNow,
  };
}
