import type { en } from "@/i18n";
import type { AnsiSpan } from "./lib/ansi";

// A single rendered log line — the flat shape the viewer draws, mapped from
// either bex-api's GraphQL `LogEntry` (history) or an SSE `renderLog` frame
// (live tail). `key` is the client-side dedupe key: the backend's record id
// when it sent one, else the millisecond-normalized timestamp|instance|message
// bucket (see lineKey/logLineKey in lib/map.ts), so a line that appears in both
// the last historical page and the live stream — or twice on a tail reconnect
// replay — is drawn once.
export interface LogLine {
  key: string;
  timestamp: string; // RFC3339Nano, or "" when the source omitted it
  instance: string; // replica id (Render's `[bv612]`), or ""
  message: string;
  // Parsed ANSI spans, computed ONCE at ingest (`makeLogLine`) rather than
  // re-parsing the whole buffer on every live-tail render (w9/m63 t001). `null`
  // for a line with nothing to interpret — the common app line renders as a
  // bare text node, byte-identical to the pre-parse DOM.
  spans: AnsiSpan[] | null;
  // The line's resource id (REST's `resource` label, Render's SERVICE): a
  // project view reads several resources and names each line's (w3/m505).
  // "" when the source did not say.
  resource: string;
  type: string; // Render log type: `app`, `request`, `build`, or `postgres`
  // Request/HTTP-line labels (populated for `type=request`; empty for app
  // lines). The Logs viewer renders a request line as method/status chips
  // instead of the raw Traefik JSON (w5/008, docs/ADR010-observability.md).
  level: string; // app-line severity (info/warn/error/…), or ""
  method: string; // request HTTP method, or ""
  statusCode: string; // request HTTP status, or ""
  host: string; // request host, or ""
  path: string; // request path, or ""
}

/**
 * A project observability view's read scope (w3/m505): bex-api resolves the
 * project's resources the view's filter document keeps, server-side, for the
 * history query and the live tail alike — the client never names them, nor a
 * region: every resource runs in bex's one data center (ADR128 D5).
 */
export interface ProjectLogScope {
  project: string;
  filterDocument: Record<string, unknown>;
}

/** One resource a project view read, as `logs(...).resources` lists it. */
export interface LogResource {
  id: string;
  name: string;
  /** A service type (web_service, cron_job, …), `postgres` or `key_value`. */
  type: string;
  environmentId: string | null;
}

// The type filter, matching Render's Logs dropdown (All / Application / Request).
// With the durable store wired (prod) `request` returns real Traefik access
// lines; without it (local dev) it 503s — an honest state the viewer renders as
// "request logs need the log store" (docs/ADR010-observability.md). `all` is the
// no-filter sentinel — sent as an absent `type` arg.
// `build` streams the in-flight build Job's pod stdout via SSE (w3/m14) — only
// used by the deploy detail page's live build pane, not the Logs tab filter UI.
export const LOG_TYPE_ALL = "all";

// The most lines one `logs(...)` page carries (bex-api's cap, Render's paging
// range). A page with fewer lines that still reports `hasMore` is a time-boxed
// search that stopped early, not a capped one (w4/m140).
export const LOG_PAGE_SIZE = 100;

// bex-api's `textMode=display` (w4/m189, a Bex extension): match `text`
// against the terminal-display message — what a log row shows after ANSI
// styling and carriage-return overwrite — instead of the raw bytes. Opt-in per
// reader; omitted keeps the raw contract the CLI and API clients rely on.
export const LOG_TEXT_MODE_DISPLAY = "display";
export type LogTextMode = typeof LOG_TEXT_MODE_DISPLAY;
export const LOG_TYPE_APP = "app";
export const LOG_TYPE_REQUEST = "request";
// Build is not offered in the service Logs-tab dropdown; deploy detail uses it
// internally to follow the active build pod (w3/m14).
export const LOG_TYPE_BUILD = "build";

export type LogTypeFilter =
  | typeof LOG_TYPE_ALL
  | typeof LOG_TYPE_APP
  | typeof LOG_TYPE_REQUEST
  | typeof LOG_TYPE_BUILD;

// LOG_TYPE_BUILD is intentionally absent — it is not a user-selectable type in
// the Logs filter bar; it is only used by the deploy page's live build pane.
export const LOG_TYPE_FILTERS = [
  LOG_TYPE_ALL,
  LOG_TYPE_APP,
  LOG_TYPE_REQUEST,
] as const satisfies LogTypeFilter[];

/** Each type's name, in the bar's dropdown and its loading frame. */
export const LOG_TYPE_LABEL_KEYS: Record<
  (typeof LOG_TYPE_FILTERS)[number],
  keyof typeof en
> = {
  [LOG_TYPE_ALL]: "logs.typeAll",
  [LOG_TYPE_APP]: "logs.typeApplication",
  [LOG_TYPE_REQUEST]: "logs.typeRequest",
};

// The discoverable log labels the filter dropdowns query values for
// (`logLabelValues`) — Render's filter vocabulary. `host` is read from request
// lines; the rest are stream labels the shipper attaches
// (docs/ADR010-observability.md § Log filters).
export const LOG_LABEL_LEVEL = "level";
export const LOG_LABEL_INSTANCE = "instance";
export const LOG_LABEL_METHOD = "method";
export const LOG_LABEL_STATUS_CODE = "statusCode";
export const LOG_LABEL_HOST = "host";

// The Logs-tab filter state. Each structured filter is single-valued in the UI
// ("" = no filter) and sent to bex-api as a single-element list — the same
// single-select + "all"-sentinel shape the metrics filter bar uses. `path` is a
// free-text request-path filter (too high-cardinality for a dropdown, so Render
// keeps it a text input); the rest are dropdowns fed by `logLabelValues`.
export interface LogFilters {
  type: LogTypeFilter;
  text: string;
  level: string;
  instance: string;
  method: string;
  statusCode: string;
  path: string;
  /** Request host (Render's `host` log filter; w4/538), like path a free-text
   *  pattern with `*` wildcards or `/RE2/`. */
  host: string;
}

