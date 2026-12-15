import { useMemo, useState } from "react";
import { useQuery } from "@apollo/client/react";
import { LogsDocument } from "@/graphql/definitions";
import { isLogStoreUnavailable } from "../lib/log-store";
import { dedupeLogLines, mergeLogLines, toLogLines } from "../lib/map";
import { logReadAccessDenied, useOlderLogPages } from "./use-older-log-pages";
import {
  LOG_PAGE_SIZE,
  LOG_TYPE_ALL,
  type LogFilters,
  type LogLine,
  type LogResource,
  type LogTextMode,
  type ProjectLogScope,
} from "../types";

// bex-api's GraphQL logs query defaults to 20 lines and caps at 100 (Render's
// paging range, internal/logs/service.go). The viewer asks for the max so the
// historical panel is as full as the contract allows before the live tail takes
// over.
const HISTORY_LIMIT = LOG_PAGE_SIZE;

export interface UseLogHistoryResult {
  lines: LogLine[];
  loading: boolean;
  /**
   * The failure that replaces the lines, as Render's log list gives way to
   * its error state (w4/830): a failed read of the view, or a refused page
   * (a 403 or 404 drops the lines). A failed older page, and a failed Live
   * tail re-read of a window that slid since it last answered, keep the
   * lines and report nothing, as Render's paging and tail do, until the
   * window has passed every line.
   */
  error: Error | undefined;
  /**
   * True when the query failed because it asked for request logs or a
   * structured filter the durable store owns, and the store isn't wired
   * (local dev). A distinct, non-error state — not "logs are broken".
   */
  storeUnavailable: boolean;
  /** True when the server says more history exists older than the loaded pages. */
  hasMore: boolean;
  loadingOlder: boolean;
  /** Fetch the next older page and prepend it. No-op when !hasMore. */
  loadOlder: () => void;
  /**
   * The resources a project view's page read (w3/m505), each line's
   * `resource` among them; undefined for a single-resource read and until the
   * first page arrives.
   */
  resources: LogResource[] | undefined;
}

// A structured filter is single-valued in the UI; bex-api takes lists, so send a
// single-element list (or undefined for "no filter").
function list(value: string): string[] | undefined {
  return value ? [value] : undefined;
}

/** Labels are lists on the wire. A missing text predicate has no mode. */
export function logSearchVariables(
  text: string,
  level: string,
  instance: string,
  textMode?: LogTextMode,
) {
  return {
    text: text || undefined,
    textMode: text ? textMode : undefined,
    level: list(level),
    instance: list(instance),
  };
}

/**
 * Reads one App's historical logs from bex-api's `logs(resource, type, text,
 * level, instance, statusCode, method, path, limit)` query, in Render's
 * paging envelope (docs/ADR010-observability.md). Presentation only — the same
 * shared Core read the REST/MCP adapters use.
 *
 * `type=all` and an empty `text` are sent as absent args (the whole, unfiltered
 * page); the structured filters go through as single-element lists. Without the
 * durable store, request logs and structured filters resolve to `storeUnavailable`
 * rather than an error, per bex-api's honesty contract.
 *
 * Older pages (scroll-to-top) are fetched with the envelope's cursors and kept
 * in local state — not in the URL (w4/m107); `useOlderLogPages` owns them.
 *
 * `textMode` opts a reader into display-text matching (w4/m189); it is part of
 * the query variables, so older pages and the reader identity carry it too.
 *
 * `sandbox` narrows a sandbox group `resource` to one of its sandboxes
 * (w1/m757), Render's `sandbox` filter.
 *
 * `project` reads a project observability view instead of `resource` (w3/m505):
 * bex-api resolves the view's resources from its filter document, and the
 * page says which it read (`resources`). Keep the scope object stable (its
 * fields are the query's identity).
 */
