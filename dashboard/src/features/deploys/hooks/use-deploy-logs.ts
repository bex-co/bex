import { useCallback, useMemo } from "react";
import {
  useBuildLogWindow,
  useBuildLogTail,
  useBuildLogPolling,
} from "@/features/logs/hooks/use-build-log-window";
import {
  EMPTY_LOG_FILTERS,
  LOG_TYPE_BUILD,
  LOG_TYPE_APP,
  type LogLine,
  type LogFilters,
} from "@/features/logs/types";
import {
  compareLogTimestamps,
  mergeLogLines,
  toLogLines,
} from "@/features/logs/lib/map";
import type {
  EventSourceFactory,
  LiveStatus,
} from "@/features/logs/hooks/use-live-logs";
import { isLogStoreUnavailable } from "@/features/logs/lib/log-store";

/** The deploy viewer's type buckets; Application is everything but build. */
type LogBucket = "build" | "app";

// A record's buckets as bits: a pre-deploy line the durable build leg also
// carries is in both.
const IN_BUILD = 1;
const IN_OTHER = 2;

function bucketBit(type: string): number {
  return type === LOG_TYPE_BUILD ? IN_BUILD : IN_OTHER;
}

export interface UseDeployLogsResult {
  /** build + predeploy + app lines inside the deploy's window, chronological. */
  lines: LogLine[];
  /**
   * Whether a line belongs in the Build or Application bucket. A deduped line
   * may stand for copies from several legs (a pre-deploy line is also durable
   * build output), so its own `type` alone would drop it from one bucket.
   */
  inLogBucket: (line: LogLine, bucket: LogBucket) => boolean;
  loading: boolean;
  error: Error | undefined;
  /** True when the build-log leg 503'd because no durable store is wired. */
  buildStoreUnavailable: boolean;
  /** SSE state while the active build pod is being followed. */
  buildLiveStatus: LiveStatus;
  /** True while any leg reports history older than what's loaded. */
  hasMore: boolean;
  loadingOlder: boolean;
  /** Fetch the next older page of every leg that has more. */
  loadOlder: () => void;
}

/**
 * Reads a deploy's logs — build, pre-deploy, and the service's own app lines —
 * scoped to `[startTime, endTime]` (the deploy's createdAt..finishedAt window,
 * open-ended while the deploy is still running). bex-api's GraphQL `type` arg
 * is single-valued and `predeploy` must be requested on its own
 * (internal/logs/service.go's validate()), so this issues three separate
 * windowed queries and merges them chronologically client-side — the same
 * `LogEntry` → `LogLine` mapping the Logs tab uses (toLogLines), just fanned
 * out across the three deploy-relevant types instead of the tab's single
 * type filter. `hasPreDeploy` skips the predeploy leg entirely for the common
 * case (a deploy with no pre-deploy command configured) instead of polling a
 * query that can only ever come back empty.
 *
 * While the deploy is in-flight (!endTime), build lines are ALSO streamed live
 * from the build Job's pod stdout via SSE (w3/m14) and merged with the
 * historical query result so new lines appear in real time.
 *
 * `deployId` (w21/m324) scopes the build and predeploy legs to that deploy: the
 * window alone cannot, because two deploys that overlap in time (a hook fired
 * twice, two quick pushes) share every line inside it, so a superseded deploy's
 * page printed the next deploy's build error. The application leg is the
 * service's own output and stays windowed. Leave it unset for a wider range the
 * user picked, which asks for the service's logs across deploys.
 *
 * `buildEndTime` ends the deploy-scoped build leg later than `endTime`: a build
 * canceled while it ran can print after the cancel, and its `==> Deploy
 * canceled` follows that line (w32/123). It applies only with `deployId`.
 */
