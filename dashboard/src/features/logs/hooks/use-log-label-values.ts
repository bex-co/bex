import { useLastAnswer } from "@/common/hooks/use-last-answer";
import { useNow } from "@/common/hooks/use-now";
import { useQuery } from "@apollo/client/react";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import {
  LogLabelValuesDocument,
  ProjectLogLabelValuesDocument,
} from "@/graphql/definitions";
import { LOG_TEXT_MODE_DISPLAY } from "../types";

const HOUR_MS = 60 * 60 * 1000;

/**
 * How far back discovery looks: seven days, the shortest plan's log window
 * (Hobby's), so it never reaches past any workspace's floor. A read without a
 * startTime covers only the last hour, as Render documents (w5/197), and the
 * filter dropdowns would then lose an instance or a status code the App last
 * produced yesterday.
 */
const DISCOVERY_LOOKBACK_MS = 7 * 24 * HOUR_MS;

/**
 * The discovery window's start for the instant `now` (epoch ms): the lookback
 * rounded up to the hour, so the query's variables (and its cache entry)
 * change once an hour rather than on every render, and the start never lies
 * before the seven-day floor.
 */
export function discoveryStartTime(now: number): string {
  return new Date(
    Math.ceil((now - DISCOVERY_LOOKBACK_MS) / HOUR_MS) * HOUR_MS,
  ).toISOString();
}

/**
 * One label's discovery result, with the distinction the filter bar needs:
 * whether the store has actually ANSWERED. "No values" and "no answer" are
 * different facts and the UI must treat them differently (w6/m131/t003).
 */
export interface LogLabelDiscovery {
  /** Values the store reports this App has actually produced. */
  values: string[];
  /**
   * True once discovery has authoritatively answered — the query completed
   * without error, so an empty `values` means "this App has produced none",
   * not "we could not ask". False while loading and when discovery is
   * unavailable (no store => 503), which is exactly when static fallbacks are
   * the honest thing to show.
   */
  resolved: boolean;
}

/**
 * The explorer's line filters, as committed: its search, request path and
 * request host ("" = none). A discovery given them lists only the values of
 * the lines they match, as Render's `logValues` does (w4/m883).
 */
export interface LogLineFilters {
  text: string;
  path: string;
  host: string;
}

/** How a label read is made: see useLogLabelDiscovery. */
interface LogLabelReadOptions {
  skip?: boolean;
  lineFilters?: LogLineFilters;
  onDemand?: boolean;
}

/**
 * Discovered values for one log label (level/instance/method/statusCode) of an
 * App — bex-api's `logLabelValues` query, backed by the durable store's
 * label-value discovery (docs/ADR010-observability.md § REST surface). Populates the
 * Logs-tab filter dropdowns with values the App has actually produced, not a
 * hardcoded guess. The logs sibling of `useMetricsFilterValues`.
 *
 * `lineFilters` narrows the values to the lines the explorer's search shows:
 * the text is matched as its rows are (display text). Such a read scans those
 * lines, so it is made once per search rather than polled.
 *
 * `onDemand` reads only while the caller shows the values (`skip` false):
 * never polled, each lift of `skip` shows the last answer and asks again, and
 * the read goes in a request of its own. For `host`, which the store samples
 * from a thousand request lines (about a second): polled, it cost an open
 * Logs tab that read every 25 s, and bex-api answered the labels batched with
 * it only once it was done (w22/m1131).
 *
 * Errors degrade to an empty list with `resolved: false`: without the store
 * (local dev, `BEX_LOKI_URL` unset) discovery 503s, so the dropdown offers no
 * discovered values — the static fallbacks the filter bar merges in keep it
 * usable, and picking one surfaces the honest "needs the log store" state on
 * query.
 */
export function useLogLabelDiscovery(
  resource: string,
  label: string,
  { skip = false, lineFilters, onDemand = false }: LogLabelReadOptions = {},
): LogLabelDiscovery {
  const text = lineFilters?.text || undefined;
  const path = lineFilters?.path ? [lineFilters.path] : undefined;
  const host = lineFilters?.host ? [lineFilters.host] : undefined;
  const narrowed =
    text !== undefined || path !== undefined || host !== undefined;
  // Discovery keeps up with traffic while the page stays open: a method or
  // status first seen after load becomes selectable on the next visible poll
  // instead of after a reload (w4/178). Apollo's cache-first default would
  // otherwise answer every re-render from the first result forever.
  const startTime = discoveryStartTime(useNow(HOUR_MS));
  const { data, loading, error } = useQuery(LogLabelValuesDocument, {
    variables: {
      resource,
      label,
      startTime,
      text,
      textMode: text ? LOG_TEXT_MODE_DISPLAY : undefined,
      path,
      host,
    },
    errorPolicy: "all",
    skip,
    pollInterval: narrowed || onDemand ? 0 : RESOURCE_POLL_INTERVAL_MS,
    skipPollAttempt: skipPollWhenHidden,
    ...(onDemand
      ? { fetchPolicy: "cache-and-network", context: { unbatched: true } }
      : {}),
  });

  const answered =
    !loading && !error && data
      ? (data.logLabelValues ?? []).filter((v): v is string => v != null)
      : null;
  // The last authoritative answer for THIS resource+label. A transient poll
  // failure keeps it (stale values beat flipping back to fallbacks or
  // emptying an open picker); only a key that has never answered reports
  // `resolved: false`.
  const values = useLastAnswer(`${resource}\u0000${label}`, answered);
  return values ? { values, resolved: true } : { values: [], resolved: false };
}

/**
 * The values alone, for callers that have no static fallback to reconcile
 * against and so cannot act on the distinction.
 */
export function useLogLabelValues(
  resource: string,
  label: string,
  options: LogLabelReadOptions = {},
): string[] {
  return useLogLabelDiscovery(resource, label, options).values;
}

/** A project-wide discovery read: its values once it has answered. */
export interface ProjectLogLabelDiscovery {
  values: string[];
  /** loading until the first answer; failed when the read errored (no store, a scope over the cap). */
  status: "loading" | "ready" | "failed";
}

/**
 * The values one log label takes across a project's view (w3/079): bex-api's
 * `logLabelValues(project, type)`, as Render's `logValues(input: {label,
 * logQuery: {project}})` feeds its Edit view's value pickers. `logType` picks
 * the view's resources (`app` for Application Logs, `request` for Request
 * Logs); the server reads at most 20 of them, only those the caller may read,
 * whatever regions they name, since every resource runs in bex's one data
 * center (ADR128 D5). One read while a picker is shown, over the same seven
 * days a resource's discovery covers; a reopened picker shows the cached
 * answer and refreshes. `skip` reads nothing (a view's search box while no
 * chip is typed, w4/m887).
 */
export function useProjectLogLabelDiscovery(
  project: string,
  label: string,
  logType: string,
  { skip = false }: { skip?: boolean } = {},
): ProjectLogLabelDiscovery {
  const startTime = discoveryStartTime(useNow(HOUR_MS));
  const { data, loading, error } = useQuery(ProjectLogLabelValuesDocument, {
    variables: { project, label, type: logType, startTime },
    skip,
    fetchPolicy: "cache-and-network",
  });
  if (data?.logLabelValues) {
    return {
      values: data.logLabelValues.filter((v): v is string => v != null),
      status: "ready",
    };
  }
  return { values: [], status: error && !loading ? "failed" : "loading" };
}
