import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import {
  DeleteGroupSandboxSnapshotDocument,
  SandboxBuildSourcesDocument,
  SandboxDetailsDocument,
  SandboxEventsDocument,
  SandboxGroupSandboxesPageDocument,
  SandboxImageVersionDocument,
  SandboxImageVersionsDocument,
  SandboxSnapshotDetailsDocument,
  SandboxSnapshotsForGroupDocument,
  SandboxesForGroupDocument,
  SuspendGroupSandboxDocument,
  TerminateGroupSandboxDocument,
  type SandboxBuildSourcesQuery,
  type SandboxDetailsQuery,
  type SandboxEventsQuery,
  type SandboxListFieldsFragment,
  type SandboxSnapshotRowFieldsFragment,
} from "@/graphql/definitions";
import {
  isNotFoundError,
  refusalReason,
  isOutcomeUnknownError,
} from "@/common/lib/graphql-error";
import {
  FIRST_EVENT_PAGE,
  joinLoadedEvents,
  NO_LOADED_EVENTS,
  openedOn,
  withEarlierPage,
  type LoadedEvents,
} from "@/features/sandbox-group-pages/lib/event-pages";
import { everyShownInterval, skipPollWhenHidden } from "@/common/lib/polling";
import {
  rangeStart,
  isActiveSandbox,
  isEndedSandbox,
  newestCreatedFirst,
  type SandboxStatus,
  type TimeRange,
} from "@/features/sandbox-group-pages/lib/sandbox-view";

/**
 * The reads and writes of a sandbox group's pages (w1/m658). Render keeps
 * them live over subscriptions; bex polls instead: the Sandboxes list, its
 * summary and the running count every 5 s while live updates are on, an open
 * drawer every 5 s while its sandbox runs, and the Snapshots and Images
 * pages every 10 s while something on them is still settling.
 */

/** How often a live list and an open drawer re-read. */
export const LIVE_POLL_MS = 5_000;
/** How often the Snapshots and Images pages re-read while one settles. */
export const SETTLING_POLL_MS = 10_000;
/** Rows per page, as Render's list pages. */
export const PAGE_SIZE = 25;

export type SandboxRow = SandboxListFieldsFragment;
/** The drawer's sandbox: a row with what it has cost so far (w1/m759). */
export type SandboxDetail = NonNullable<SandboxDetailsQuery["sandbox"]>;
export type SnapshotRow = SandboxSnapshotRowFieldsFragment;
export type SandboxEventRow =
  SandboxEventsQuery["sandboxEvents"]["events"][number];
export type ImageSourceRow =
  SandboxBuildSourcesQuery["sandboxBuildSources"]["sources"][number];

/**
 * The start of the selected range, its "now" re-anchored every minute while
 * live, so a poll's question changes at most once a minute. A hidden tab
 * keeps its anchor (w36/m1148); showing it re-anchors only if a minute was
 * missed, so a brief alt-tab asks nothing new.
 */
function useRangeStart(range: TimeRange, live: boolean): string | undefined {
  const [anchor, setAnchor] = useState(() => Date.now());
  useEffect(() => {
    if (!live || range === "all") return;
    return everyShownInterval(() => setAnchor(Date.now()), 60_000);
  }, [live, range]);
  return rangeStart(range, anchor);
}

export interface GroupSandboxesQuery {
  groupId: string;
  ownerId: string;
  search: string;
  status: SandboxStatus | null;
  range: TimeRange;
  cursor: string | undefined;
  live: boolean;
}

/**
 * One page of the group's sandboxes, its run summary and running count: one
 * document, polled every 5 s while live. It is not cached (`no-cache`): its
 * range start moves every minute, and each start would keep an entry; the
 * last answer stays on screen while the next loads.
 */
