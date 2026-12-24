import type { LogLine } from "../types";
import { compareLogTimestamps, LogIdentity } from "./map";
import { logRecordText } from "./log-rows";

// Render's Download logs (w4/m885), as its dashboard bundle's
// useDownloadLogs-*.js and the four containers that call it read on
// 2026-12-09: a deploy's or a build's window, read oldest first, saved as a
// plain-text `.log` file of at most 200 pages of 1,000 lines.

/** Render's page (`w`): 1,000 lines a `logs` read, which bex-api's GraphQL
 *  serves a read of one resource (w4/820). */
export const LOG_DOWNLOAD_PAGE_SIZE = 1_000;

/** Render's cap: 200 pages of 1,000 lines (`E = w * T`). */
export const LOG_DOWNLOAD_MAX_LINES = 200 * LOG_DOWNLOAD_PAGE_SIZE;

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

/** How long after a build's creation Render's download reads it. */
const BUILD_WINDOW_MS = 2 * HOUR_MS;

/** One `logs` read the download merges: one log type of one resource. */
export interface LogDownloadLeg {
  resource: string;
  type: string;
  /** Scopes a build or pre-deploy read to one deploy (w21/m324). */
  deployId?: string;
  /** Scopes a Build Source read to its builds (w2/m611). */
  build?: string[];
  /** Where this leg ends when later than the target's `end`: a build
   *  canceled while it ran prints past the cancel (w32/123). */
  end?: string;
}

/** What Download logs saves: a window of one or more `logs` reads. */
export interface LogDownloadTarget {
  /** The resource whose workspace plan bounds the read and the expiry. */
  retentionResource: string;
  legs: LogDownloadLeg[];
  start: string;
  /** null while the deploy or build runs: the read goes on to now. */
  end: string | null;
  fileName: string;
}

/** One page of one leg, oldest first. */
export interface LogDownloadPage {
  lines: LogLine[];
  hasMore: boolean;
  nextStartTime: string;
}

/** Reads one leg's page from `startTime` on. */
export type ReadLogDownloadPage = (
  startTime: string,
) => Promise<LogDownloadPage>;

function shiftedISO(iso: string, ms: number): string {
  return new Date(Date.parse(iso) + ms).toISOString();
}

/** A minute before `iso`: Render's download starts there. */
export function minuteBefore(iso: string): string {
  return shiftedISO(iso, -MINUTE_MS);
}

/** A minute after `iso`: Render's deploy download ends there. */
export function minuteAfter(iso: string): string {
  return shiftedISO(iso, MINUTE_MS);
}

/** Two hours after `iso`: Render's build download ends there. */
export function buildWindowEnd(iso: string): string {
  return shiftedISO(iso, BUILD_WINDOW_MS);
}

/** The later of two instants. */
export function laterISO(a: string, b: string): string {
  return Date.parse(a) >= Date.parse(b) ? a : b;
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

/** Render's file name part: lowercased, every run of other characters a
 *  dash, no leading or trailing dash or dot. */
function fileNamePart(part: string): string {
  return part
    .toLowerCase()
    .replace(/[^a-z0-9._]+/g, "-")
    .replace(/^[-.]+|[-.]+$/g, "");
}

/**
 * Render's file name: the parts that are left after cleaning, then `time` as
 * `YYYY-MM-DD-HHmm` in the browser's time zone (dayjs's default), joined with
 * dashes, ending in `.log`: `web-deploy-abc1234-2026-12-09-1430.log`.
 */
export function logDownloadFileName(
  parts: ReadonlyArray<string | null | undefined>,
  time: string | null,
): string {
  const names = parts.flatMap((part) => {
    const name = part ? fileNamePart(part) : "";
    return name ? [name] : [];
  });
  const at = time ? new Date(time) : null;
  if (at && !Number.isNaN(at.getTime())) {
    // A numeric stamp, not words: no dashboard-language format applies.
    names.push(
      `${at.getFullYear()}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}-${pad(at.getHours())}${pad(at.getMinutes())}`,
    );
  }
  return `${names.join("-")}.log`;
}

/** Whether the plan no longer keeps the window's logs: it ended before the
 *  plan's `days` back from `now`. A window still open never expires. */
export function logsExpired(
  end: string | null,
  days: number,
  now: number,
): boolean {
  return end !== null && Date.parse(end) < now - days * DAY_MS;
}

/** `start`, or the plan's oldest kept moment when `start` is older. */
export function retainedStart(
  start: string,
  days: number | undefined,
  now: number,
): string {
  if (days === undefined) return start;
  const floor = now - days * DAY_MS;
  return Date.parse(start) < floor ? new Date(floor).toISOString() : start;
}

interface LegReader {
  read: ReadLogDownloadPage;
  page: LogLine[];
  index: number;
  next: string | null;
}

/** Reads pages until the leg has a line in hand or none is left. */
async function fill(leg: LegReader): Promise<void> {
  while (leg.index >= leg.page.length && leg.next !== null) {
    const asked = leg.next;
    const page = await leg.read(asked);
    leg.page = [...page.lines].sort((a, b) =>
      compareLogTimestamps(a.timestamp, b.timestamp),
    );
    leg.index = 0;
    // A cursor that does not move would read the same page forever.
    leg.next =
      page.hasMore && page.nextStartTime && page.nextStartTime !== asked
        ? page.nextStartTime
        : null;
  }
}

/** Whether a line is left once the cap is reached: a new line in a page in
 *  hand, or a leg whose server says it has more. No page is read for it, as
 *  Render's download reads none past its 200th. */
function linesLeft(readers: LegReader[], identity: LogIdentity): boolean {
  return readers.some(
    (reader) =>
      reader.next !== null ||
      reader.page.slice(reader.index).some((line) => identity.admit(line)),
  );
}

/**
 * Reads every leg oldest first, a page at a time, and merges them in time
 * order with one copy of a line two legs return (a pre-deploy line the
 * build leg also carries), up to `maxLines`. `truncated` says lines were
 * left past the cap: Render's first 200,000 lines.
 */
export async function readLogsForward(
  legs: ReadonlyArray<{ start: string; read: ReadLogDownloadPage }>,
  maxLines = LOG_DOWNLOAD_MAX_LINES,
): Promise<{ lines: LogLine[]; truncated: boolean }> {
  const readers: LegReader[] = legs.map(({ start, read }) => ({
    read,
    page: [],
    index: 0,
    next: start,
  }));
  await Promise.all(readers.map(fill));
  const lines: LogLine[] = [];
  const identity = new LogIdentity();
  for (;;) {
    let earliest: LegReader | undefined;
    for (const reader of readers) {
      if (reader.index >= reader.page.length) continue;
      if (
        !earliest ||
        compareLogTimestamps(
          reader.page[reader.index].timestamp,
          earliest.page[earliest.index].timestamp,
        ) < 0
      ) {
        earliest = reader;
      }
    }
    if (!earliest) return { lines, truncated: false };
    const line = earliest.page[earliest.index];
    earliest.index += 1;
    if (identity.admit(line)) lines.push(line);
    if (lines.length === maxLines) {
      return { lines, truncated: linesLeft(readers, identity) };
    }
    if (earliest.index >= earliest.page.length) await fill(earliest);
  }
}

/** The file's text, Render's: one record a line, as Copy logs writes it. */
export function logDownloadText(lines: readonly LogLine[]): string {
  return lines.map((line) => logRecordText(line)).join("\n");
}
