import {
  parseCustomRange,
  parseRangePreset,
  type RangePreset,
  type RangeSelection,
} from "@/features/metrics/lib/range";
import { SavedSearchType } from "@/graphql/definitions";
import type { LogLine, LogFilters, StructuredFilterKey } from "../types";
import type { ProjectLogViewType } from "./project-log-views";
import {
  documentTimeRange,
  viewRangePresets,
  VIEW_FIELDS_BY_TYPE,
  viewFieldLogLabel,
} from "./view-filters";
import {
  logRangeFromSearch,
  toLogRange,
  LIVE_TAIL,
  isCustomLogRange,
  type LogRange,
} from "./log-range";
import {
  logContextSearch,
  renderLogRange,
  renderLogLabels,
  logFiltersFromSearch,
  searchHref,
  str,
} from "./log-search";

/**
 * A project observability view's URL (w3/m505), in Render's keys:
 * `/project/{prj}/observability/logs/application?savedSearchId=svs-…&r=1h`.
 * `savedSearchId` names the view and `r` the range, Render's `r=live` for
 * Live tail. A custom window is two UTC instants in `r`. Older links put
 * `rangeStart` and `rangeEnd` beside `r=custom`. The temporary search
 * (`q` and `l`) never changes the saved filter document. Every key comes back
 * (undefined when absent or rejected) because the router merges the validated
 * search over the raw one, and a key it omits lingers (w7/m42).
 */
export interface ProjectLogSearch {
  savedSearchId?: string;
  q?: string;
  l?: [string, string][];
  r?: string;
  rangeStart?: string;
  rangeEnd?: string;
  /** The line a View in context link marks (w3/m528): its key. */
  contextLine?: string;
}

// Render uses the saved view's field names in label pairs. Use the same
// allowlist in both directions so a request field cannot reach Application Logs.
function projectLogLabels(
  filters: Partial<Pick<LogFilters, StructuredFilterKey>>,
  viewType: ProjectLogViewType,
): ProjectLogSearch["l"] {
  const pairs: [string, string][] = [];
  for (const field of VIEW_FIELDS_BY_TYPE[viewType]) {
    const key = viewFieldLogLabel(field);
    const value = key && filters[key];
    if (value) pairs.push([field, value]);
  }
  return pairs.length ? pairs : undefined;
}

export function projectLogFilters(search: ProjectLogSearch): LogFilters {
  return logFiltersFromSearch({ text: search.q, ...renderLogLabels(search.l) });
}

export function projectLogFilterSearch(
  filters: LogFilters,
  viewType: ProjectLogViewType,
): Pick<ProjectLogSearch, "q" | "l"> {
  return {
    q: filters.text || undefined,
    l: projectLogLabels(filters, viewType),
  };
}

export function parseProjectLogSearch(
  search: Record<string, unknown>,
  viewType: ProjectLogViewType = SavedSearchType.ApplicationLogs,
): ProjectLogSearch {
  const out: ProjectLogSearch = {
    q: str(search.q),
    l: projectLogLabels(renderLogLabels(search.l), viewType),
    savedSearchId: str(search.savedSearchId),
    r: undefined,
    rangeStart: undefined,
    rangeEnd: undefined,
    contextLine: str(search.contextLine),
  };
  if (search.r === "custom") {
    const start = str(search.rangeStart);
    const end = str(search.rangeEnd);
    if (start && end && parseCustomRange(start, end)) {
      out.r = "custom";
      out.rangeStart = start;
      out.rangeEnd = end;
    }
    return out;
  }
  // Render's own `r` tokens without a bex preset map onto the nearest one,
  // as the Logs tab's alias does.
  const { range } = renderLogRange(search.r);
  out.r = range === "custom" ? str(search.r) : range;
  return out;
}

/** A project Service Metrics view's URL (w3/m508): the view alone, as
 *  Render's page reads it. Its range and filters are the page's own
 *  (w2/m854), so a range a link names is dropped. */
