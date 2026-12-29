import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@apollo/client/react";
import { LogsDocument, type LogsQueryVariables } from "@/graphql/definitions";
import { skipPollWhenHidden } from "@/common/lib/polling";
import {
  LOG_PAGE_SIZE,
  LOG_TEXT_MODE_DISPLAY,
  LOG_TYPE_BUILD,
  type LogFilters,
} from "../types";
import { useLiveLogs, type EventSourceFactory } from "./use-live-logs";
import { logSearchVariables } from "./use-log-history";
import { useOlderLogPages } from "./use-older-log-pages";

// Continue polling a closed window briefly to pick up late ingestion.
const POLL_INTERVAL_MS = 5000;
const SETTLE_MS = 15000;
// bex-api ends a build's tail when the build is over, and the page learns that
// from its next poll: every 3 s on a deploy's, 5 s on a Build Source build's.
// Two of the slower, so one refused poll does not read as a lost connection.
const BUILD_END_GRACE_MS = 10_000;

export function useBuildLogPolling(endTime: string | undefined) {
  const [settled, setSettled] = useState(false);
  const [prevEnd, setPrevEnd] = useState(endTime);
  if (prevEnd !== endTime) {
    setPrevEnd(endTime);
    setSettled(false);
  }
  useEffect(() => {
    if (!endTime) return;
    const timer = setTimeout(() => setSettled(true), SETTLE_MS);
    return () => clearTimeout(timer);
  }, [endTime]);
  return !endTime || !settled;
}

// Each source has its own cursor even when several share a search.
export function useBuildLogWindow(
  type: string,
  scope: LogsQueryVariables,
  { text, level, instance }: LogFilters,
  poll: boolean,
  skip: boolean,
) {
  const variables = useMemo(
    () => ({
      ...scope,
      type,
      limit: LOG_PAGE_SIZE,
      ...logSearchVariables(text, level, instance, LOG_TEXT_MODE_DISPLAY),
    }),
    [scope, type, text, level, instance],
  );
  const { data, error, loading } = useQuery(LogsDocument, {
    variables,
    // Each term can return hundreds of unique entries. Keep search pages
    // in the active reader instead of filling the root cache on every edit.
    fetchPolicy: text || level || instance ? "no-cache" : "cache-and-network",
    errorPolicy: "all",
    pollInterval: poll && !skip ? POLL_INTERVAL_MS : 0,
    skipPollAttempt: skipPollWhenHidden,
    skip,
  });
  const pages = useOlderLogPages(variables, data?.logs, { blocked: skip });
  return {
    data: skip ? undefined : data,
    loading: !skip && loading,
    error: skip ? undefined : (error ?? pages.error),
    pages,
  };
}

export function useBuildLogTail(
  resource: string,
  build: string | undefined,
  startTime: string | undefined,
  enabled: boolean,
  filters: LogFilters,
  createEventSource?: EventSourceFactory,
) {
  return useLiveLogs({
    resource,
    build,
    startTime,
    readerKey: startTime,
    enabled,
    type: LOG_TYPE_BUILD,
    text: filters.text,
    textMode: LOG_TEXT_MODE_DISPLAY,
    instance: filters.instance,
    requestFilters: filters,
    // An early subscription can race the build pod into existence.
    retryDelayMs: 5000,
    endGraceMs: BUILD_END_GRACE_MS,
    createEventSource,
  });
}