export function useLogHistory(
  resource: string,
  filters: LogFilters,
  window?: { startTime: string; endTime: string },
  readerSelection?: string,
  textMode?: LogTextMode,
  project?: ProjectLogScope,
  sandbox?: string,
): UseLogHistoryResult {
  const projectID = project?.project;
  const filterDocument = project?.filterDocument;
  const variables = useMemo(
    () => ({
      ...(projectID ? { project: projectID, filterDocument } : { resource }),
      sandbox: list(sandbox ?? ""),
      type: filters.type === LOG_TYPE_ALL ? undefined : filters.type,
      ...logSearchVariables(
        filters.text,
        filters.level,
        filters.instance,
        textMode,
      ),
      statusCode: list(filters.statusCode),
      method: list(filters.method),
      path: list(filters.path),
      host: list(filters.host),
      startTime: window?.startTime,
      endTime: window?.endTime,
      limit: HISTORY_LIMIT,
    }),
    [
      resource,
      projectID,
      filterDocument,
      sandbox,
      filters.type,
      filters.text,
      textMode,
      filters.level,
      filters.instance,
      filters.statusCode,
      filters.method,
      filters.path,
      filters.host,
      window?.startTime,
      window?.endTime,
    ],
  );

  const { data, loading, error } = useQuery(LogsDocument, {
    variables,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });

  const readerKey = JSON.stringify([
    projectID ? [projectID, filterDocument] : resource,
    sandbox,
    filters.type,
    filters.text,
    textMode,
    filters.level,
    filters.instance,
    filters.statusCode,
    filters.method,
    filters.path,
    filters.host,
    readerSelection ?? window,
  ]);
  const denied = !data?.logs && logReadAccessDenied(error);
  const pages = useOlderLogPages(variables, data?.logs, {
    readerKey,
    blocked: denied,
  });
  const readError = error ?? pages.error;
  const blocked = denied || logReadAccessDenied(pages.error);
  const firstPage = useMemo(
    () => toLogLines(data?.logs?.logs),
    [data?.logs?.logs],
  );
  const headKey = JSON.stringify([readerKey, blocked]);
  // `answered` is the start of the window this reader last had a page for: a
  // sliding Live tail reads a new window each tick.
  const windowStart = window?.startTime ?? "";
  const [head, setHead] = useState({
    key: headKey,
    firstPage,
    lower: window?.startTime,
    lines: blocked ? [] : firstPage,
    answered: data?.logs ? windowStart : null,
  });
  if (
    head.key !== headKey ||
    head.firstPage !== firstPage ||
    head.lower !== window?.startTime
  ) {
    const sameReader = !blocked && head.key === headKey;
    const retained =
      sameReader && (readerSelection !== undefined || !data?.logs)
        ? head.lines
        : [];
    const lower = Date.parse(window?.startTime ?? "");
    setHead({
      key: headKey,
      firstPage,
      lower: window?.startTime,
      lines: blocked
        ? []
        : dedupeLogLines([...retained, ...firstPage]).filter(
            (line) => !(Date.parse(line.timestamp) < lower),
          ),
      answered: data?.logs ? windowStart : sameReader ? head.answered : null,
    });
  }
  const lines = useMemo(
    () => (blocked ? [] : mergeLogLines(pages.older, head.lines)),
    [blocked, pages.older, head.lines],
  );

  // Render's container passes its list the logs query's own failure only:
  // a fetchMore failure is just reported and its tail has no error handler
  // (`Logs-*.js`, `errors-*.js`, read 2026-12-10). Render never re-reads a
  // Live tail; bex re-reads its sliding window, and a failed re-read keeps
  // the lines, as Render's tail does, while any is left.
  const tailReadFailed =
    error !== undefined &&
    !data?.logs &&
    head.answered !== null &&
    head.answered !== windowStart &&
    lines.length > 0;
  const failure = blocked ? readError : tailReadFailed ? undefined : error;
  const storeUnavailable = isLogStoreUnavailable(failure);
  const resources =
    projectID && !blocked ? (data?.logs?.resources ?? undefined) : undefined;

  return {
    lines,
    loading: loading && lines.length === 0,
    error: failure,
    storeUnavailable,
    hasMore: pages.hasMore,
    loadingOlder: pages.loadingOlder,
    loadOlder: pages.loadOlder,
    resources,
  };
}