export function useGroupSandboxes(q: GroupSandboxesQuery) {
  const createdAfter = useRangeStart(q.range, q.live);
  const query = useQuery(SandboxGroupSandboxesPageDocument, {
    variables: {
      id: q.groupId,
      ownerId: q.ownerId,
      endedAfter: createdAfter,
      input: {
        sandboxGroupId: q.groupId,
        ownerId: q.ownerId,
        statuses: q.status ? [q.status] : undefined,
        search: q.status ? undefined : q.search.trim() || undefined,
        createdAfter,
        cursor: q.cursor,
        limit: PAGE_SIZE,
      },
    },
    fetchPolicy: "no-cache",
    errorPolicy: "all",
    pollInterval: q.live ? LIVE_POLL_MS : 0,
    skipPollAttempt: skipPollWhenHidden,
  });
  const data = query.data ?? query.previousData;
  const page = data?.sandboxesForGroup;
  return {
    sandboxes: page?.sandboxes ?? [],
    cursor: page?.cursor ?? null,
    hasMore: page?.hasMore ?? false,
    // Loading only until the first answer: a poll never unmounts the rows.
    loading: query.loading && data === undefined,
    error: data === undefined ? query.error : undefined,
    runs: data?.sandboxGroupRuns ?? null,
    running: data?.sandboxGroup?.runningSandboxCount ?? null,
    refetch: query.refetch,
  };
}

/**
 * Runs one mutation per sandbox, each on its own, and resolves the ones that
 * failed with their errors, in the order they were asked. A refusal arrives
 * as a rejection, or beside the data under an error policy that keeps it.
 */
async function settleEach(
  ids: string[],
  run: (id: string) => Promise<{ error?: unknown }>,
): Promise<{ id: string; error: unknown }[]> {
  const results = await Promise.allSettled(ids.map(run));
  return results.flatMap((result, i) => {
    const error: unknown =
      result.status === "rejected" ? result.reason : result.value.error;
    return error ? [{ id: ids[i], error }] : [];
  });
}

/** What a round of terminations came to. */
export interface TerminateOutcome {
  /** How many bex-api did not accept. */
  failed: number;
  /** Whether none of those was refused: no answer came to say so in time. */
  unknown: boolean;
}

/** Terminates sandboxes, each on its own. */
export function useTerminateSandboxes(ownerId: string) {
  const [mutate] = useMutation(TerminateGroupSandboxDocument);
  const [pending, setPending] = useState(false);
  const terminate = useCallback(
    async (ids: string[]): Promise<TerminateOutcome> => {
      setPending(true);
      try {
        const failures = await settleEach(ids, (id) =>
          mutate({ variables: { id, ownerId } }),
        );
        return {
          failed: failures.length,
          unknown:
            failures.length > 0 &&
            failures.every(({ error }) => isOutcomeUnknownError(error)),
        };
      } finally {
        setPending(false);
      }
    },
    [mutate, ownerId],
  );
  return { terminate, pending };
}

/** What a round of suspensions came to. */
export interface SuspendOutcome {
  /** The ids bex-api did not accept, in the order they were asked. */
  failed: string[];
  /**
   * bex-api's reason for the first of them, or "" when it gave none worth
   * showing (a transport failure, the redacted internal error).
   */
  reason: string;
}

/**
 * Suspends sandboxes, each on its own (w3/m749): resolves the ids that
 * failed and why the first one did, as Render's dialog reports them.
 */
export function useSuspendSandboxes(ownerId: string) {
  const [mutate] = useMutation(SuspendGroupSandboxDocument);
  const [pending, setPending] = useState(false);
  const suspend = useCallback(
    async (ids: string[]): Promise<SuspendOutcome> => {
      setPending(true);
      try {
        const failures = await settleEach(ids, (id) =>
          mutate({ variables: { id, ownerId } }),
        );
        return {
          failed: failures.map((failure) => failure.id),
          reason: failures.length > 0 ? refusalReason(failures[0].error) : "",
        };
      } finally {
        setPending(false);
      }
    },
    [mutate, ownerId],
  );
  return { suspend, pending };
}

/**
 * An open sandbox drawer: the sandbox, polled until it ends (a suspended one
 * can still resume).
 */
