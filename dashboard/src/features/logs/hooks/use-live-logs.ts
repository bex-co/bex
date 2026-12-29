import { useCallback, useEffect, useRef, useState } from "react";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { config } from "@/config/config";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { readTailRefusal, type TailRefusal } from "../lib/tail-refusal";
import {
  compareLogTimestamps,
  fromRenderLog,
  LogIdentity,
  sortLogLines,
  type RenderLog,
} from "../lib/map";
import {
  LOG_TYPE_ALL,
  LOG_TYPE_REQUEST,
  type LogFilters,
  type LogLine,
  type LogTextMode,
  type LogTypeFilter,
  type ProjectLogScope,
} from "../types";

/*
 * DELIBERATE DIVERGENCE FROM RENDER — transport.
 *
 * bex live-tails logs over Server-Sent Events (`GET /v1/logs/subscribe`), where
 * Render upgrades the connection to a WebSocket. Same "stream new lines live"
 * contract, but SSE needs no extra dependency, works with a plain `EventSource`
 * (and `curl -N`), and rides the same bearer/cookie auth as every other bex-api
 * read. This is bex's documented choice — see docs/ADR006-bex-api.md and
 * docs/ADR010-observability.md ("Live tail (SSE)"). If Render parity ever demands a
 * WebSocket, it swaps in *here*, behind this hook, without touching the viewer.
 *
 * Auth: `EventSource` carries the Kratos session cookie via `withCredentials`,
 * exactly as Apollo's HttpLink sends `credentials: "include"` for GraphQL.
 */

export type LiveStatus = "idle" | "connecting" | "open" | "error";

// A minimal EventSource surface — the browser's `EventSource` satisfies it, and
// tests inject a fake to drive append/disconnect paths deterministically (the
// same injected-source pattern the backend uses for PodLogStream).
export interface EventSourceLike {
  onopen: (() => void) | null;
  onmessage: ((ev: { data: string }) => void) | null;
  onerror: ((ev: { data?: unknown }) => void) | null;
  /** The browser's: 2 (CLOSED) once it will not reconnect by itself. */
  readonly readyState?: number;
  close: () => void;
}

export type EventSourceFactory = (url: string) => EventSourceLike;

// The default stream: the browser EventSource, credentialed so bex-api sees the
// session cookie. Only referenced inside the effect (client-only) — never on the
// SSR pass, where EventSource is undefined.
const defaultCreateEventSource: EventSourceFactory = (url) =>
  new EventSource(url, { withCredentials: true }) as unknown as EventSourceLike;

