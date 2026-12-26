import type { LogsQuery } from "@/graphql/definitions";
import type { LogLine } from "../types";
import { LOG_TYPE_APP } from "../types";
import { needsAnsiParse, parseAnsi } from "./ansi";

// map.ts is the log data layer: it turns bex-api's two log wire shapes — the
// GraphQL `LogEntry` (history) and the SSE `renderLog` frame (live tail) — into
// the one flat `LogLine` the viewer draws, and derives the dedupe `key` both
// share so a line seen on both paths is drawn once.

// logLineKey is a record's millisecond bucket: instance + message + the
// timestamp at millisecond resolution. It is the key of a line the backend did
// not identify (an older backend, or an ID-less replay), and the bucket every
// line's identity is checked against (LogIdentity below).
//
// The timestamp enters the key at MILLISECOND resolution (JS's native clock
// precision, and finer than the viewer's second-precision clock display), not
// as the raw wire string: a record redelivered with its timestamp at a coarser
// sub-second precision (an SSE reconnect replay whose stamp was re-rendered
// without its nanoseconds) is the same line and must not render twice — that
// drift double-rendered a cron run's lines in w9/053. Two genuinely distinct
// records share a key only when same pod + same message + same millisecond,
// which the viewer already treats as one record. An empty/unparseable stamp
// keeps the raw string so stamp-less lines key exactly as before.
export function logLineKey(
  timestamp: string,
  instance: string,
  message: string,
): string {
  const ms = Date.parse(timestamp);
  return `${Number.isNaN(ms) ? timestamp : ms}|${instance}|${message}`;
}

// A record the backend identified (its per-record id: instance, original
// timestamp, message hash — internal/logs/render.go, on GraphQL since w4/m217)
// is keyed by that id, whatever its timestamp's precision: twenty distinct
// records inside one millisecond stay twenty, and a different record stamped
// exactly on the millisecond stays distinct from a finer neighbor. Both live
// and history canonicalize the stamp before deriving the id, so one record
// always carries one id. Only a line without an id keeps the bucket key;
// LogIdentity reconciles the two.
const ID_KEY_PREFIX = "id:";

/** Only an identified record can go into a link. A fallback key includes the message. */
export function logRecordId(line: LogLine): string | undefined {
  return line.key.startsWith(ID_KEY_PREFIX)
    ? line.key.slice(ID_KEY_PREFIX.length)
    : undefined;
}

function lineKey(
  id: string | undefined,
  timestamp: string,
  instance: string,
  message: string,
): string {
  return id ? ID_KEY_PREFIX + id : logLineKey(timestamp, instance, message);
}

// makeLogLine is the single place a LogLine is built — both wire shapes converge
// here so the key derivation and the `app` type fallback live in one spot.
// level/method/statusCode/host/path come from the entry's labels (empty for an
// app line without them, populated for a request line). The clock is formatted
// per row at render, in the dashboard language.
function makeLogLine(
  id: string | undefined,
  timestamp: string,
  instance: string,
  message: string,
  type: string,
  labels: Partial<
    Pick<
      LogLine,
      "resource" | "level" | "method" | "statusCode" | "host" | "path"
    >
  > = {},
): LogLine {
  return {
    key: lineKey(id, timestamp, instance, message),
    timestamp,
    instance,
    message,
    // ANSI parsed once here at ingest, not per render (w9/m63 t001).
    spans: needsAnsiParse(message) ? parseAnsi(message) : null,
    resource: labels.resource ?? "",
    type: type || LOG_TYPE_APP,
    level: labels.level ?? "",
    method: labels.method ?? "",
    statusCode: labels.statusCode ?? "",
    host: labels.host ?? "",
    path: labels.path ?? "",
  };
}

type GraphQLLogEntry = NonNullable<
  NonNullable<NonNullable<LogsQuery["logs"]>["logs"]>[number]
>;

// toLogLine maps one GraphQL LogEntry row onto a LogLine.
export function toLogLine(e: GraphQLLogEntry): LogLine {
  return makeLogLine(
    e.id ?? undefined,
    e.timestamp ?? "",
    e.instance ?? "",
    e.message ?? "",
    e.type ?? "",
    {
      resource: e.resource ?? "",
      level: e.level ?? "",
      method: e.method ?? "",
      statusCode: e.statusCode ?? "",
      host: e.host ?? "",
      path: e.path ?? "",
    },
  );
}