export function useSandboxDetails(id: string, ownerId: string) {
  const query = useQuery(SandboxDetailsDocument, {
    variables: { id, ownerId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    pollInterval: LIVE_POLL_MS,
    skipPollAttempt: skipPollWhenHidden,
  });
  const sandbox = query.data?.sandbox ?? null;
  const ended = sandbox !== null && isEndedSandbox(sandbox.status);
  const { stopPolling } = query;
  useEffect(() => {
    if (ended) stopPolling();
  }, [ended, stopPolling]);
  return {
    sandbox,
    loading: query.loading && query.data === undefined,
    notFound:
      isNotFoundError(query.error) || (query.data !== undefined && !sandbox),
    error:
      query.data === undefined && !isNotFoundError(query.error)
        ? query.error
        : undefined,
    refetch: query.refetch,
  };
}

/**
 * A sandbox's events, newest first: the newest page polled while the
 * sandbox is active, and the earlier pages the drawer's Events panel reads
 * near its top, one at a time and as large as it asks (w8-routine/m996,
 * w8-routine/514), kept under a newer event and cut to the most the panel
 * loaded as Render's drawer keeps them (lib/event-pages.ts, w8-routine/519).
 * A change of `status` reads the newest page once more: polling stops when
 * the sandbox ends, and the event that ended it (Terminated, Errored,
 * Suspended) would otherwise wait for a reload.
 */
export function useSandboxEvents(
  sandboxId: string,
  ownerId: string,
  status: string,
) {
  const client = useApolloClient();
  const head = useQuery(SandboxEventsDocument, {
    variables: { sandboxId, ownerId, limit: FIRST_EVENT_PAGE },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    pollInterval: isActiveSandbox(status) ? LIVE_POLL_MS : 0,
    skipPollAttempt: skipPollWhenHidden,
  });
  const seenStatus = useRef(status);
  const { refetch } = head;
  useEffect(() => {
    if (seenStatus.current === status) return;
    seenStatus.current = status;
    void refetch();
  }, [refetch, status]);
  const [loaded, setLoaded] =
    useState<LoadedEvents<SandboxEventRow>>(NO_LOADED_EVENTS);
  const [loadingEarlier, setLoadingEarlier] = useState(false);
  const loading = useRef(false);
  const newest = head.data?.sandboxEvents;
  // The list opens on the first newest page bex-api answers, not on a
  // cached one, and each poll after it is Render's live events.
  if (newest && !head.loading && loaded.key !== sandboxId)
    setLoaded(openedOn(newest, sandboxId));
  const joined = useMemo(
    () =>
      joinLoadedEvents(
        newest ?? { events: [], hasMore: false },
        loaded,
        sandboxId,
      ),
    [loaded, newest, sandboxId],
  );

  /** Reads the `limit` events before the oldest loaded one. Resolves true
   *  once they landed, false when the read failed, and undefined when none
   *  was asked for: a page is loading, or there is none. */
  const loadEarlier = useCallback(
    async (limit = FIRST_EVENT_PAGE): Promise<boolean | undefined> => {
      const { rows, hasMore } = joined;
      const last = rows.at(-1);
      if (!hasMore || !last || loading.current) return undefined;
      loading.current = true;
      setLoadingEarlier(true);
      try {
        const { data, error } = await client.query({
          query: SandboxEventsDocument,
          variables: {
            sandboxId,
            ownerId,
            before: last.timestamp,
            beforeId: last.id,
            limit,
          },
          fetchPolicy: "network-only",
        });
        if (error || !data) throw error ?? new Error("no events");
        setLoaded(
          withEarlierPage(joined, loaded, data.sandboxEvents, sandboxId),
        );
        return true;
      } catch {
        // Render's panel shows no line for a failed page: the next scroll
        // near its top reads it again.
        return false;
      } finally {
        loading.current = false;
        setLoadingEarlier(false);
      }
    },
    [client, joined, loaded, ownerId, sandboxId],
  );

  return {
    events: joined.rows,
    hasMore: joined.hasMore,
    loading: head.loading && head.data === undefined,
    error: head.data === undefined ? head.error : undefined,
    loadEarlier,
    loadingEarlier,
  };
}

/** What the drawer's Events tab reads of a sandbox's events. */
export type SandboxEvents = ReturnType<typeof useSandboxEvents>;

/** Events a suspend line reads, as Render's list reads them on hover. */
const SUSPEND_CAUSE_EVENTS = 10;

/**
 * The newest events of a suspended sandbox, read when its status tooltip
 * opens, for the line that says why it is suspended (w8-routine/m992).
 */
export function useSandboxSuspendCause(sandboxId: string, ownerId: string) {
  const query = useQuery(SandboxEventsDocument, {
    variables: { sandboxId, ownerId, limit: SUSPEND_CAUSE_EVENTS },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  return {
    events: query.data?.sandboxEvents.events,
    loading: query.loading && query.data === undefined,
    error: query.data === undefined ? query.error : undefined,
  };
}

export interface GroupSnapshotsQuery {
  groupId: string;
  ownerId: string;
  search?: string;
  range?: TimeRange;
  cursor?: string;
}

/** One page of the group's snapshots, polled while one is capturing. */
export function useGroupSnapshots(q: GroupSnapshotsQuery) {
  const createdAfter = useRangeStart(q.range ?? "all", true);
  const query = useQuery(SandboxSnapshotsForGroupDocument, {
    variables: {
      input: {
        sandboxGroupId: q.groupId,
        ownerId: q.ownerId,
        search: q.search?.trim() || undefined,
        createdAfter,
        cursor: q.cursor,
        limit: PAGE_SIZE,
      },
    },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    skipPollAttempt: skipPollWhenHidden,
  });
  const page = query.data?.sandboxSnapshotsForGroup;
  const snapshots = useMemo(() => page?.snapshots ?? [], [page]);
  useSettlingPoll(
    snapshots.some((s) => s.status === "creating"),
    query.startPolling,
    query.stopPolling,
  );
  return {
    snapshots,
    cursor: page?.cursor ?? null,
    hasMore: page?.hasMore ?? false,
    loading: query.loading && query.data === undefined,
    error: query.data === undefined ? query.error : undefined,
    refetch: query.refetch,
  };
}

/** One snapshot of the group by id, for a drawer whose page does not list it. */
export function useSnapshotDetails(
  groupId: string,
  ownerId: string,
  id: string,
  skip: boolean,
) {
  const query = useQuery(SandboxSnapshotDetailsDocument, {
    variables: { sandboxGroupId: groupId, id, ownerId },
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  return {
    snapshot: query.data?.sandboxSnapshot ?? null,
    loading: !skip && query.loading && query.data === undefined,
    error:
      query.data === undefined && !isNotFoundError(query.error)
        ? query.error
        : undefined,
    refetch: query.refetch,
  };
}

/** Deletes one snapshot; rejects with bex-api's refusal. */
export function useDeleteSnapshot(groupId: string, ownerId: string) {
  const [mutate, { loading }] = useMutation(DeleteGroupSandboxSnapshotDocument);
  const remove = useCallback(
    async (id: string) => {
      const { error } = await mutate({
        variables: { sandboxGroupId: groupId, id, ownerId },
      });
      if (error) throw error;
    },
    [groupId, mutate, ownerId],
  );
  return { remove, pending: loading };
}

/** One page of the group's images by name, polled while one imports. */
export function useGroupImageSources(
  groupId: string,
  ownerId: string,
  search: string,
  cursor: string | undefined,
) {
  const query = useQuery(SandboxBuildSourcesDocument, {
    variables: {
      input: {
        sandboxGroupId: groupId,
        ownerId,
        search: search.trim() || undefined,
        cursor,
        limit: PAGE_SIZE,
      },
    },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    skipPollAttempt: skipPollWhenHidden,
  });
  const page = query.data?.sandboxBuildSources;
  const sources = useMemo(() => page?.sources ?? [], [page]);
  useSettlingPoll(
    sources.some(
      (s) =>
        s.latestBuild.status === "pending" ||
        s.latestBuild.status === "running",
    ),
    query.startPolling,
    query.stopPolling,
  );
  return {
    sources,
    cursor: page?.cursor ?? null,
    hasMore: page?.hasMore ?? false,
    loading: query.loading && query.data === undefined,
    error: query.data === undefined ? query.error : undefined,
    refetch: query.refetch,
  };
}

/** Every version of one image name, newest first. */
export function useImageVersions(
  groupId: string,
  ownerId: string,
  name: string | null,
) {
  const query = useQuery(SandboxImageVersionsDocument, {
    variables: { sandboxGroupId: groupId, name: name ?? "", ownerId },
    skip: !name,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const versions = useMemo(
    () =>
      newestCreatedFirst(
        (query.data?.sandboxImages ?? []).filter((v) => v != null),
      ),
    [query.data],
  );
  return {
    versions,
    loading: query.loading && query.data === undefined,
    error: query.data === undefined ? query.error : undefined,
    refetch: query.refetch,
  };
}

/**
 * One version of an image by id (Render's `SandboxBuild`, w22/066), for a
 * link to a version the drawer's page of versions does not hold. `null`
 * skips the read.
 */
export function useImageVersion(
  groupId: string,
  ownerId: string,
  id: string | null,
) {
  const query = useQuery(SandboxImageVersionDocument, {
    variables: { sandboxGroupId: groupId, id: id ?? "", ownerId },
    skip: !id,
    errorPolicy: "all",
  });
  return query.data?.sandboxImage ?? null;
}

/** The sandboxes that started from a snapshot or an image's versions. */
export function useSandboxesStartedFrom(
  groupId: string,
  ownerId: string,
  source: { snapshotId?: string; buildIds?: string[] } | null,
) {
  const buildIds = source?.buildIds ?? [];
  const query = useQuery(SandboxesForGroupDocument, {
    variables: {
      input: {
        sandboxGroupId: groupId,
        ownerId,
        sourceSnapshotId: source?.snapshotId,
        sourceBuildIds: buildIds.length > 0 ? buildIds : undefined,
        limit: PAGE_SIZE,
      },
    },
    skip: !source || (!source.snapshotId && buildIds.length === 0),
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  return {
    sandboxes: query.data?.sandboxesForGroup.sandboxes ?? [],
    loading: query.loading && query.data === undefined,
    error: query.data === undefined ? query.error : undefined,
  };
}

/**
 * Cursor pages of a list: Previous and Next over the cursors read so far.
 * A new question resets to the first page.
 */
export function useCursorPages() {
  const [cursors, setCursors] = useState<(string | undefined)[]>([undefined]);
  return {
    cursor: cursors.at(-1),
    page: cursors.length - 1,
    next: (cursor: string | null) =>
      cursor && setCursors((prev) => [...prev, cursor]),
    previous: () =>
      setCursors((prev) => (prev.length > 1 ? prev.slice(0, -1) : prev)),
    reset: () => setCursors([undefined]),
  };
}

/** Re-read a page while something on it is still settling, and stop after. */
function useSettlingPoll(
  settling: boolean,
  startPolling: (ms: number) => void,
  stopPolling: () => void,
) {
  useEffect(() => {
    if (settling) startPolling(SETTLING_POLL_MS);
    else stopPolling();
  }, [settling, startPolling, stopPolling]);
}

/**
 * Selected rows of a list, read through the rows still on the page so a
 * refresh never acts on a sandbox the user can no longer see.
 */
export function useRowSelection(rowIds: string[]) {
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const selected = useMemo(
    () => new Set([...chosen].filter((id) => rowIds.includes(id))),
    [chosen, rowIds],
  );
  const toggle = useCallback((id: string, on: boolean) => {
    setChosen((prev) => {
      const next = new Set(prev);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  }, []);
  const toggleAll = useCallback((ids: string[]) => setChosen(new Set(ids)), []);
  const clear = useCallback(() => setChosen(new Set()), []);
  return { selected, toggle, toggleAll, clear };
}