// bex-api's REST/SSE base lives in config (config.apiBaseUrl) — the same origin
// as GraphQL, minus `/graphql`. The structured request filters reach the
// stream because the store poll producer honors them for request lines
// (w4/m237); over app lines they keep live tail off in the viewer
// (docs/ADR010-observability.md).
export function subscribeUrl(opts: {
  ownerId: string;
  resource: string;
  /** A project view's scope (w3/m505): sent instead of `resource`; bex-api
   *  resolves the view's resources and follows them all. */
  project?: ProjectLogScope;
  /** One build (`bld-…`): a service's, a cron job's or a Build Source's. */
  build?: string;
  /** Scope a sandbox group's tail to one of its sandboxes (`sbx-…`, w1/m757). */
  sandbox?: string;
  type: LogTypeFilter;
  text: string;
  textMode: LogTextMode | undefined;
  instance: string;
  startTime: string;
  /** Where the request lines of this reader's earlier stream stopped (ISO). */
  requestsFrom?: string;
  requestFilters: RequestLogFilters;
}): string {
  const {
    ownerId,
    resource,
    project,
    build,
    sandbox,
    type,
    text,
    textMode,
    instance,
    startTime,
    requestsFrom,
    requestFilters,
  } = opts;
  const params = new URLSearchParams(
    project
      ? {
          project: project.project,
          filterDocument: JSON.stringify(project.filterDocument),
        }
      : { resource },
  );
  params.set("ownerId", ownerId);
  if (build) params.set("build", build);
  if (sandbox) params.set("sandbox", sandbox);
  if (type !== LOG_TYPE_ALL) params.set("type", type);
  if (text) params.set("text", text);
  if (text && textMode) params.set("textMode", textMode);
  if (instance) params.set("instance", instance);
  if (requestFilters.level) params.set("level", requestFilters.level);
  if (requestFilters.method) params.set("method", requestFilters.method);
  if (requestFilters.statusCode)
    params.set("statusCode", requestFilters.statusCode);
  if (requestFilters.path) params.set("path", requestFilters.path);
  if (requestFilters.host) params.set("host", requestFilters.host);
  // The tail's lower bound: the selected history window's start (w6/m111). The
  // FIRST connect then follows the pod from the window edge instead of replaying
  // its whole log from kubelet's offset 0 — which is what made a "Last hour"
  // range show lines hours older than it. The browser EventSource's own
  // invisible reconnects still resume PAST this via Last-Event-ID (w6/m93); the
  // server takes the later of the two bounds, so the window is a floor, not a
  // re-read. Empty for a caller with no window.
  if (startTime) params.set("startTime", startTime);
  // Every view with a tail reads the window's history itself, so the first
  // connect does not ask for its request lines again. The browser's own
  // reconnects still get the ones they missed, by Last-Event-ID (w4/868), and a
  // stream reopened for the same reader asks for them from where it stopped:
  // the history read again beside it holds only the newest page (w4/872).
  params.set("replayRequests", requestsFrom || "false");
  return `${config.apiBaseUrl}/v1/logs/subscribe?${params.toString()}`;
}

/** The structured filters a subscription carries: the store poll honors them
 *  for request lines (w4/m237), and an App or datastore tail applies `level`
 *  per line (w8/m147, w5/m139). A slice of the viewer's one filter state, not
 *  a parallel vocabulary. */
export type RequestLogFilters = Pick<
  LogFilters,
  "level" | "method" | "statusCode" | "path" | "host"
>;

const NO_REQUEST_FILTERS: RequestLogFilters = {
  level: "",
  method: "",
  statusCode: "",
  path: "",
  host: "",
};

export interface UseLiveLogsOptions {
  resource: string;
  /** Tail a project view (w3/m505) instead of `resource`. */
  project?: ProjectLogScope;
  /** One build (`bld-…`): a service's, a cron job's or a Build Source's. */
  build?: string;
  /** Scope a sandbox group's tail to one of its sandboxes (`sbx-…`, w1/m757). */
  sandbox?: string;
  /**
   * Live toggle — off closes the stream (pause); on (re)opens it (resume). A
   * pause KEEPS the lines already received (w4/m192): the reader is unchanged,
   * so rows the user just saw must not vanish, and the resumed stream's replay
   * dedupes against them. Only a reader change (below) clears the buffer.
   */
  enabled: boolean;
  type: LogTypeFilter;
  text: string;
  /** Display-text matching for `text` (w4/m189); omitted keeps raw bytes. */
  textMode?: LogTextMode;
  /** Replica filter — the one structured filter the tail honors (a pod name). */
  instance: string;
  /** Structured request filters, sent on the subscription for the store poll
   *  producer and the line level for pod tails. */
  requestFilters?: RequestLogFilters;
  /**
   * Extra reader identity beyond the stream's own filters — e.g. the viewer's
   * store-only filters, which disable the tail rather than narrow it. A change
   * resets the buffer exactly like a filter change, so lines streamed for the
   * old reader are never shown as matching the new query (w4/m192).
   */
  readerKey?: string;
  /**
   * Lower bound for the tail — the selected history window's start (ISO), sent
   * as `startTime` so kubelet follows the pod from the window edge, not offset 0,
   * on the first connect (w6/m111). Deliberately NOT part of the subscription
   * identity: the window slides with wall-clock time, and rebinding the stream
   * on every slide would reopen it constantly. It is read via a ref when a
   * (re)subscribe actually happens (a filter change), so a mere slide is ignored
   * and an established tail keeps streaming. Omitted => no bound.
   */
  startTime?: string;
  /** Cap on retained live lines; the oldest by time drop first. Very long lines
   *  reach MAX_TEXT before it. */
  maxLines?: number;
  /** Reopen an ended stream after this many ms every time, like a build tail
   *  opened before the build pod exists. Omitted = a growing delay. */
  retryDelayMs?: number;
  /**
   * For a tail whose source ends by itself, as a build does (w3-routine/314):
   * how long the page has to read that it is over before a stream that opened
   * and then ended counts as disconnected. A reopen that fails counts at once.
   * Omitted = every end counts at once.
   */
  endGraceMs?: number;
  /** Injectable stream factory (tests). Defaults to a credentialed EventSource. */
  createEventSource?: EventSourceFactory;
}

