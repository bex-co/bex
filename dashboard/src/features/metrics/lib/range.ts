import type { en } from "@/i18n";

export interface RangePreset {
  id: "30m" | "1h" | "4h" | "12h" | "24h" | "2d" | "7d" | "14d" | "30d";
  spanSeconds: number;
  resolutionSeconds: number;
}

// Render's preset ladder, captured live 2026-07-17 (w5/m42): 30 min / hour /
// 4 hours / 12 hours / 24 hours / 2 days / 7 days / 14 days, plus "Last 30 days"
// (w5/m56). Render's "Custom" is a separate absolute range (see CustomRange).
// A preset's own resolution scales with span (~120 points): it is how often a
// live window slides (useLiveRange), and the step of the pages that do not
// read at Render's (metricsResolutions below: a service's and a project's
// Metrics do). Display labels live in RANGE_LABEL_KEYS below (i18n).
//
// How far back a range may reach follows the workspace plan, as on Render
// (Hobby 7 days, Pro 14, Scale and Enterprise 30): the Metrics and Logs pickers
// each pass the window bex-api reports as a RangeBound (w7/m427, w9/m389), so
// wider presets are disabled, and bex-api floors every read at the same window.
export const RANGE_PRESETS: RangePreset[] = [
  { id: "30m", spanSeconds: 30 * 60, resolutionSeconds: 15 },
  { id: "1h", spanSeconds: 60 * 60, resolutionSeconds: 30 },
  { id: "4h", spanSeconds: 4 * 60 * 60, resolutionSeconds: 120 },
  { id: "12h", spanSeconds: 12 * 60 * 60, resolutionSeconds: 300 },
  { id: "24h", spanSeconds: 24 * 60 * 60, resolutionSeconds: 720 },
  { id: "2d", spanSeconds: 2 * 24 * 60 * 60, resolutionSeconds: 1440 },
  { id: "7d", spanSeconds: 7 * 24 * 60 * 60, resolutionSeconds: 5040 },
  { id: "14d", spanSeconds: 14 * 24 * 60 * 60, resolutionSeconds: 10080 },
  { id: "30d", spanSeconds: 30 * 24 * 60 * 60, resolutionSeconds: 21600 },
];

// Each preset's display label, the range pickers' and a view editor's
// (w3/m507) one table.
export const RANGE_LABEL_KEYS: Record<RangePreset["id"], keyof typeof en> = {
  "30m": "metrics.rangeLast30Minutes",
  "1h": "metrics.rangeLastHour",
  "4h": "metrics.rangeLast4Hours",
  "12h": "metrics.rangeLast12Hours",
  "24h": "metrics.rangeLast24Hours",
  "2d": "metrics.rangeLast2Days",
  "7d": "metrics.rangeLast7Days",
  "14d": "metrics.rangeLast14Days",
  "30d": "metrics.rangeLast30Days",
};

/** The range picker's width, ready or in a loading frame: it grows with its
 *  label, which German and Russian write longer (w3-routine/306). */
export const RANGE_SELECT_WIDTH_CLASS = "w-auto min-w-40";

/** What the picker adds on a custom window, whose text is twice a preset's: it
 *  keeps that width up to its row's, so on a phone the row's other controls
 *  wrap under it instead of squeezing it to nothing, and a window wider than
 *  the phone takes a second line (w3-routine/320). */
export const CUSTOM_RANGE_CLASS =
  "max-w-full tabular-nums max-sm:min-h-8 max-sm:flex-none max-sm:py-0.5 max-sm:data-[size=sm]:h-auto";

export const DEFAULT_RANGE_PRESET = RANGE_PRESETS[3]; // "12h" — Render's own default

// Render's "Recent Metrics" cards, the Scaling page's and the Disk tab's, read
// the past 48 hours (its `Bt("2d")`; docs/render-artifacts/disks.md,
// manual-scaling.md, w7/m43, w35/m827), distinct from the 12h default on the
// dedicated Metrics tabs.
export const RECENT_METRICS_RANGE_PRESET = RANGE_PRESETS[5]; // "2d" (48 hours)

