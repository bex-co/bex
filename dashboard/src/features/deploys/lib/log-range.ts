import {
  customRangeKey,
  logContextSearch,
  renderLogRange,
  searchHref,
  str,
} from "@/features/logs/lib/log-search";
import { logRecordId } from "@/features/logs/lib/map";
import type { LogLine } from "@/features/logs/types";

// Relative presets ask for the service's logs. An absent range reads the
// deploy's own window. A fixed context keeps the scope of its source.
export const LOG_RANGES = ["15m", "1h", "6h", "24h", "7d"] as const;

export type LogRange = (typeof LOG_RANGES)[number];

const RANGE_MS: Record<LogRange, number> = {
  "15m": 15 * 60 * 1000,
  "1h": 60 * 60 * 1000,
  "6h": 6 * 60 * 60 * 1000,
  "24h": 24 * 60 * 60 * 1000,
  "7d": 7 * 24 * 60 * 60 * 1000,
};

// Feature-prefixed i18n keys, one per range (single-brace interpolation would
// force pluralized unit strings; five explicit keys read better in both
// locales).
export const RANGE_LABEL_KEYS: Record<LogRange, string> = {
  "15m": "deploys.logRangeLast15m",
  "1h": "deploys.logRangeLast1h",
  "6h": "deploys.logRangeLast6h",
  "24h": "deploys.logRangeLast24h",
  "7d": "deploys.logRangeLast7d",
};

/** Validates an unknown search-param value; anything unrecognized => undefined
 *  (the deploy window), never a crash on a hand-edited URL. */
export function parseLogRange(value: unknown): LogRange | undefined {
  return LOG_RANGES.find((r) => r === value);
}

/** The RFC3339 start of a relative range ending now. */
export function rangeStart(range: LogRange, now = Date.now()): string {
  return new Date(now - RANGE_MS[range]).toISOString();
}

export interface DeployLogContext {
  startTime: string;
  endTime: string;
  center?: string;
  recordId?: string;
  maximized?: boolean;
  serviceWide?: boolean;
}

export type DeployLogRange = LogRange | DeployLogContext;

interface DeployLogSearch {
  r?: string;
  c?: string;
  p?: string;
  m?: "max";
  scope?: "service";
}

function customWindow(value: unknown) {
  const { rangeStart, rangeEnd } = renderLogRange(value);
  return rangeStart && rangeEnd
    ? { startTime: rangeStart, endTime: rangeEnd }
    : undefined;
}

// The router merges validated keys over the raw URL, so reject invalid
// values explicitly. A stray scope flag must never widen a deploy read.
export function parseDeployLogSearch(
  search: Record<string, unknown>,
): DeployLogSearch {
  const window = customWindow(search.r);
  const p = str(search.p);
  const at = p ? Date.parse(p) : NaN;
  const center =
    window &&
    p &&
    /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z$/.test(p) &&
    at >= Date.parse(window.startTime) &&
    at < Date.parse(window.endTime) &&
    new Date(at).toISOString().slice(0, 19) === p.slice(0, 19)
      ? p
      : undefined;
  return {
    r: window ? str(search.r) : parseLogRange(search.r),
    c: center ? str(search.c) : undefined,
    p: center,
    m: window && search.m === "max" ? "max" : undefined,
    scope: center && search.scope === "service" ? "service" : undefined,
  };
}

export function deployLogRange(
  search: DeployLogSearch,
): DeployLogRange | undefined {
  const window = customWindow(search.r);
  return window
    ? {
        ...window,
        center: search.p,
        recordId: search.c,
        maximized: search.m === "max",
        serviceWide: search.scope === "service",
      }
    : parseLogRange(search.r);
}

export function deployLogContextHref(
  path: string,
  line: LogLine,
  maximized: boolean,
  serviceWide: boolean,
) {
  const context = logContextSearch(line);
  if (!context) return undefined;
  return searchHref(path, {
    r: customRangeKey(context.rangeStart, context.rangeEnd),
    c: logRecordId(line),
    p: new Date(line.timestamp).toISOString(),
    m: maximized ? "max" : undefined,
    scope: serviceWide ? "service" : undefined,
  });
}