export interface UseLiveLogsResult {
  lines: LogLine[];
  status: LiveStatus;
  /** Why bex-api will not serve this tail: it is not opened again until the
   *  reader changes or Live tail is picked again. */
  refusal?: TailRefusal;
}

// Cap on retained live lines (the oldest by time drop first). Raised from 1,000
// to 5,000 by w9/m83: the log list is now virtualized, so the retained buffer no
// longer maps 1:1 to DOM rows — only the visible window is mounted. The bound
// that made 1,000 the ceiling (whole-buffer DOM reconciliation on every tail
// frame) is gone, so a longer scrollback costs memory + one ANSI parse per line
// at ingest, not per-frame rendering work.
const DEFAULT_MAX_LINES = 5000;

// The text the retained lines may hold between them, in characters: a longer
// buffer drops its oldest lines before it reaches the line cap. It holds 255
// lines of the longest message bex-api sends (64 KiB), where Render's live tail
// keeps 250 lines of any length, and 5,000 lines of 3,300 characters.
const MAX_TEXT = 16 * 1024 * 1024;

/** Where the lines to keep start, of lines in time order: the newest that fit
 *  both caps, and always the last one. */
function firstKept(lines: readonly LogLine[], maxLines: number): number {
  let first = lines.length - 1;
  let text = 0;
  while (first >= 0 && lines.length - first <= maxLines) {
    const { message, host, path } = lines[first];
    text += message.length + host.length + path.length;
    if (text > MAX_TEXT) break;
    first--;
  }
  return Math.min(first + 1, lines.length - 1);
}

// How long incoming frames accumulate before one flush to state. A busy tail
// can deliver a frame per log line; flushing each one re-renders the whole
// ~1k-row list per line, so frames batch on a short timer — at most one
// re-render per FLUSH_MS no matter how fast the stream speaks.
const FLUSH_MS = 100;

// How far before the last request line received a reopened stream asks again:
// the log shippers may have stored another instance's earlier lines since
// (bex-api's own tail rereads as much, storeTailOverlap). Dedupe drops the rest.
const REQUEST_OVERLAP_MS = 60 * 1000;

// How long an ended stream waits before it opens again: a second, doubling
// with each stream that ends too, up to half a minute. A stream that stayed
// open that long starts over (w4/875).
const RETRY_MIN_MS = 1000;
const RETRY_MAX_MS = 30 * 1000;

const EVENT_SOURCE_CLOSED = 2;

/**
 * Handles the end of one stream (w4/875): `reopen` runs after the delay when
 * trying again may mend it, `onRefusal` when bex-api will not serve the URL.
 * `streak` counts the streams that ended in a row and outlives this one.
 * Returns the cleanup, which drops a pending reopen.
 */