/**
 * The ladder of a bandwidth-only Metrics page (w4/766): a Free service's or
 * a static site's, whose only chart is Outbound Bandwidth. Render's
 * `service-metrics-utils` builds the range items with `ut(hasBandwidthOnly)`,
 * which drops Last 30 minutes, Last hour and Last 4 hours there. Its page
 * then shows a range the list lacks as the list's first, Last 12 hours
 * (`ServiceMetrics`, read 2026-12-01).
 */
export const BANDWIDTH_ONLY_RANGE_PRESETS = RANGE_PRESETS.filter(
  (preset) => preset.id !== "30m" && preset.id !== "1h" && preset.id !== "4h",
);

export type RangePresetID = RangePreset["id"];

const TWELVE_HOURS_SECONDS = 12 * 60 * 60;

/**
 * The range a young service's Metrics page opens on (w4/769), Render's `Wt`
 * (`service-metrics-utils`, read 2026-12-01): the first of Last 30 minutes,
 * Last hour, Last 4 hours and Last 12 hours whose span covers the service's
 * age at `nowMs`. Null at 12 hours or more, for a creation time in the
 * future, and for one it cannot read: the page then opens on its default.
 */
export function youngServiceRangePreset(
  createdAt: string | null | undefined,
  nowMs: number,
): RangePreset | null {
  if (!createdAt) return null;
  const ageSeconds = (nowMs - Date.parse(createdAt)) / 1000;
  if (
    !Number.isFinite(ageSeconds) ||
    ageSeconds < 0 ||
    ageSeconds >= TWELVE_HOURS_SECONDS
  ) {
    return null;
  }
  return (
    RANGE_PRESETS.find((preset) => preset.spanSeconds >= ageSeconds) ?? null
  );
}

/** Returns the relative range named by a URL value from `presets`, or null. */
export function parseRangePreset(
  value: unknown,
  presets: readonly RangePreset[] = RANGE_PRESETS,
): RangePreset | null {
  if (typeof value !== "string") return null;
  return presets.find((preset) => preset.id === value) ?? null;
}

/**
 * An absolute [startTime, endTime] window — Render's "Custom" range (w5/m56).
 * Unlike a preset it never slides with wall-clock time; the picker resolves the
 * resolution from the span so a custom chart stays as readable as a preset one.
 */
export interface CustomRange {
  id: "custom";
  startTime: string; // ISO
  endTime: string; // ISO
  resolutionSeconds: number;
}

/** A range selection: a relative preset or an absolute custom window. */
export type RangeSelection = RangePreset | CustomRange;

export function isCustomRange(range: RangeSelection): range is CustomRange {
  return range.id === "custom";
}

// The widest custom window bex offers by default — 30 days, matching
// BEX_MAX_QUERY_HOURS' default (lego/backend/cmd/api/config.go). The backend
// clamps a longer window to its cap (w6/m869); this guard keeps the picker
// from offering a start the read would not reach.
export const MAX_CUSTOM_RANGE_HOURS = 720;

/**
 * How far back a range may reach. Presets wider than `maxSpanSeconds` are
 * disabled, and a custom range may not start before the floor
 * (`boundFloorMs`): `maxSpanSeconds` back from now, or `notBeforeMs` while
 * that is later. `hint` is one line the picker shows about the bound.
 */
export interface RangeBound {
  maxSpanSeconds: number;
  notBeforeMs?: number;
  hint?: string;
}

/** Whether a preset fits inside the bound (no bound: every preset does). */
export function presetWithinBound(
  preset: RangePreset,
  bound: RangeBound | undefined,
): boolean {
  return !bound || preset.spanSeconds <= bound.maxSpanSeconds;
}