// toLogLines maps the GraphQL envelope's `logs` array, dropping nullable holes.
// The dashboard never sets `direction`, so every page arrives newest-first
// (w8/m116). The result is returned oldest-first so that lines sharing one
// instant (a failed deploy's synthesized terminal lines all carry the deploy's
// finish time) keep the API's chronological tie order through mergeLogLines'
// stable sort, which keeps source order for equal stamps (w4/457).
export function toLogLines(
  entries: NonNullable<LogsQuery["logs"]>["logs"] | undefined,
): LogLine[] {
  return (entries ?? [])
    .filter((e): e is GraphQLLogEntry => e != null)
    .map(toLogLine)
    .reverse();
}

// renderLog is bex-api's REST/SSE log object (internal/logs/render.go): id +
// message + timestamp + a Render `[{name,value}]` labels array. The SSE stream
// sends one such JSON object per `data:` frame.
export interface RenderLog {
  id?: string;
  message?: string;
  timestamp?: string;
  labels?: Array<{ name?: string; value?: string }>;
}

// fromRenderLog maps one SSE frame onto a LogLine, reading the labels out of the
// array (Render's shape) rather than flat fields. The live tail reads app pod
// logs, so level/method/statusCode are usually empty here — but they're mapped
// the same way so a shipper that does attach them renders identically.
export function fromRenderLog(log: RenderLog): LogLine {
  const labels = log.labels ?? [];
  const label = (name: string) =>
    labels.find((l) => l?.name === name)?.value ?? "";
  return makeLogLine(
    log.id,
    log.timestamp ?? "",
    label("instance"),
    log.message ?? "",
    label("type"),
    {
      resource: label("resource"),
      level: label("level"),
      method: label("method"),
      statusCode: label("statusCode"),
      host: label("host"),
      path: label("path"),
    },
  );
}

// What a merge reads off a line, kept with it: a live tail merges the whole
// buffer up to ten times a second (use-live-logs.ts), and a line never changes.
interface LineFacts {
  /** The line's millisecond bucket; an ID-less line's key already is it. */
  bucket: string;
  /** The stamp's instant, NaN when it has none, and its digits below 1 ms. */
  ms: number;
  sub: string;
}
const factsByLine = new WeakMap<LogLine, LineFacts>();

function factsOf(line: LogLine): LineFacts {
  let facts = factsByLine.get(line);
  if (!facts) {
    facts = {
      bucket: line.key.startsWith(ID_KEY_PREFIX)
        ? logLineKey(line.timestamp, line.instance, line.message)
        : line.key,
      ms: Date.parse(line.timestamp),
      sub: subMillis(line.timestamp),
    };
    factsByLine.set(line, facts);
  }
  return facts;
}

// LogIdentity decides whether a line is a record already shown. Equal keys are
// one record, and two different ids are two records. The approximate bucket
// pairing is only a fallback for a line without an id (an older backend, or an
// ID-less replay whose stamp lost its nanoseconds, w9/053): within one
// millisecond bucket, the first ID-less copy and the first identified record
// are taken to be the same record, in either arrival order. Further identified
// records in that bucket are distinct (w4/m217), and further ID-less copies
// already share the bucket key.
export class LogIdentity {
  private readonly keys = new Set<string>();
  private readonly buckets = new Map<
    string,
    { identified: number; anonymous: number; paired: boolean }
  >();

  /** Records `line` and reports whether it is new. */
  admit(line: LogLine): boolean {
    if (this.keys.has(line.key)) return false;
    const bucket = factsOf(line).bucket;
    const entry = this.buckets.get(bucket) ?? {
      identified: 0,
      anonymous: 0,
      paired: false,
    };
    const identified = line.key.startsWith(ID_KEY_PREFIX);
    this.keys.add(line.key);
    this.buckets.set(bucket, entry);
    if (
      !entry.paired &&
      (identified ? entry.anonymous : entry.identified) > 0
    ) {
      entry.paired = true;
      return false;
    }
    if (identified) entry.identified++;
    else entry.anonymous++;
    return true;
  }