function handleStreamEnd(
  es: EventSourceLike,
  url: string,
  {
    streak,
    retryDelayMs,
    onOpen,
    onDown,
    onRefusal,
    reopen,
  }: {
    streak: { failures: number };
    retryDelayMs?: number;
    onOpen?: () => void;
    /** `openFor` is how long the connection that ended had been open (ms),
     *  undefined when it never opened. */
    onDown?: (openFor: number | undefined) => void;
    onRefusal: (refusal: TailRefusal) => void;
    reopen: () => void;
  },
): () => void {
  const asking = new AbortController();
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let openedAt: number | undefined;

  es.onopen = () => {
    openedAt = Date.now();
    onOpen?.();
  };

  const reopenLater = () => {
    const delay =
      retryDelayMs ??
      Math.min(RETRY_MIN_MS * 2 ** streak.failures, RETRY_MAX_MS);
    streak.failures += 1;
    retryTimer = setTimeout(reopen, delay);
  };

  es.onerror = (ev) => {
    const openFor = openedAt === undefined ? undefined : Date.now() - openedAt;
    openedAt = undefined;
    if (openFor !== undefined && openFor >= RETRY_MAX_MS) streak.failures = 0;
    onDown?.(openFor);
    // bex-api ends an open stream with an `event: error` frame carrying
    // `data`. It names no code, but its cause may have passed, and a lasting
    // one refuses the next stream before it opens, which is read below.
    if (ev && typeof ev.data !== "undefined") {
      es.close();
      reopenLater();
      return;
    }
    // Any other error is a transport drop, which the browser reconnects by
    // itself (`onopen` follows), unless the answer was no stream: then it
    // gives up and hides that answer, so ask bex-api for it.
    if (es.readyState !== EVENT_SOURCE_CLOSED) return;
    void readTailRefusal(url, asking.signal).then((lasting) => {
      if (asking.signal.aborted) return;
      if (lasting) onRefusal(lasting);
      else reopenLater();
    });
  };

  return () => {
    asking.abort();
    if (retryTimer !== undefined) clearTimeout(retryTimer);
  };
}

/** A reader's live lines, in time order. */
interface LiveBuffer {
  /** The subKey they were streamed for. */
  key: string;
  lines: LogLine[];
  /** A cap has dropped older lines. */
  trimmed: boolean;
}

/** `buffer` with `batch` in its place by time, then cut to the caps. A reopened
 *  stream starts at the window's start and sends the dropped lines again: what
 *  is older than all a trimmed buffer kept stays out, though it may fit. */
function addLines(
  buffer: LiveBuffer,
  batch: readonly LogLine[],
  maxLines: number,
): { buffer: LiveBuffer; dropped: LogLine[] } {
  const { key, lines, trimmed } = buffer;
  const next = sortLogLines([...lines, ...batch]);
  let first = firstKept(next, maxLines);
  if (trimmed) {
    // A line without a stamp has no time to compare with.
    const oldest = lines.find((l) => !Number.isNaN(Date.parse(l.timestamp)));
    if (oldest) first = Math.max(first, next.indexOf(oldest));
  }
  const dropped = next.slice(0, first);
  // Only the batch was dropped: the same buffer, so nothing renders again.
  if (trimmed && first === batch.length && next[first] === lines[0])
    return { buffer, dropped };
  return {
    buffer: { key, lines: next.slice(first), trimmed: trimmed || first > 0 },
    dropped,
  };
}

/**
 * Subscribes to bex-api's SSE log stream for one App and accumulates new lines
 * into a capped, deduped buffer in time order. Reopening on any filter change
 * (fresh buffer) keeps the live view consistent with the historical query
 * beside it; a pause/resume of the same reader keeps the buffer (w4/m192).
 */
