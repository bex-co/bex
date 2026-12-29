import { LogBuffer } from "./log-buffer";
import { followsBuild, hasLiveTail } from "./query";
import {
  LogApiError,
  type LogFilters,
  type LogLine,
  type LogTailConnection,
  type LogTailFilters,
  type LogTransport,
} from "./types";

export type LogSessionPhase =
  | "idle"
  | "catching_up"
  | "connecting"
  | "live"
  | "reconnecting"
  | "polling"
  | "error";

export type LogSessionSnapshot = {
  phase: LogSessionPhase;
  lines: ReturnType<LogBuffer["snapshot"]>["lines"];
  paused: boolean;
  unseen: number;
  skipped: boolean;
  results: number;
  /** The lines are still those of the search before this one. */
  updating: boolean;
  reconnectAttempt: number;
  error?: LogApiError;
};

type Scheduler = (callback: () => void, delayMs: number) => () => void;
type Listener = (snapshot: LogSessionSnapshot) => void;

// A line reaches the log store a moment after it is written, and the lines of
// several instances arrive out of order. The tail therefore starts before the
// last line on screen; LogBuffer drops the repeats and sorts the late ones in.
const TAIL_OVERLAP_MS = 30_000;

// Of the request lines since a stream's start, bex-api sends the last hour and
// a line that names the span it left out. History has that span, so the stream
// asks for request lines from this long before the history read: that is by the
// device's clock, which can run ahead of bex-api's.
const REQUEST_OVERLAP_MS = 5 * 60_000;

// A burst is shown 10 times a second: drawing every line took three times the
// processor time.
const LINE_UPDATE_MS = 100;

// How often the dashboard reads the lines that have no stream.
const POLL_MS = 5_000;

// A build's stream also opens when no build runs, and then says so: 0.3 s after
// the request, or 2.7 s when bex-api looks twice. One still open by now has a
// build to follow.
const BUILD_ANSWER_MS = 4_000;

const defaultScheduler: Scheduler = (callback, delayMs) => {
  const id = setTimeout(callback, delayMs);
  return () => clearTimeout(id);
};

export class LogSession {
  private readonly buffer: LogBuffer;
  private listeners = new Set<Listener>();
  private phase: LogSessionPhase = "idle";
  private reconnectAttempt = 0;
  private error?: LogApiError;
  private abort?: AbortController;
  private connection?: LogTailConnection;
  private cancelNext?: () => void;
  private cancelBuildAnswer?: () => void;
  private cancelLineUpdate?: () => void;
  private linesPending = false;
  private generation = 0;
  private activeFilters?: LogFilters;
  private updating = false;