  /** Forgets an evicted line, so a later copy of it is new again. */
  forget(line: LogLine): void {
    // Idempotent: StrictMode runs the live ring's eviction updater twice, and
    // a second decrement would empty a bucket whose other record is on screen.
    if (!this.keys.delete(line.key)) return;
    const bucket = factsOf(line).bucket;
    const entry = this.buckets.get(bucket);
    if (!entry) return;
    if (line.key.startsWith(ID_KEY_PREFIX)) entry.identified--;
    else entry.anonymous--;
    if (entry.identified <= 0 && entry.anonymous <= 0) {
      this.buckets.delete(bucket);
    }
  }
}

// dedupeLogLines drops every line LogIdentity has already seen earlier in the
// array, keeping the first occurrence — the building block any multi-source
// merge (mergeLogLines below, or a fan-out across several typed queries)
// shares.
export function dedupeLogLines(lines: LogLine[]): LogLine[] {
  const identity = new LogIdentity();
  return lines.filter((line) => identity.admit(line));
}

// Sub-millisecond digits of an RFC3339Nano stamp (the 4th–9th fractional
// digits, right-padded), so two records inside one millisecond still order by
// their real nanoseconds. Date.parse stops at milliseconds; comparing the raw
// strings instead would misorder trailing-zero-trimmed stamps (".5Z" vs ".49Z")
// and differing zone offsets.
const FRACTION = /T\d{2}:\d{2}:\d{2}\.(\d+)/;
function subMillis(timestamp: string): string {
  const digits = FRACTION.exec(timestamp)?.[1] ?? "";
  return digits.slice(3, 9).padEnd(6, "0");
}

function compareSubMillis(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

function byInstant(
  a: Pick<LineFacts, "ms" | "sub">,
  b: Pick<LineFacts, "ms" | "sub">,
): number {
  // Two -Infinity (stampless lines at the start) are equal, not NaN.
  if (a.ms !== b.ms) return a.ms < b.ms ? -1 : 1;
  return compareSubMillis(a.sub, b.sub);
}

// compareLogTimestamps orders two RFC 3339 stamps by instant, to the
// nanosecond, for sorting lines chronologically. Unparseable stamps sort first
// (where the empty string sorted), so the order stays consistent. History
// pages arrive in either order — backward pages list the most recent first
// (w8/m116) — so merges sort rather than trust arrival within a millisecond.
// mergeLogLines is the merge for lines with no other per-copy bookkeeping.
export function compareLogTimestamps(a: string, b: string): number {
  const am = Date.parse(a);
  const bm = Date.parse(b);
  const aBad = Number.isNaN(am);
  const bBad = Number.isNaN(bm);
  if (aBad || bBad) return aBad === bBad ? 0 : aBad ? -1 : 1;
  return am - bm || compareSubMillis(subMillis(a), subMillis(b));
}

// sortLogLines orders lines by timestamp, stably: equal stamps keep the order
// they came in. A line with an empty/unparseable stamp sorts with the line
// before it, so it stays beside its neighbor instead of jumping to either end.
// The input array is not mutated.
export function sortLogLines(lines: LogLine[]): LogLine[] {
  let last = { ms: -Infinity, sub: "" };
  let ordered = true;
  const ranked = lines.map((line) => {
    const facts = factsOf(line);
    if (!Number.isNaN(facts.ms)) {
      if (byInstant(last, facts) > 0) ordered = false;
      last = facts;
    }
    return { line, at: last };
  });
  // A tail usually arrives in order, and then there is nothing to sort.
  if (ordered) return lines;
  return ranked.sort((a, b) => byInstant(a.at, b.at)).map((r) => r.line);
}

// mergeLogLines combines the historical page with the live tail into one
// chronological reader (w4/m192): deduped first-copy-wins (a line straddling
// the last historical page and the first streamed frames is drawn once, as
// its history copy), then put in time order (sortLogLines) — the tail
// legitimately replays in-window pod output OLDER than the historical head (it
// follows from the window start), and arrival order must not put that replay
// below newer history. Lines stamped before `notBeforeMs` (the selected
// window's start) or after `notAfterMs` (a custom window's end, w21/016) are
// dropped; a stampless line is kept. Neither input array is mutated.
export function mergeLogLines(
  history: LogLine[],
  live: LogLine[],
  notBeforeMs = -Infinity,
  notAfterMs = Infinity,
): LogLine[] {
  const inWindow = dedupeLogLines([...history, ...live]).filter((line) => {
    const { ms } = factsOf(line);
    return Number.isNaN(ms) || (ms >= notBeforeMs && ms <= notAfterMs);
  });
  return sortLogLines(inWindow);
}
