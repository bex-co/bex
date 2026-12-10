import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { MostRecentLogDocument } from "@/graphql/definitions";
import { useLogRetention } from "./use-log-retention";
import { MOST_RECENT_LOG_WINDOW_MS } from "../lib/most-recent-log";
import { LOG_TYPE_ALL, type ProjectLogScope } from "../types";

/**
 * What an empty explorer knows about its newest line (w4/m884):
 * `idle` when it did not ask or could not tell (a failed read), `loading`
 * while it asks, `found` with the line's time, or `none` when the plan's
 * window holds no line. `retention` is the plan's window where a plan
 * applies, with the next plan's, which the `none` state names.
 */
export interface MostRecentLog {
  status: "idle" | "loading" | "found" | "none";
  timestamp?: string;
  retention?: { days: number; upgradePlan: string | null };
}

export interface MostRecentLogScope {
  /** The resource the explorer reads; "" for a project view. */
  resource: string;
  /** A project view's scope, read in place of `resource`. */
  project?: ProjectLogScope;
  /** The explorer's log type; All logs asks every type. */
  type: string;
  /** The resource whose workspace plan bounds the read: the explorer's own,
   *  or any of a project view's (they share their workspace's plan). */
  retentionResource: string;
}

const IDLE: MostRecentLog = { status: "idle" };

/**
 * Render's `mostRecentLog` (its dashboard bundle's Logs-*.js, read
 * 2026-12-09): asked by an explorer whose preset range came back empty with
 * nothing searched, for the newest line in its scope and log type, so the
 * empty state can say how long ago it was captured and jump to it. One
 * backward read of one line through bex-api's `logs`, from the empty read's
 * `endTime` back 30 days, floored by bex-api at the plan's window
 * (MostRecentLog in api/logs.graphql). `skip` asks nothing; a scope change
 * asks again.
 */
export function useMostRecentLog(
  scope: MostRecentLogScope,
  { endTime, skip }: { endTime: string; skip: boolean },
): MostRecentLog {
  const { resource, project, type, retentionResource } = scope;
  const projectID = project?.project;
  const filterDocument = project?.filterDocument;
  const region = project?.region;
  const variables = useMemo(() => {
    const end = Date.parse(endTime);
    return {
      ...(projectID
        ? { project: projectID, filterDocument, region }
        : { resource }),
      type: type === LOG_TYPE_ALL ? undefined : type,
      startTime: Number.isNaN(end)
        ? undefined
        : new Date(end - MOST_RECENT_LOG_WINDOW_MS).toISOString(),
      endTime,
    };
  }, [projectID, filterDocument, region, resource, type, endTime]);
  const newest = useQuery(MostRecentLogDocument, {
    variables,
    skip,
    errorPolicy: "all",
  });
  // The plan's window, the answer the range picker already read.
  const retention = useLogRetention(skip ? "" : retentionResource);
  if (skip) return IDLE;
  const window = retention
    ? { days: retention.days, upgradePlan: retention.upgradePlan ?? null }
    : undefined;
  const lines = newest.data?.logs?.logs;
  if (!lines) {
    return newest.loading ? { status: "loading", retention: window } : IDLE;
  }
  const timestamp = lines[0]?.timestamp;
  if (timestamp) return { status: "found", timestamp, retention: window };
  return { status: "none", retention: window };
}