// The five structured filter fields (everything but the type dropdown and the
// free-text search) — the ONE list that drives the URL schema (log-search.ts),
// the Filters popover rows + active chips (log-filter-bar.tsx), and the
// filtered-empty-state check (log-viewer.tsx). Adding a filter field here fans
// out to all of them; a hand-copied list would silently drift (w7/m42).
export const STRUCTURED_FILTER_KEYS = [
  "level",
  "method",
  "statusCode",
  "instance",
  "path",
  "host",
] as const;
export type StructuredFilterKey = (typeof STRUCTURED_FILTER_KEYS)[number];

// The label of each structured filter: one row each in the service Logs tab's
// Filters popover, and one removable chip each while active in any explorer.
export const STRUCTURED_LABEL_KEYS: Record<
  StructuredFilterKey,
  keyof typeof en
> = {
  level: "logs.levelLabel",
  method: "logs.methodLabel",
  statusCode: "logs.statusCodeLabel",
  instance: "logs.instanceLabel",
  path: "logs.pathLabel",
  host: "logs.hostLabel",
};

export const EMPTY_LOG_FILTERS: LogFilters = {
  type: LOG_TYPE_ALL,
  text: "",
  level: "",
  instance: "",
  method: "",
  statusCode: "",
  path: "",
  host: "",
};

// The structured filters that select which lines a tail streams: all but
// `instance`, a pod name.
const LINE_FILTER_KEYS = STRUCTURED_FILTER_KEYS.filter(
  (key) => key !== "instance",
);

// Only request lines carry a method, status code, path or host.
const REQUEST_FILTER_KEYS = LINE_FILTER_KEYS.filter((key) => key !== "level");

/**
 * filters for a service that receives no public requests: a request type
 * reads as application logs, and the request-line filters are cleared.
 */
export function withoutRequestFilters(filters: LogFilters): LogFilters {
  const out: LogFilters = {
    ...filters,
    type: filters.type === LOG_TYPE_REQUEST ? LOG_TYPE_APP : filters.type,
  };
  for (const key of REQUEST_FILTER_KEYS) out[key] = "";
  return out;
}

/** Filters for a resource whose Logs explorer has no instance filter. */
export function withoutInstanceFilter(filters: LogFilters): LogFilters {
  return filters.instance === "" ? filters : { ...filters, instance: "" };
}

// Whether bex-api refuses the live stream for this filter set, mirroring its
// subscribe routing exactly (w8/m147): as in history, the request filters
// select request lines (streamed from the log store's poll, w4/m237) and
// `level` selects app lines and request lines, whose level is their status
// class (w4/584). So every view tails live except one whose type cannot
// carry a filter: a request filter on the app view.
export function liveTailUnsupported(f: LogFilters): boolean {
  if (f.type === LOG_TYPE_APP) {
    return REQUEST_FILTER_KEYS.some((key) => f[key] !== "");
  }
  return false;
}

// The line-selecting filter values as one identity string — the live tail's
// readerKey: a change must clear lines streamed for the previous query, and
// for a combination bex-api refuses it pauses the tail (w4/m192).
export function lineFilterKey(f: LogFilters): string {
  return LINE_FILTER_KEYS.map((key) => f[key]).join("|");
}

/**
 * The filters a service's Logs tab opens on from its URL (w3/101). A service
 * that also has request logs (a web service) opens on Application logs when
 * the URL names no type, as Render's explorer turns its initial `all` into
 * `app` for a resource that offers both. The URL never names All logs, so
 * All logs picked in the dropdown lasts until a reload, as on Render.
 */
export function withOpeningLogType(
  filters: LogFilters,
  servesRequests: boolean,
): LogFilters {
  return servesRequests && filters.type === LOG_TYPE_ALL
    ? { ...filters, type: LOG_TYPE_APP }
    : filters;
}

// Whether a search or a structured filter narrows the lines: the no-match
// copy and its Clear filters. A log type alone is not a search, as in
// Render's "No matching logs" (its search value or labels, w3/101).
export function hasLogSearch(f: LogFilters): boolean {
  return f.text !== "" || STRUCTURED_FILTER_KEYS.some((key) => f[key] !== "");
}

// Whether any filter, the log type included, narrows the visible log set:
// what offers View in context, as Render's `hasActiveSearchFilters` does.
export function hasActiveLogFilters(f: LogFilters): boolean {
  return f.type !== LOG_TYPE_ALL || hasLogSearch(f);
}

/** Render's eight levels (render.com/docs/logging), in its order: the values
 *  an App or request line's `level` label takes (w3/086), and the service
 *  Logs tab's Level choices. */
export const APP_LOG_LEVELS = [
  "debug",
  "info",
  "notice",
  "warning",
  "error",
  "critical",
  "alert",
  "emergency",
] as const;

/** The datastore pipelines' level buckets: the values a Postgres record's or
 *  a Valkey line's `level` label takes. */
export const LOG_LEVELS = ["debug", "info", "warning", "error"] as const;

/** The service Logs tab's Method choices: the nine methods Render's
 *  `logValues` answers for `method` on every resource, in its order, which
 *  bex's `logLabelValues` answers too (w6/344), so the list reads the same
 *  before and after discovery answers. */
export const LOG_METHODS = [
  "GET",
  "HEAD",
  "POST",
  "PUT",
  "DELETE",
  "CONNECT",
  "OPTIONS",
  "TRACE",
  "PATCH",
] as const;