export function parseProjectMetricsSearch(
  search: Record<string, unknown>,
): ProjectLogSearch {
  return {
    savedSearchId: str(search.savedSearchId),
    r: undefined,
    rangeStart: undefined,
    rangeEnd: undefined,
    contextLine: undefined,
  };
}

/** The preset or custom range the URL names, else `fallback`: what a
 *  project Service Metrics view reads. */
export function projectMetricsRange(
  search: ProjectLogSearch,
  fallback: RangeSelection,
): RangeSelection {
  if (search.r === "custom" && search.rangeStart && search.rangeEnd) {
    const custom = parseCustomRange(search.rangeStart, search.rangeEnd);
    if (custom) return custom;
  }
  return parseRangePreset(search.r) ?? fallback;
}

/** The range the URL names, Live tail among them, else `fallback` (the
 *  view's own range, `viewTimeRange`, else Last hour), as a log explorer
 *  reads it: a linked 30m or 12h, which Metrics' views keep, opens on its
 *  nearest log range (`toLogRange`). */
export function projectLogRange(
  search: ProjectLogSearch,
  fallback: RangeSelection,
): LogRange {
  if (search.r === LIVE_TAIL.id) return LIVE_TAIL;
  if (search.r?.includes("~"))
    return logRangeFromSearch(renderLogRange(search.r), fallback);
  return toLogRange(projectMetricsRange(search, fallback));
}

function customRangeKey(start: string, end: string): string {
  const utc = (ms: number) =>
    new Date(ms).toISOString().slice(0, 19).replace("T", "@");
  const from = Date.parse(start);
  // Render writes whole seconds. Keep even the shortest window nonempty.
  const until = Math.max(
    Date.parse(end),
    Math.floor(from / 1000) * 1000 + 1000,
  );
  return utc(from) + "~" + utc(until);
}

/** A range as the URL's keys, every one written so a stale bound clears,
 *  and a View in context mark with it (w3/m528). */
export function projectLogRangeSearch(
  range: LogRange,
): Pick<ProjectLogSearch, "r" | "rangeStart" | "rangeEnd" | "contextLine"> {
  return {
    r: isCustomLogRange(range)
      ? customRangeKey(range.startTime, range.endTime)
      : range.id,
    rangeStart: undefined,
    rangeEnd: undefined,
    contextLine: undefined,
  };
}

/**
 * A project log view's View in context link for a line (w3/m528): the same
 * view, 10 minutes either side of the line, with the line marked. The view's
 * own filter document stays: it is the view, as Render's link keeps the page
 * it is on; only the search and filters typed over it are dropped.
 */
export function projectLogContextHref(
  projectId: string,
  viewType: SavedSearchType,
  savedSearchId: string | undefined,
  line: LogLine,
): string | undefined {
  const context = logContextSearch(line);
  if (!context) return undefined;
  const kind =
    viewType === SavedSearchType.RequestLogs ? "request" : "application";
  return searchHref(`/project/${projectId}/observability/logs/${kind}`, {
    savedSearchId,
    r: customRangeKey(context.rangeStart, context.rangeEnd),
    contextLine: context.contextLine,
  });
}

/**
 * A saved search's own default range when the URL names none: its
 * `timeRange.relative` (Render's shape, w3/083), or the `TIME_RANGE` row a
 * view bex stored before then holds, when the type's Time Range lists it.
 * null otherwise, so a log view stored with 14d, 30d or Metrics' 12h opens
 * on Last hour, as Render's page writes a stored range into its URL only
 * when it is one of the five (`V(P)`, w2/097).
 */
export function viewTimeRange(
  filterDocument: Record<string, unknown> | undefined,
  type: SavedSearchType,
): RangePreset | null {
  const range = documentTimeRange(filterDocument);
  return viewRangePresets(type).find((preset) => preset.id === range) ?? null;
}
