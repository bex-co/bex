import type { LogLine } from "../types";
import { DEFAULT_DATASTORE_LOG_RANGE } from "./datastore-log-range";
import {
  logRangeFromSearch,
  logRangeToSearch,
  parseLogRangeSearch,
  type LogRange,
  type LogRangeSearch,
} from "./log-range";
import {
  logContextSearch,
  renderLogLabels,
  renderLogRange,
  searchHref,
  str,
} from "./log-search";

// The datastore Logs tab's URL state (Postgres + Key Value, w4/228): the shared
// range keys (w6/065), Live tail among them as `range=live` (w3/m537), plus the viewer's own filters — text, instance and, since
// both datastores' lines carry one (w5/m139), level — so
// a filtered datastore view survives a reload and a copied link like the
// service Logs tab's does (w7/m42). Deliberately not the service vocabulary —
// the datastore logs contract refuses service-only filters.
export interface DatastoreLogFilters {
  text: string;
  instance: string;
  level: string;
}

export interface DatastoreLogSearch extends LogRangeSearch {
  text?: string;
  instance?: string;
  level?: string;
  /** The line a View in context link marks (w3/m528): its key. */
  contextLine?: string;
  /**
   * Consumed-alias tombstones (w3/163): the router carries raw query params it
   * doesn't know about into every outbound write (`{...location.search,
   * ...validated}`), so Render's `r` (timeRange), `l` (labels) and `q` (search
   * text) would linger in the URL unless the validated result explicitly
   * overrides them with `undefined`. They leave the URL at the first write.
   */
  r?: undefined;
  l?: undefined;
  q?: undefined;
}

/**
 * Validates the datastore Logs keys off a raw URL search. Every owned key comes
 * back, undefined when absent or rejected, and a numeric-looking text that the
 * router JSON-parsed into a number (`?text=404`) is accepted back as a string.
 *
 * Render's log URL keys (`r` preset/live/custom window, `l` `LEVEL`/`INSTANCE`
 * label filters, `q` search text) are accepted as inbound-only aliases
 * (w3/163): bex's own keys win when both are present, service-only labels in
 * `l` are dropped, and the tombstones clear Render's keys at the first write.
 */
export function parseDatastoreLogSearch(
  search: Record<string, unknown>,
): DatastoreLogSearch {
  const out: DatastoreLogSearch = {
    ...parseLogRangeSearch(search),
    text: undefined,
    instance: undefined,
    level: undefined,
    contextLine: undefined,
    r: undefined,
    l: undefined,
    q: undefined,
  };
  if (!out.range && search.range !== "custom") {
    Object.assign(out, renderLogRange(search.r));
  }
  const labels = renderLogLabels(search.l);
  out.text = str(search.text) ?? str(search.q);
  out.instance = str(search.instance) ?? labels.instance;
  out.level = str(search.level) ?? labels.level;
  out.contextLine = str(search.contextLine);
  return out;
}

/**
 * A Postgres or Key Value Logs page's View in context link for a line
 * (w3/m528): the page with no search or pick, 10 minutes either side of the
 * line, with the line marked. A custom range never tails. Each datastore's
 * Logs is its own page: `/databases/<id>/logs` (w3/m641) and
 * `/keyvalue/<id>/logs` (w3/m649).
 */
export function datastoreLogContextHref(
  kind: "databases" | "keyvalue",
  resource: string,
  line: LogLine,
): string | undefined {
  const context = logContextSearch(line);
  if (!context) return undefined;
  return searchHref(`/${kind}/${resource}/logs`, context);
}

/**
 * The viewer's URL-backed props for a hosting route. `write` merges a patch
 * over the current search; every key in a patch is explicit (undefined clears)
 * because the router retains params an update merely omits (w7/m42).
 */
export function datastoreLogSearchProps(
  search: DatastoreLogSearch,
  write: (patch: DatastoreLogSearch) => void,
): {
  range: LogRange;
  onRangeChange: (range: LogRange) => void;
  filters: DatastoreLogFilters;
  onFiltersChange: (patch: Partial<DatastoreLogFilters>) => void;
  contextLine: string | undefined;
} {
  return {
    range: logRangeFromSearch(search, DEFAULT_DATASTORE_LOG_RANGE),
    // Any change leaves a View in context link's mark behind (w3/m528).
    onRangeChange: (range) =>
      write({ ...logRangeToSearch(range), contextLine: undefined }),
    filters: {
      text: search.text ?? "",
      instance: search.instance ?? "",
      level: search.level ?? "",
    },
    // Only the keys a patch names are written; an emptied one is cleared.
    onFiltersChange: (patch) =>
      write({
        ...Object.fromEntries(
          Object.entries(patch).map(([key, value]) => [
            key,
            value || undefined,
          ]),
        ),
        contextLine: undefined,
      }),
    contextLine: search.contextLine,
  };
}