/** The earliest instant a range may start at, at `nowMs`. */
export function boundFloorMs(bound: RangeBound, nowMs: number): number {
  return Math.max(bound.notBeforeMs ?? 0, nowMs - bound.maxSpanSeconds * 1000);
}

/** ~120 buckets for any span, floored at 1s so a tiny window still steps. */
export function resolutionForSpan(spanSeconds: number): number {
  return Math.max(1, Math.round(spanSeconds / 120));
}

/** The two steps a Metrics page reads a window at, in seconds. */
export interface MetricsResolutions {
  /** CPU, memory, instances and disk. */
  app: number;
  /** Total Requests and Response Times. */
  request: number;
}

/**
 * The steps Render's Metrics pages read a window at (its metrics chunk's `Q`
 * and `$`, read 2026-12-20; docs/render-artifacts/metrics-page.md): the app
 * step, 30 s up to 12 hours, 60 s up to 2 days, 600 s up to 7 days and 3600 s
 * beyond; the request step, 240 s up to 12 hours, 1800 s up to 2 days and
 * 86400 s beyond. A preset and a custom window alike take them from their
 * span. A service's page and a project's read at them (w22/108).
 */
export function metricsResolutions(window: {
  startTime: string;
  endTime: string;
}): MetricsResolutions {
  const span =
    (Date.parse(window.endTime) - Date.parse(window.startTime)) / 1000;
  const hours = (n: number) => n * 60 * 60;
  if (span <= hours(12)) return { app: 30, request: 240 };
  if (span <= hours(48)) return { app: 60, request: 1800 };
  if (span <= hours(7 * 24)) return { app: 600, request: 86400 };
  return { app: 3600, request: 86400 };
}

export type CustomRangeError = "order" | "tooLong";

/**
 * Builds an absolute custom range from two ISO instants, or an error token the
 * caller maps to a message: the end must be after the start, and the window may
 * not exceed MAX_CUSTOM_RANGE_HOURS.
 */
export function makeCustomRange(
  startTime: string,
  endTime: string,
): CustomRange | CustomRangeError {
  const start = new Date(startTime).getTime();
  const end = new Date(endTime).getTime();
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) {
    return "order";
  }
  const spanSeconds = (end - start) / 1000;
  if (spanSeconds > MAX_CUSTOM_RANGE_HOURS * 3600) return "tooLong";
  return {
    id: "custom",
    startTime: new Date(start).toISOString(),
    endTime: new Date(end).toISOString(),
    resolutionSeconds: resolutionForSpan(spanSeconds),
  };
}

// A chart zoom (w37/m925), as Render's Metrics pages zoom (its `ut` and `rn`,
// `metrics-*.js`, read 2026-12-10; docs/render-artifacts/metrics-page.md).
const SECOND_MS = 1000;
const MINUTE_MS = 60 * SECOND_MS;
const HOUR_MS = 60 * MINUTE_MS;
/** Render's narrowest zoom: a narrower one widens to this about its midpoint. */
export const MIN_ZOOM_SPAN_MS = 30 * SECOND_MS;

/** [startMs, endMs] in order, at least MIN_ZOOM_SPAN_MS wide (Render's `ut`). */
export function zoomWindow(aMs: number, bMs: number): [number, number] {
  const start = Math.min(aMs, bMs);
  const end = Math.max(aMs, bMs);
  if (end - start >= MIN_ZOOM_SPAN_MS) return [start, end];
  const mid = start + (end - start) / 2;
  return [mid - MIN_ZOOM_SPAN_MS / 2, mid + MIN_ZOOM_SPAN_MS / 2];
}

/**
 * The window an event cluster's badge zooms to: its first event to its last,
 * each side padded by Render's `rn` for the cluster's span (under 5 minutes
 * 10 seconds, under an hour a minute, under a day 10 minutes, else an hour),
 * then no narrower than Render's 30 seconds.
 */
