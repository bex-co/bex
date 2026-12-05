import { useMemo, useState } from "react";
import { useQuery } from "@apollo/client/react";
import { LogsDocument } from "@/graphql/definitions";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";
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

// bex-api's code for a read that ran out of its time budget (w4/m140).
const QUERY_TIMEOUT = "QUERY_TIMEOUT";

export interface UseLogHistoryResult {
  lines: LogLine[];
  loading: boolean;
  error: Error | undefined;
  /**
   * True when the query failed because it asked for request logs or a
   * structured filter the durable store owns, and the store isn't wired
   * (local dev). A distinct, non-error state — not "logs are broken".
   */
  storeUnavailable: boolean;
  /**
   * True when the search ran out of the server's time budget before covering
   * any of the range (`QUERY_TIMEOUT`, w4/m140). Retrying the same search times
   * out again, so the viewer asks for a narrower one instead.
   */
  timedOut: boolean;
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
  /** Read the first page again, after a failed read. */
  retry: () => void;
}

// A structured filter is single-valued in the UI; bex-api takes lists, so send a
// single-element list (or undefined for "no filter").
function list(value: string): string[] | undefined {
  return value ? [value] : undefined;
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
  const region = project?.region;
  const variables = useMemo(
    () => ({
      ...(projectID
        ? { project: projectID, filterDocument, region }
        : { resource }),
      sandbox: list(sandbox ?? ""),
      type: filters.type === LOG_TYPE_ALL ? undefined : filters.type,
      text: filters.text || undefined,
      textMode: filters.text ? textMode : undefined,
      level: list(filters.level),
      instance: list(filters.instance),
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
      region,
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

  const { data, loading, error, refetch } = useQuery(LogsDocument, {
    variables,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });

  const readerKey = JSON.stringify([
    projectID ? [projectID, filterDocument, region] : resource,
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
  const [head, setHead] = useState({
    key: headKey,
    firstPage,
    lower: window?.startTime,
    lines: blocked ? [] : firstPage,
  });
  if (
    head.key !== headKey ||
    head.firstPage !== firstPage ||
    head.lower !== window?.startTime
  ) {
    const retained =
      !blocked &&
      head.key === headKey &&
      (readerSelection !== undefined || !data?.logs)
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
    });
  }
  const lines = useMemo(
    () => (blocked ? [] : mergeLogLines(pages.older, head.lines)),
    [blocked, pages.older, head.lines],
  );

  const storeUnavailable = isLogStoreUnavailable(readError);
  const timedOut = hasGraphQLErrorCode(readError, QUERY_TIMEOUT);
  const resources =
    projectID && !blocked ? (data?.logs?.resources ?? undefined) : undefined;

  return {
    lines,
    loading: loading && lines.length === 0,
    error: readError,
    storeUnavailable,
    timedOut,
    hasMore: pages.hasMore,
    loadingOlder: pages.loadingOlder,
    loadOlder: pages.loadOlder,
    resources,
    retry: () => void refetch(),
  };
}