export function useLiveLogs({
  resource,
  project,
  build,
  sandbox,
  enabled,
  type,
  text,
  textMode,
  instance,
  requestFilters = NO_REQUEST_FILTERS,
  readerKey = "",
  startTime = "",
  maxLines = DEFAULT_MAX_LINES,
  retryDelayMs,
  endGraceMs,
  createEventSource = defaultCreateEventSource,
}: UseLiveLogsOptions): UseLiveLogsResult {
  const { currentWorkspaceId } = useWorkspace();
  // Status while the stream should be live but hasn't opened yet vs. paused.
  const pendingStatus: LiveStatus =
    enabled && currentWorkspaceId ? "connecting" : "idle";
  // "ended" is a stream that opened before it ended: callers read it as
  // "connecting" while the grace that began at `graceFrom` lasts, then "error".
  const [status, setStatus] = useState<LiveStatus | "ended">(pendingStatus);
  const [graceFrom, setGraceFrom] = useState<number>();
  const [refusal, setRefusal] = useState<TailRefusal>();
  // Bumped to reopen a terminated stream; deliberately NOT part
  // of subKey below — a retry continues the same subscription, so the buffer
  // survives and dedupe absorbs any replayed lines.
  const [attempt, setAttempt] = useState(0);

  // Reset the tail the instant the reader identity changes — during render,
  // React's sanctioned "adjust state when a prop changes" pattern, so a stale
  // filter's lines never flash before the effect reconnects, and setState
  // stays out of the effect body. The buffer carries its subKey so a stale
  // effect's final flush (cleanup ordering: the reset lands first) can tell it
  // no longer owns the buffer and drop its batch. `enabled` is deliberately
  // NOT part of the identity: a user pause keeps the rows already received
  // (w4/m192) — only the status resets, below.
  // The request filters join the identity in the hook (not only via the
  // caller's readerKey): they parameterize the stream itself, so a change
  // must reopen it even for a caller that passes no readerKey (w4/m237).
  // Destructure requestFilters into its 5 scalar fields so the subscribe effect
  // below satisfies exhaustive-deps without reopening the stream when callers
  // pass a fresh inline object with unchanged values.
  const {
    level: filterLevel,
    method: filterMethod,
    statusCode: filterStatusCode,
    path: filterPath,
    host: filterHost,
  } = requestFilters;
  const scopeKey = project ? JSON.stringify(project) : resource;
  const subKey = JSON.stringify([
    currentWorkspaceId,
    scopeKey,
    build,
    sandbox,
    type,
    text,
    textMode,
    instance,
    readerKey,
    filterLevel,
    filterMethod,
    filterStatusCode,
    filterPath,
    filterHost,
  ]);
  const emptyBuffer: LiveBuffer = { key: subKey, lines: [], trimmed: false };
  const [buffer, setBuffer] = useState(emptyBuffer);
  // Status follows the stream itself: a reader change or a pause/resume both
  // restart it from idle/connecting.
  const [prevEnabled, setPrevEnabled] = useState(enabled);
  if (buffer.key !== subKey || prevEnabled !== enabled) {
    if (buffer.key !== subKey) setBuffer(emptyBuffer);
    setPrevEnabled(enabled);
    setStatus(pendingStatus);
    setGraceFrom(undefined);
    setRefusal(undefined);
  }

  // The page's polls skip a hidden tab, so the grace starts over when the tab
  // is shown again.
  useEffect(() => {
    if (graceFrom === undefined) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const arm = () => {
      clearTimeout(timer);
      if (skipPollWhenHidden()) return;
      timer = setTimeout(() => setGraceFrom(undefined), endGraceMs);
    };
    arm();
    document.addEventListener("visibilitychange", arm);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", arm);
    };
  }, [graceFrom, endGraceMs]);

  // O(1) dedupe index for the merge — the keys of every line currently in the
  // buffer, replacing a per-frame linear scan of up to maxLines entries. The
  // cap's evictions delete their keys (see flushPending), so it stays as small
  // as the buffer; addLines keeps a replayed evicted line out. It is
  // tagged with the subscription epoch below rather than subKey itself: a
  // reader round trip (A → B → A) reproduces the same subKey string while the
  // buffer was reset in between, and the set must reset with it. A pause
  // keeps the epoch, so the resumed replay dedupes against retained rows.
  // `openedAt` is when the reader's first stream opened and `newestRequest`
  // the newest request line its streams have sent (ms): a reopened stream asks
  // for request lines from the latter, whose stamp is bex-api's clock, or from
  // the former while none has come. `failures` counts the streams that ended
  // in a row, which the retry delay grows with, and `ended` says that one had
  // opened first.
  const readerRef = useRef<{
    epoch: number;
    set: LogIdentity;
    openedAt?: number;
    newestRequest?: number;
    failures: number;
    ended?: boolean;
  }>({ epoch: 0, set: new LogIdentity(), failures: 0 });
  // Bumped after every reader-identity change (a retry bumps `attempt` and a
  // pause flips `enabled`, neither touches subKey, so both keep the set).
  const epochRef = useRef(0);
  useEffect(() => {
    epochRef.current += 1;
  }, [subKey]);

  // Latest window start, held out of subKey so the sliding window (a new value
  // every resolution tick) never reopens the stream. The subscribe effect reads
  // this ref only when it actually (re)runs — i.e. on a real filter change — so
  // each fresh subscription follows the pod from the current window edge while
  // an established tail streams on undisturbed. Declared before the subscribe
  // effect so it is current by the time that effect reads it in the same flush.
  const startTimeRef = useRef(startTime);
  useEffect(() => {
    startTimeRef.current = startTime;
  });

  useEffect(() => {
    if (!enabled || !currentWorkspaceId) return;

    // Frames received since the last flush; a short timer batches a burst of
    // frames into one state update.
    let pending: LogLine[] = [];
    let flushTimer: ReturnType<typeof setTimeout> | undefined;
    if (readerRef.current.epoch !== epochRef.current) {
      readerRef.current = {
        epoch: epochRef.current,
        set: new LogIdentity(),
        failures: 0,
      };
    }
    const reader = readerRef.current;
    const stoppedAt = reader.newestRequest ?? reader.openedAt;
    const requestsFrom =
      stoppedAt === undefined
        ? undefined
        : new Date(stoppedAt - REQUEST_OVERLAP_MS).toISOString();
    reader.openedAt ??= Date.now();
    const url = subscribeUrl({
      ownerId: currentWorkspaceId,
      resource,
      project,
      build,
      sandbox,
      type,
      text,
      textMode,
      instance,
      startTime: startTimeRef.current,
      requestsFrom,
      requestFilters: {
        level: filterLevel,
        method: filterMethod,
        statusCode: filterStatusCode,
        path: filterPath,
        host: filterHost,
      },
    });
    const es = createEventSource(url);
    const stopHandlingEnd = handleStreamEnd(es, url, {
      streak: reader,
      retryDelayMs,
      onOpen: () => setStatus("open"),
      onDown: (openFor) => {
        setStatus(openFor === undefined ? "error" : "ended");
        if (openFor === undefined || endGraceMs === undefined) return;
        // One grace per run of short streams: a tail that opens only to end
        // again is down, however often it opens.
        if (!reader.ended || openFor >= endGraceMs) setGraceFrom(Date.now());
        reader.ended = true;
      },
      onRefusal: (lasting) => {
        setStatus("error");
        setRefusal(lasting);
      },
      reopen: () => setAttempt((a) => a + 1),
    });

    // Flush the pending batch into the buffer: dedupe against the key set
    // (O(1) per line), then add and cap (addLines), once per batch instead of
    // per frame.
    const flushPending = () => {
      if (pending.length === 0) return;
      const keys = reader.set;
      const batch = pending.filter((line) => keys.admit(line));
      pending = [];
      if (batch.length === 0) return;
      setBuffer((prev) => {
        // A stale tail flushing after a filter switch: the render-phase reset
        // already swapped in the new subscription's empty buffer — drop the
        // batch instead of resurrecting the old filter's lines.
        if (prev.key !== subKey) return prev;
        const { buffer: next, dropped } = addLines(prev, batch, maxLines);
        // Keep the dedupe set in sync with the buffer: dropped lines no
        // longer dedupe (idempotent under StrictMode's double-invoked
        // updater — same prev computes the same drops).
        for (const line of dropped) keys.forget(line);
        return next;
      });
    };

    const scheduleFlush = () => {
      if (flushTimer !== undefined) return;
      flushTimer = setTimeout(() => {
        flushTimer = undefined;
        flushPending();
      }, FLUSH_MS);
    };

    es.onmessage = (ev) => {
      let line: LogLine;
      try {
        line = fromRenderLog(JSON.parse(ev.data) as RenderLog);
      } catch {
        return; // a malformed frame shouldn't tear down a long-lived tail
      }
      if (line.type === LOG_TYPE_REQUEST) {
        const at = Date.parse(line.timestamp);
        if (at > (reader.newestRequest ?? 0)) reader.newestRequest = at;
      }
      pending.push(line);
      scheduleFlush();
    };

    return () => {
      stopHandlingEnd();
      if (flushTimer !== undefined) clearTimeout(flushTimer);
      // Don't lose the trailing batch: on a retry or pause it belongs to the
      // same reader and must land; on a filter switch flushPending's stale
      // guard drops it (the buffer was already reset during render).
      flushPending();
      es.close();
    };
  }, [
    currentWorkspaceId,
    resource,
    project,
    build,
    sandbox,
    enabled,
    type,
    text,
    textMode,
    instance,
    filterLevel,
    filterMethod,
    filterStatusCode,
    filterPath,
    filterHost,
    // Derived from the filters above plus readerKey — a readerKey change
    // reopens the stream from the current window edge like a filter change.
    subKey,
    maxLines,
    retryDelayMs,
    endGraceMs,
    createEventSource,
    attempt,
  ]);

  const endedStatus = graceFrom === undefined ? "error" : "connecting";
  return {
    lines: buffer.lines,
    status: status === "ended" ? endedStatus : status,
    refusal,
  };
}