export function useDeployLogs(
  resource: string,
  startTime: string | undefined,
  endTime: string | undefined,
  hasPreDeploy: boolean,
  followBuild: boolean,
  createEventSource?: EventSourceFactory,
  deployId?: string,
  buildEndTime?: string,
  filters: LogFilters = EMPTY_LOG_FILTERS,
): UseDeployLogsResult {
  const window = useMemo(
    () => ({ resource, startTime, endTime }),
    [resource, startTime, endTime],
  );
  const deployWindow = useMemo(
    () => (deployId ? { ...window, deployId } : window),
    [window, deployId],
  );
  const buildWindow = useMemo(
    () =>
      deployId && buildEndTime
        ? { ...deployWindow, endTime: buildEndTime }
        : deployWindow,
    [deployWindow, deployId, buildEndTime],
  );

  // Skip every leg until the deploy's window (its `startTime`) is known — the
  // page mounts the panel in parallel with the header query (w9/m62 t002), and
  // a windowless logs query would read the wrong range. A `?r=` range supplies
  // `startTime` directly, so a ranged panel queries immediately.
  const hasWindow = startTime !== undefined;
  const skipBuild = !hasWindow || filters.type === LOG_TYPE_APP;
  const skipApp = !hasWindow || filters.type === LOG_TYPE_BUILD;
  const poll = useBuildLogPolling(endTime);
  const build = useBuildLogWindow(
    LOG_TYPE_BUILD,
    buildWindow,
    filters,
    poll,
    skipBuild,
  );
  const predeploy = useBuildLogWindow(
    "predeploy",
    deployWindow,
    filters,
    poll,
    !hasPreDeploy || skipApp,
  );
  const app = useBuildLogWindow(LOG_TYPE_APP, window, filters, poll, skipApp);
  // For a service the public build ID is its deploy ID (build_filter.go).
  const liveBuild = useBuildLogTail(
    resource,
    deployId,
    startTime,
    followBuild && !skipBuild,
    filters,
    createEventSource,
  );

  // Build-log history lives only in the durable store; the live SSE tail reads
  // the build pod's stdout, so a store-less deployment still streams it.
  const buildStoreUnavailable = [build, predeploy, app].some((r) =>
    isLogStoreUnavailable(r.error),
  );
  const queryError = [build.error, predeploy.error, app.error].find(
    (candidate) => candidate && !isLogStoreUnavailable(candidate),
  );

  // History is the expensive leg — mapping, sorting, and deduping three
  // windowed query results. Memoize it on the query data identities so a
  // streamed live line never re-maps or re-sorts it.
  const { history, bucketsByKey } = useMemo(() => {
    const merged = [
      build.pages.older,
      predeploy.pages.older,
      app.pages.older,
      ...[build.data, predeploy.data, app.data].map((d) =>
        toLogLines(d?.logs?.logs),
      ),
    ].flat();
    merged.sort((a, b) => compareLogTimestamps(a.timestamp, b.timestamp));
    // Keep one copy of a record two legs returned (a pre-deploy line the
    // durable build leg also carries), in the bucket of every type it came as.
    const lines: LogLine[] = [];
    const buckets = new Map<string, number>();
    for (const line of merged) {
      const seen = buckets.get(line.key);
      if (seen === undefined) lines.push(line);
      buckets.set(line.key, (seen ?? 0) | bucketBit(line.type));
    }
    return { history: lines, bucketsByKey: buckets };
  }, [
    build.data,
    predeploy.data,
    app.data,
    build.pages.older,
    predeploy.pages.older,
    app.pages.older,
  ]);

  const legs = [build.pages, predeploy.pages, app.pages];
  const hasMore = legs.some((leg) => leg.hasMore);
  const loadingOlder = legs.some((leg) => leg.loadingOlder);
  const loadBuild = build.pages.loadOlder;
  const loadPredeploy = predeploy.pages.loadOlder;
  const loadApp = app.pages.loadOlder;
  // Each leg's loadOlder is a no-op while that leg has nothing older.
  const loadOlder = useCallback(() => {
    loadBuild();
    loadPredeploy();
    loadApp();
  }, [loadBuild, loadPredeploy, loadApp]);

  // A live line is build output (the live tail reads only build pods), and a
  // history line is in every bucket one of its copies belongs to.
  const inLogBucket = useCallback(
    (line: LogLine, bucket: LogBucket): boolean => {
      const buckets = bucketsByKey.get(line.key) ?? bucketBit(line.type);
      return (buckets & (bucket === "build" ? IN_BUILD : IN_OTHER)) !== 0;
    },
    [bucketsByKey],
  );

  const lines = useMemo(() => {
    const live = liveBuild.lines;
    if (live.length === 0) return history;
    const last = history[history.length - 1];
    // Fast path: the live tail arrives chronologically after history (it
    // streams the same build pod the windowed query reads behind ingest lag),
    // so merging is an append plus a key filter for the poll/stream straddle
    // — O(live) per flush, no re-sort of history per streamed line.
    if (!last || compareLogTimestamps(live[0].timestamp, last.timestamp) >= 0) {
      return [
        ...history,
        ...live.filter((line) => !bucketsByKey.has(line.key)),
      ];
    }
    // Correctness fallback: a live line predates the tail of history (the
    // query won the race against the stream) — full chronological merge.
    return mergeLogLines(history, live);
  }, [history, bucketsByKey, liveBuild.lines]);

  return {
    lines,
    inLogBucket,
    loading: [build, predeploy, app].some((r) => r.loading && !r.data),
    error: queryError,
    buildStoreUnavailable,
    buildLiveStatus: liveBuild.status,
    hasMore,
    loadingOlder,
    loadOlder,
  };
}
