import { useMemo } from "react";
import {
  useBuildLogWindow,
  useBuildLogTail,
  useBuildLogPolling,
} from "@/features/logs/hooks/use-build-log-window";
import {
  EMPTY_LOG_FILTERS,
  LOG_TYPE_BUILD,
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
import type { TailRefusal } from "@/features/logs/lib/tail-refusal";

export interface UseBuildLogsResult {
  lines: LogLine[];
  loading: boolean;
  error: Error | undefined;
  buildStoreUnavailable: boolean;
  buildLiveStatus: LiveStatus;
  /** Why the build's tail stopped for good. */
  buildLiveRefusal?: TailRefusal;
  hasMore: boolean;
  loadingOlder: boolean;
  loadOlder: () => void;
}

/**
 * Reads historical + live-streaming SSE build logs for one Build Source build
 * (`resource=bds-…`, `build=[bld-…]`, `type="build"`, powered by w2/m611).
 * Polls historical logs while the build is open plus a 15s ingest-lag settle
 * window after completion, and streams live stdout from the build pod via SSE
 * while `followBuild` is true.
 */
export function useBuildLogs({
  buildSourceId,
  buildId,
  startTime,
  endTime,
  followBuild,
  enabled = true,
  filters = EMPTY_LOG_FILTERS,
  createEventSource,
}: {
  buildSourceId: string;
  buildId: string;
  startTime: string | undefined;
  endTime: string | undefined;
  followBuild: boolean;
  enabled?: boolean;
  filters?: LogFilters;
  createEventSource?: EventSourceFactory;
}): UseBuildLogsResult {
  const variables = useMemo(
    () => ({
      resource: buildSourceId,
      build: [buildId],
      startTime,
      endTime,
    }),
    [buildSourceId, buildId, startTime, endTime],
  );

  const hasWindow = enabled && startTime !== undefined;
  const poll = useBuildLogPolling(endTime);
  const query = useBuildLogWindow(
    LOG_TYPE_BUILD,
    variables,
    filters,
    poll,
    !hasWindow,
  );
  const { pages } = query;
  const liveBuild = useBuildLogTail(
    buildSourceId,
    buildId,
    startTime,
    hasWindow && followBuild,
    filters,
    createEventSource,
  );

  const buildStoreUnavailable = isLogStoreUnavailable(query.error);
  const queryError =
    query.error && !buildStoreUnavailable ? query.error : undefined;

  const { history, seenKeys } = useMemo(() => {
    const merged = [...pages.older, ...toLogLines(query.data?.logs?.logs)];
    merged.sort((a, b) => compareLogTimestamps(a.timestamp, b.timestamp));
    const lines: LogLine[] = [];
    const keys = new Set<string>();
    for (const line of merged) {
      if (keys.has(line.key)) continue;
      keys.add(line.key);
      lines.push(line);
    }
    return { history: lines, seenKeys: keys };
  }, [pages.older, query.data]);

  const lines = useMemo(() => {
    const live = liveBuild.lines;
    if (live.length === 0) return history;
    const last = history[history.length - 1];
    if (!last || compareLogTimestamps(live[0].timestamp, last.timestamp) >= 0) {
      return [...history, ...live.filter((line) => !seenKeys.has(line.key))];
    }
    return mergeLogLines(history, live);
  }, [history, seenKeys, liveBuild.lines]);

  return {
    lines,
    loading: hasWindow && query.loading && !query.data,
    error: queryError,
    buildStoreUnavailable,
    buildLiveStatus: liveBuild.status,
    buildLiveRefusal: liveBuild.refusal,
    hasMore: pages.hasMore,
    loadingOlder: pages.loadingOlder,
    loadOlder: pages.loadOlder,
  };
}