/** What a tail follows: the resource or project scope, type, text and
 *  structured filters, shared by an explorer's tail and its paused watch. */
export type LogSubscription = Omit<
  Parameters<typeof subscribeUrl>[0],
  "startTime" | "requestsFrom" | "ownerId"
>;

export interface UseNewLogsWatchOptions {
  /** Watch only while the explorer is paused on a preset range whose tail
   *  could run (not refused, not a filter the tail cannot follow), once its
   *  window's first page has answered. */
  enabled: boolean;
  /** What the live tail would follow: the same resource or project scope,
   *  type, text and structured filters. */
  subscription: LogSubscription;
  /** The frozen window's end (ISO): only a line newer than it is new. */
  since: string;
  /** The lines on screen, oldest first: the watch's tail starts at the
   *  newest (newLogsWatchStart). */
  lines: readonly LogLine[];
  /** The explorer's range and filters: a change starts over, so a Dismiss
   *  holds until Live, the range or a filter changes. */
  resetKey: string;
  createEventSource?: EventSourceFactory;
}

// How far before the frozen end a watch with no line on screen starts its
// tail: the shortest preset's span, so the start stays inside the window that
// answered empty, and a browser clock up to an hour fast still names a start
// bex-api's clock has passed.
const EMPTY_WATCH_LOOKBACK_MS = 60 * 60 * 1000;