export function clusterZoomWindow(timesMs: number[]): [number, number] {
  const first = Math.min(...timesMs);
  const last = Math.max(...timesMs);
  const span = last - first;
  const pad =
    span < 5 * MINUTE_MS
      ? 10 * SECOND_MS
      : span < HOUR_MS
        ? MINUTE_MS
        : span < 24 * HOUR_MS
          ? 10 * MINUTE_MS
          : HOUR_MS;
  return zoomWindow(first - pad, last + pad);
}

/** A zoom as the page's custom range, or null for a window it cannot hold. */
export function zoomRange(aMs: number, bMs: number): CustomRange | null {
  if (!Number.isFinite(aMs) || !Number.isFinite(bMs)) return null;
  const [start, end] = zoomWindow(aMs, bMs);
  const made = makeCustomRange(
    new Date(Math.round(start)).toISOString(),
    new Date(Math.round(end)).toISOString(),
  );
  return typeof made === "string" ? null : made;
}

/** Reconstructs a stored custom range from ISO start/end, or null if invalid. */
export function parseCustomRange(
  startTime: unknown,
  endTime: unknown,
): CustomRange | null {
  if (typeof startTime !== "string" || typeof endTime !== "string") return null;
  const made = makeCustomRange(startTime, endTime);
  return typeof made === "string" ? null : made;
}

/**
 * The shared URL shape for a persisted range selection (w6/065): `range` names
 * a preset id or `"custom"`, with `rangeStart`/`rangeEnd` carrying a custom
 * window's ISO bounds. This is the same key vocabulary the Logs page's
 * LogSearch uses (features/logs/lib/log-search.ts) — minus its Logs-specific
 * `r` Render alias — so Metrics and the datastore log viewers stay
 * deep-linkable in one spelling.
 */
export interface RangeSearch {
  range?: RangePresetID | "custom";
  rangeStart?: string;
  rangeEnd?: string;
}

/** Every range key, undefined: what a validator returns for a rejected range. */
export const CLEARED_RANGE_SEARCH = {
  range: undefined,
  rangeStart: undefined,
  rangeEnd: undefined,
} as const satisfies RangeSearch;

/**
 * Validates the shared range keys off a raw URL search object. Malformed or
 * unknown values come back undefined, so a bad link renders the surface's
 * default range, and a custom range is kept only when both bounds reconstruct
 * a valid window. parseLogSearch reads the range through it too.
 */
export function parseRangeSearch(search: Record<string, unknown>): RangeSearch {
  if (search.range === "custom") {
    const start =
      typeof search.rangeStart === "string" ? search.rangeStart : undefined;
    const end =
      typeof search.rangeEnd === "string" ? search.rangeEnd : undefined;
    if (start && end && parseCustomRange(start, end)) {
      return { range: "custom", rangeStart: start, rangeEnd: end };
    }
    return { ...CLEARED_RANGE_SEARCH };
  }
  return { ...CLEARED_RANGE_SEARCH, range: parseRangePreset(search.range)?.id };
}

/**
 * A Metrics page's search (w3/m707): bex's range keys, plus Render's `t`,
 * which its Metrics URL names its window by (its metrics filters'
 * `timeRange` key, Render's dashboard bundle, read 2026-11-27): a preset id
 * (`?t=7d`), or a custom window as `<startMs>,<endMs>`, which Render's
 * Instance failed card links. bex's own keys win; `t` comes back undefined
 * so it leaves the URL on the page's first write, and a value bex cannot
 * read is dropped, so the page opens on its default window.
 */
export interface MetricsRangeSearch extends RangeSearch {
  t?: undefined;
}

export function parseMetricsRangeSearch(
  search: Record<string, unknown>,
): MetricsRangeSearch {
  const own = parseRangeSearch(search);
  const ownNamed = own.range !== undefined || search.range === "custom";
  return { ...(ownNamed ? own : renderMetricsRange(search.t)), t: undefined };
}

