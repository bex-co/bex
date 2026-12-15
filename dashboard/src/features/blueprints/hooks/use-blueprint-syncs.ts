import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useApolloClient, useQuery } from "@apollo/client/react";
import { toast } from "sonner";
import { BlueprintSyncsDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { useBlueprintSyncWatch } from "./use-blueprint-sync-watch";
import type { BlueprintSyncView } from "@/features/blueprints/types";
import { toBlueprintSyncView } from "@/features/blueprints/lib/views";
import { isApplyingSyncState } from "@/features/blueprints/lib/sync-state";
import { isNotFoundError, isForbiddenError } from "@/common/lib/graphql-error";
import { nonNull } from "@/common/lib/non-null";

/** Render reads a Blueprint's syncs 20 at a time. */
export const BLUEPRINT_SYNCS_PAGE_SIZE = 20;

export interface UseBlueprintSyncsResult {
  syncs: BlueprintSyncView[];
  loading: boolean;
  loadingMore: boolean;
  loadMoreError: boolean;
  error: Error | undefined;
  hasMore: boolean;
  loadMore: () => void;
}

function toRows(
  raw: ReadonlyArray<Parameters<typeof toBlueprintSyncView>[0] | null> | null,
) {
  return (raw ?? []).filter(nonNull).map(toBlueprintSyncView);
}

interface Pages {
  rows: BlueprintSyncView[];
  hasMore: boolean;
}
interface History extends Pages {
  key: string;
  head: BlueprintSyncView[];
  older?: Pages;
  moreState?: "loading" | "error";
}

// Retain the rows displaced below a refreshed page. Approval can move an
// existing id to the top. Only the current head can contain a waiting plan.
function reconcile(
  next: History,
  previous?: Pages & { older?: Pages },
): History {
  if (!next.hasMore || !previous?.rows.length) return next;
  const boundary = previous.rows.findIndex(
    (row) => row.id === next.rows.at(-1)?.id,
  );
  if (boundary < 0) {
    // Missed a whole page. Keep the old tail out of view and load the
    // intervening pages until the first overlap, not the end of history.
    return {
      ...next,
      older: previous.older ?? {
        rows: previous.rows,
        hasMore: previous.hasMore,
      },
    };
  }
  const seen = new Set(next.rows.map((row) => row.id));
  const tail = previous.rows
    .slice(boundary + 1)
    .filter((row) => row.state !== "created" && !seen.has(row.id));
  return {
    ...next,
    rows: [...next.rows, ...tail],
    older: previous.older,
    hasMore: previous.hasMore,
  };
}

// Resources needs only the newest sync. It never retains or requests older pages.
export function useBlueprintSyncHead(
  blueprintId: string,
  ownerId?: string | null,
) {
  const query = useQuery(BlueprintSyncsDocument, {
    variables: {
      id: blueprintId,
      limit: BLUEPRINT_SYNCS_PAGE_SIZE,
      ...(ownerId ? { ownerId } : {}),
    },
    fetchPolicy: "no-cache",
    errorPolicy: "all",
    skipPollAttempt: skipPollWhenHidden,
  });
  const { data, loading, error } = query;
  const head = useMemo(() => toRows(data?.blueprintSyncs ?? null), [data]);
  useBlueprintSyncWatch(
    query,
    blueprintId,
    ownerId,
    undefined,
    !!data?.blueprintSyncs,
    head.some((s) => isApplyingSyncState(s.state)),
  );
  return { syncs: head, loading, error, available: !!data?.blueprintSyncs };
}

export function useBlueprintSyncs(
  blueprintId: string,
  ownerId?: string | null,
): UseBlueprintSyncsResult {
  const { t } = useTranslations();
  const client = useApolloClient();
  const {
    syncs: head,
    loading,
    error,
    available,
  } = useBlueprintSyncHead(blueprintId, ownerId);
  const key = JSON.stringify([ownerId, blueprintId]);
  const initial = {
    key,
    head,
    rows: head,
    hasMore: head.length === BLUEPRINT_SYNCS_PAGE_SIZE,
  };
  const [history, setHistory] = useState<History>(initial);
  // Do not render a previous snapshot during an outage. Keep its tail
  // for recovery only in the original scope, and discard it on a refusal.
  if (history.key !== key) {
    setHistory(initial);
  } else if (
    history.head !== head &&
    (available || isNotFoundError(error) || isForbiddenError(error))
  ) {
    const next = reconcile(initial, history);
    if (next.rows.at(-1)?.id === history.rows.at(-1)?.id)
      next.moreState = history.moreState;
    setHistory(next);
  } else if (!available && history.moreState) {
    setHistory({ ...history, moreState: undefined });
  }
  const {
    rows: syncs,
    hasMore,
    older,
  } = available ? history : { ...initial, older: undefined };
  const cursor = syncs.at(-1)?.id;
  const loadingMore = history.moreState === "loading";
  const loadMoreError = history.moreState === "error";
  const pending = useRef<AbortController | null>(null);
  useEffect(() => {
    return () => {
      pending.current?.abort();
      pending.current = null;
    };
  }, [key, cursor]);
  const loadMore = useCallback(() => {
    if (!cursor || pending.current || !hasMore) return;
    const request = new AbortController();
    pending.current = request;
    setHistory((prev) => ({ ...prev, moreState: "loading" }));
    void (async () => {
      try {
        const result = await client.query({
          query: BlueprintSyncsDocument,
          variables: {
            id: blueprintId,
            cursor,
            limit: BLUEPRINT_SYNCS_PAGE_SIZE,
            ...(ownerId ? { ownerId } : {}),
          },
          fetchPolicy: "no-cache",
          context: { fetchOptions: { signal: request.signal } },
        });
        if (request.signal.aborted) return;
        if (!result.data?.blueprintSyncs) throw result.error;
        const page = toRows(result.data.blueprintSyncs);
        setHistory((prev) => {
          if (prev.key !== key || prev.rows.at(-1)?.id !== cursor) return prev;
          const seen = new Set(prev.rows.map((row) => row.id));
          const added = page.filter((row) => !seen.has(row.id));
          const more =
            page.length === BLUEPRINT_SYNCS_PAGE_SIZE && added.length > 0;
          return reconcile(
            {
              key,
              head: prev.head,
              rows: [...prev.rows, ...added],
              hasMore: more,
            },
            prev.older,
          );
        });
      } catch {
        if (request.signal.aborted) return;
        setHistory((prev) => ({ ...prev, moreState: "error" }));
        toast.error(t("blueprints.syncsLoadMoreError"));
      } finally {
        if (pending.current === request) {
          pending.current = null;
        }
      }
    })();
  }, [client, blueprintId, ownerId, key, cursor, hasMore, t]);
  useEffect(() => {
    if (older && !loadMoreError) loadMore();
  }, [older, loadMore, loadMoreError]);
  return {
    syncs,
    loading: loading && syncs.length === 0,
    loadingMore,
    loadMoreError,
    error,
    hasMore,
    loadMore,
  };
}