/**
 * Where a paused view's watch starts its tail: the newest line on screen,
 * which bex-api stamped, or an hour before the frozen end when none is. Never
 * the frozen end itself: that is the browser's clock, and bex-api refuses a
 * start ahead of its own, as Render's subscribe does (w6/338), with a 400 an
 * EventSource never retries. The client-side filter still keeps everything up
 * to the frozen end out, so what the start replays is never new.
 */
function newLogsWatchStart(lines: readonly LogLine[], since: string): string {
  for (let i = lines.length - 1; i >= 0; i--) {
    if (!Number.isNaN(Date.parse(lines[i].timestamp)))
      return lines[i].timestamp;
  }
  const end = Date.parse(since);
  return Number.isNaN(end)
    ? since
    : new Date(end - EMPTY_WATCH_LOOKBACK_MS).toISOString();
}

interface LogsWatch {
  key: string;
  found: boolean;
  dismissed: boolean;
  /** bex-api will not serve this watch: no more streams until the key changes. */
  refused: boolean;
  /** How many streams were opened again after one ended. */
  reopened: number;
}

const NEW_WATCH: Omit<LogsWatch, "key"> = {
  found: false,
  dismissed: false,
  refused: false,
  reopened: 0,
};

/** A state update for the watch `key` names, ignored once another began. */
const changeWatch =
  (key: string, change: Partial<LogsWatch>) =>
  (watch: LogsWatch): LogsWatch =>
    watch.key === key ? { ...watch, ...change } : watch;