/** Render's Metrics `t`: a preset id or `<startMs>,<endMs>`. */
function renderMetricsRange(value: unknown): RangeSearch {
  if (typeof value !== "string") return { ...CLEARED_RANGE_SEARCH };
  const preset = parseRangePreset(value);
  if (preset) return { ...CLEARED_RANGE_SEARCH, range: preset.id };
  const bounds = /^(\d+),(\d+)$/.exec(value);
  const custom = bounds && parseCustomRange(isoAt(bounds[1]), isoAt(bounds[2]));
  return custom
    ? {
        range: "custom",
        rangeStart: custom.startTime,
        rangeEnd: custom.endTime,
      }
    : { ...CLEARED_RANGE_SEARCH };
}

/** Epoch milliseconds as ISO, or null past a Date's range. */
function isoAt(ms: string): string | null {
  const date = new Date(Number(ms));
  return Number.isNaN(date.getTime()) ? null : date.toISOString();
}

/**
 * Render's older Metrics URL, `/metrics/<period>` (w3/m707): its `xSe`
 * rewrites the path to `?t=<range>` from this table (`eC`, read 2026-11-27),
 * and drops a period the table lacks, which opens the default window.
 */
const RENDER_METRICS_PERIODS: Readonly<Record<string, RangePresetID>> = {
  "5m": "30m",
  "15m": "30m",
  "30m": "30m",
  "1h": "1h",
  "4h": "4h",
  "12h": "12h",
  "24h": "24h",
  "2d": "2d",
  "1w": "7d",
};

/** The range a Render `/metrics/<period>` opens on, as the search keys its
 *  landing sets, or undefined for a period the table lacks (above). */
export function metricsPeriodSearch(
  period: string | undefined,
): { range: RangePresetID } | undefined {
  return period !== undefined && Object.hasOwn(RENDER_METRICS_PERIODS, period)
    ? { range: RENDER_METRICS_PERIODS[period] }
    : undefined;
}

/** Restores the selection a validated RangeSearch names, else the caller's
 *  surface default (absent/dropped params keep today's behavior). A preset
 *  the surface's picker does not list (`presets`) also opens the default. */
export function rangeFromSearch(
  search: RangeSearch,
  defaultRange: RangeSelection,
  presets: readonly RangePreset[] = RANGE_PRESETS,
): RangeSelection {
  if (search.range === "custom" && search.rangeStart && search.rangeEnd) {
    const custom = parseCustomRange(search.rangeStart, search.rangeEnd);
    if (custom) return custom;
  }
  return parseRangePreset(search.range, presets) ?? defaultRange;
}

/**
 * Serializes a selection into the shared URL keys. Every key is written
 * explicitly — `undefined` for the non-custom case — because the router
 * retains params an update merely omits (w7/m42), so switching custom → preset
 * must actively clear the stale bounds.
 */
export function rangeToSearch(range: RangeSelection): RangeSearch {
  return {
    range: range.id,
    rangeStart: isCustomRange(range) ? range.startTime : undefined,
    rangeEnd: isCustomRange(range) ? range.endTime : undefined,
  };
}

// A relative window is just a span + a bucket size — the preset `id` is a
// picker/URL concern, so consumers with a fixed window (e.g. the Scaling
// page's 48h Recent Metrics, w7/m43) can pass a bare window without minting a
// fake preset id.
export type RangeWindow = Pick<
  RangePreset,
  "spanSeconds" | "resolutionSeconds"
>;

/** Resolves a window into the startTime/endTime/resolutionSeconds query args. */
export function resolveRange(preset: RangeWindow, now: Date) {
  const end = now.toISOString();
  const start = new Date(
    now.getTime() - preset.spanSeconds * 1000,
  ).toISOString();
  return {
    startTime: start,
    endTime: end,
    resolutionSeconds: preset.resolutionSeconds,
  };
}