  constructor(
    private readonly transport: LogTransport,
    capacity = 500,
    private readonly now: () => Date = () => new Date(),
    private readonly schedule: Scheduler = defaultScheduler,
  ) {
    this.buffer = new LogBuffer(capacity);
  }

  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    listener(this.snapshot());
    return () => this.listeners.delete(listener);
  }

  snapshot(): LogSessionSnapshot {
    const buffer = this.buffer.snapshot();
    return {
      phase: this.phase,
      lines: buffer.lines,
      paused: buffer.paused,
      unseen: buffer.unseen,
      skipped: buffer.skipped,
      results: buffer.results,
      updating: this.updating,
      reconnectAttempt: this.reconnectAttempt,
      error: this.error,
    };
  }

  /**
   * Loads history and follows the live tail, or reads on while bex-api has
   * none. Called again with the filters it already shows, it keeps the lines
   * and loads what was written since. When only the search changed, the old lines
   * stay until the new ones are in.
   */
  async start(filters: LogFilters): Promise<void> {
    this.stopActive();
    const generation = ++this.generation;
    const previous = this.activeFilters;
    this.activeFilters = filters;
    if (previous !== filters) {
      if (previous && differOnlyInSearch(previous, filters))
        this.updating = this.buffer.lines.length > 0;
      else this.showResults([]);
    }
    const shown = this.updating ? undefined : this.newestTimestamp();
    this.error = undefined;
    this.reconnectAttempt = 0;
    this.phase = "catching_up";
    this.emit();
    const abort = new AbortController();
    this.abort = abort;
    const handoff = this.now().toISOString();
    try {
      let emptyStart: string | undefined;
      if (shown === undefined) {
        const page = await this.transport.history(
          { ...filters, endTime: handoff, limit: filters.limit ?? 100 },
          abort.signal,
        );
        if (abort.signal.aborted) return;
        this.showResults(oldestFirst(filters, page.logs));
        // An empty page's cursor is where bex-api began the window it found
        // nothing in, by its own clock. The device's clock can run ahead of
        // that one, and bex-api refuses a start in its future (w6/349).
        emptyStart = page.nextStartTime;
      } else if (!(await this.catchUp(filters, abort.signal))) return;
      if (!hasLiveTail(filters)) {
        this.readOn(filters, abort.signal);
        return;
      }
      this.phase = "connecting";
      this.emit();
      await this.connect(
        {
          ...filters,
          startTime:
            this.buffer.lines.length > 0 ? this.tailStart(handoff) : emptyStart,
          requestsFrom: overlapped(handoff, REQUEST_OVERLAP_MS),
        },
        generation,
      );
    } catch (error) {
      if (abort.signal.aborted) return;
      this.fail(error);
    }
  }

  /** Shows that there is no stream to follow, and reads in its place. */
  private readOn(filters: LogFilters, signal: AbortSignal): void {
    if (this.phase !== "polling") this.showPhase("polling");
    this.poll(filters, signal);
  }

  /**
   * Reads what was written since, again and again. A read that failed leaves
   * the lines there and says so until one succeeds. Each one that succeeds
   * asks for the build's stream again, in case a build has started: one stream
   * at a time, as bex-api allows an account five.
   */
  private poll(filters: LogFilters, signal: AbortSignal): void {
    this.cancelNext = this.schedule(async () => {
      this.cancelNext = undefined;
      const { lines } = this.buffer;
      const { error: before } = this;
      let failure: LogApiError | undefined;
      try {
        await this.catchUp(filters, signal);
      } catch (error) {
        failure = asLogError(error);
      }
      if (signal.aborted) return;
      if (failure && isRefusal(failure)) {
        this.fail(failure);
        return;
      }
      this.error = failure;
      if (this.buffer.lines !== lines || failure !== before) this.emit();
      if (failure || !hasLiveTail(filters)) this.poll(filters, signal);
      else void this.reconnect(filters, this.generation);
    }, POLL_MS);
  }

  /**
   * Reads everything written since the newest line, page by page, up to
   * bex-api's own clock: the device's can run behind the newest line's time,
   * and bex-api refuses a window that ends before it starts (w6/357). More
   * than the buffer holds replaces what is shown, so no gap is left in the
   * middle.
   */
  private async catchUp(
    filters: LogFilters,
    signal: AbortSignal,
  ): Promise<boolean> {
    const missed: LogLine[] = [];
    const newest = this.newestTimestamp();
    let window: Pick<LogFilters, "startTime" | "endTime"> = {
      startTime: newest && overlapped(newest),
      endTime: undefined,
    };
    for (;;) {
      const page = await this.transport.history(
        { ...filters, ...window, direction: "backward", limit: 100 },
        signal,
      );
      if (signal.aborted) return false;
      missed.push(...page.logs);
      const complete = !page.hasMore || page.logs.length === 0;
      if (complete || missed.length >= this.buffer.capacity) {
        missed.reverse();
        if (complete) this.buffer.append(missed);
        else this.buffer.skipTo(missed);
        return true;
      }
      window = { startTime: page.nextStartTime, endTime: page.nextEndTime };
    }
  }

  private showResults(lines: readonly LogLine[]): void {
    this.buffer.replace(lines);
    this.updating = false;
  }

  private newestTimestamp(): string | undefined {
    // bex-api's own line for a removed container has no time.
    return this.buffer.lines.findLast(
      ({ timestamp }) => !Number.isNaN(Date.parse(timestamp)),
    )?.timestamp;
  }

  /**
   * The overlap before `boundary`: from the newest line when that is older, and
   * never from before a full buffer, which would drop those lines. Always a
   * time: bex-api sends a stream without a start each pod's whole log.
   */
  private tailStart(boundary: string): string {
    const overlap = overlapped(boundary);
    const isBefore = (timestamp: string) =>
      Date.parse(timestamp) < Date.parse(overlap);
    const newest = this.newestTimestamp();
    if (newest && isBefore(newest)) return newest;
    const oldest = this.buffer.full ? this.buffer.oldestTimestamp : undefined;
    return oldest && !isBefore(oldest) ? oldest : overlap;
  }

  setPaused(paused: boolean): void {
    this.buffer.setPaused(paused);
    this.emit();
  }

  stop(clear = false): void {
    ++this.generation;
    this.stopActive();
    this.phase = "idle";
    if (clear) this.showResults([]);
    this.emit();
  }

  private async connect(
    filters: LogTailFilters,
    generation: number,
  ): Promise<void> {
    const abort = this.abort;
    if (!abort || abort.signal.aborted) return;
    try {
      this.connection = await this.transport.subscribe(
        filters,
        {
          onLine: (line) => {
            if (generation !== this.generation) return;
            // A repeat from the overlap shows nothing new, and a stream that
            // only ever repeats must keep backing off.
            const added = this.buffer.append([line]) > 0;
            if (added) this.reconnectAttempt = 0;
            // The platform's lines come also when no build runs.
            if (this.phase === "live" || followsBuild(filters)) {
              if (added) this.emitLines();
              return;
            }
            this.showPhase("live");
          },
          onError: (error) => {
            if (generation !== this.generation) return;
            if (isRefusal(error) && this.phase !== "polling") {
              this.fail(error);
              return;
            }
            this.queueReconnect(filters, generation, error);
          },
          onClose: () => {
            if (generation !== this.generation) return;
            this.queueReconnect(
              filters,
              generation,
              new LogApiError(
                followsBuild(filters) ? "no_build" : "network",
                "Log stream closed.",
              ),
            );
          },
        },
        abort.signal,
      );
      if (generation !== this.generation) this.connection.close();
      else if (followsBuild(filters)) this.awaitBuildAnswer();
      else this.showPhase("live");
    } catch (error) {
      if (generation === this.generation && !abort.signal.aborted) {
        this.queueReconnect(filters, generation, error);
      }
    }
  }

  /** Says "Live" once the stream has not said that no build runs. */
  private awaitBuildAnswer(): void {
    // Not on every read: most of them find no build.
    if (this.phase !== "polling") this.showPhase("connecting");
    this.cancelBuildAnswer = this.schedule(
      () => this.showPhase("live"),
      BUILD_ANSWER_MS,
    );
  }

  private queueReconnect(
    filters: LogTailFilters,
    generation: number,
    cause: unknown,
  ): void {
    if (this.cancelNext || generation !== this.generation) return;
    this.closeStream();
    const error = asLogError(cause);
    // The reads go on without a stream, and tell of a refusal or a lost
    // connection themselves.
    if (this.abort && (error.code === "no_build" || this.phase === "polling")) {
      this.reconnectAttempt = 0;
      this.readOn(filters, this.abort.signal);
      return;
    }
    this.reconnectAttempt += 1;
    this.error = error;
    this.phase = "reconnecting";
    this.emit();
    const delay = Math.min(1_000 * 2 ** (this.reconnectAttempt - 1), 30_000);
    this.cancelNext = this.schedule(() => {
      this.cancelNext = undefined;
      if (generation === this.generation)
        void this.reconnect(filters, generation);
    }, delay);
  }

  /** `requestsFrom` stays where history ended, so the request lines written
   * while there was no stream come with the next one. */
  private reconnect(
    filters: LogTailFilters,
    generation: number,
  ): Promise<void> {
    const newest = this.newestTimestamp();
    const startTime = newest ? this.tailStart(newest) : filters.startTime;
    return this.connect({ ...filters, startTime }, generation);
  }

  private showPhase(phase: LogSessionPhase): void {
    this.phase = phase;
    this.error = undefined;
    this.emit();
  }

  private fail(error: unknown): void {
    this.error = asLogError(error);
    this.phase = "error";
    if (this.updating) this.showResults([]);
    this.closeStream();
    this.emit();
  }

  private stopActive(): void {
    this.cancelNext?.();
    this.cancelNext = undefined;
    this.cancelLineUpdate?.();
    this.cancelLineUpdate = undefined;
    this.closeStream();
    this.abort?.abort();
    this.abort = undefined;
  }

  private closeStream(): void {
    this.cancelBuildAnswer?.();
    this.cancelBuildAnswer = undefined;
    this.connection?.close();
    this.connection = undefined;
  }

  /** Shows a new line at once, and the ones right after it together. */
  private emitLines(): void {
    if (this.cancelLineUpdate) {
      this.linesPending = true;
      return;
    }
    this.emit();
    this.cancelLineUpdate = defaultScheduler(() => {
      this.cancelLineUpdate = undefined;
      if (this.linesPending) this.emitLines();
    }, LINE_UPDATE_MS);
  }

  private emit(): void {
    this.linesPending = false;
    const snapshot = this.snapshot();
    for (const listener of this.listeners) listener(snapshot);
  }
}

/** A search sets the text and the structured filters: its operators. */
function differOnlyInSearch(left: LogFilters, right: LogFilters): boolean {
  return (
    left.resource === right.resource &&
    left.types?.join() === right.types?.join()
  );
}

function overlapped(timestamp: string, overlapMs = TAIL_OVERLAP_MS): string {
  return new Date(Date.parse(timestamp) - overlapMs).toISOString();
}

/** A backward page (the default) lists the most recent line first (Render's
 * contract, w8/m116); the buffer runs oldest to newest. */
function oldestFirst(
  filters: LogFilters,
  lines: readonly LogLine[],
): readonly LogLine[] {
  return filters.direction === "forward" ? lines : [...lines].reverse();
}

/** Asking again gets the same answer. */
function isRefusal(error: LogApiError): boolean {
  return ["invalid_filter", "forbidden", "not_found"].includes(error.code);
}

function asLogError(error: unknown): LogApiError {
  return error instanceof LogApiError
    ? error
    : new LogApiError(
        "unknown",
        error instanceof Error ? error.message : "Log request failed.",
      );
}