/**
 * Render's "New logs in Live Tail" for bex's Live switch (w3/m528). Render
 * keeps a `logAdded` subscription open on a relative range and flags its
 * first line; a paused bex explorer opens one tail subscription from its
 * newest line on screen and closes it at the first line newer than its frozen
 * window's end. The lines on screen are never touched, and the API carries
 * only what came after them. `available` holds until Live, the range or a
 * filter changes, or `dismiss` hides it. A stream that ends reopens as the
 * tail's does, and a lasting refusal ends the watch without a word: nobody
 * picked Live tail (w4/876).
 */
export function useNewLogsWatch({
  enabled,
  subscription,
  since,
  lines,
  resetKey,
  createEventSource = defaultCreateEventSource,
}: UseNewLogsWatchOptions): { available: boolean; dismiss: () => void } {
  const { currentWorkspaceId } = useWorkspace();
  const start = newLogsWatchStart(lines, since);
  const watched = (startTime: string, requestsFrom?: string) =>
    currentWorkspaceId
      ? subscribeUrl({
          ...subscription,
          ownerId: currentWorkspaceId,
          startTime,
          requestsFrom,
        })
      : null;
  const firstUrl = watched(start);
  // A reopened stream asks for the request lines of the gap, as the tail's
  // does: the new line may be one of them.
  const reopenUrl = watched(start, start);
  // The start is where the tail picks up, not what is watched: a Dismiss
  // outlives it.
  const key = JSON.stringify([enabled, resetKey, watched(""), since]);
  const [watch, setWatch] = useState<LogsWatch>({ key, ...NEW_WATCH });
  let current = watch;
  if (watch.key !== key) {
    current = { key, ...NEW_WATCH };
    setWatch(current);
  }
  const { found, dismissed, refused, reopened } = current;
  const url = reopened > 0 ? reopenUrl : firstUrl;
  const streakRef = useRef({ failures: 0 });

  useEffect(() => {
    if (!enabled || !url || found || dismissed || refused) return;
    if (reopened === 0) streakRef.current = { failures: 0 };
    let es: EventSourceLike;
    try {
      es = createEventSource(url);
    } catch {
      // No EventSource (a test DOM, an old browser): no watch, and the paused
      // view is unaffected.
      return;
    }
    const stopHandlingEnd = handleStreamEnd(es, url, {
      streak: streakRef.current,
      onRefusal: () => setWatch(changeWatch(key, { refused: true })),
      reopen: () => setWatch(changeWatch(key, { reopened: reopened + 1 })),
    });
    es.onmessage = (ev) => {
      let line: LogLine;
      try {
        line = fromRenderLog(JSON.parse(ev.data) as RenderLog);
      } catch {
        return;
      }
      // The tail replays from its start: only a line newer than both the
      // frozen end and the newest line on screen is new.
      if (
        compareLogTimestamps(line.timestamp, since) <= 0 ||
        compareLogTimestamps(line.timestamp, start) <= 0
      )
        return;
      es.close();
      setWatch(changeWatch(key, { found: true }));
    };
    return () => {
      stopHandlingEnd();
      es.close();
    };
  }, [
    enabled,
    found,
    dismissed,
    refused,
    reopened,
    url,
    key,
    since,
    start,
    createEventSource,
  ]);

  const dismiss = useCallback(
    () => setWatch(changeWatch(key, { dismissed: true })),
    [key],
  );
  return { available: enabled && found && !dismissed, dismiss };
}
