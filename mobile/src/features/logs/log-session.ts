import { LogBuffer } from "./log-buffer";
import { hasStoreOnlyTailFilters } from "./query";
import {
  LogApiError,
  type LogFilters,
  type LogLine,
  type LogTailConnection,
  type LogTransport,
} from "./types";

export type LogSessionPhase =
  | "idle"
  | "catching_up"
  | "connecting"
  | "live"
  | "reconnecting"
  | "history_only"
  | "error";

export type LogSessionSnapshot = {
  phase: LogSessionPhase;
  lines: ReturnType<LogBuffer["snapshot"]>["lines"];
  paused: boolean;
  unseen: number;
  reconnectAttempt: number;
  tailBlockedByStoreOnlyFilters: boolean;
  error?: LogApiError;
};

type Scheduler = (callback: () => void, delayMs: number) => () => void;
type Listener = (snapshot: LogSessionSnapshot) => void;

// A line reaches the log store a moment after it is written, and the lines of
// several instances arrive out of order. The tail therefore starts before the
// last line on screen; LogBuffer drops the repeats and sorts the late ones in.
const TAIL_OVERLAP_MS = 30_000;

const defaultScheduler: Scheduler = (callback, delayMs) => {
  const id = setTimeout(callback, delayMs);
  return () => clearTimeout(id);
};

export class LogSession {
  private readonly buffer: LogBuffer;
  private listeners = new Set<Listener>();
  private phase: LogSessionPhase = "idle";
  private reconnectAttempt = 0;
  private tailBlockedByStoreOnlyFilters = false;
  private error?: LogApiError;
  private abort?: AbortController;
  private connection?: LogTailConnection;
  private cancelReconnect?: () => void;
  private generation = 0;
  private activeFilters?: LogFilters;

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
      reconnectAttempt: this.reconnectAttempt,
      tailBlockedByStoreOnlyFilters: this.tailBlockedByStoreOnlyFilters,
      error: this.error,
    };
  }

  /**
   * Loads history and follows the live tail. Called again with the filters it
   * already shows, it keeps the lines and loads what was written since.
   */
  async start(filters: LogFilters): Promise<void> {
    this.stopActive();
    const generation = ++this.generation;
    const shown =
      this.activeFilters === filters ? this.newestTimestamp() : undefined;
    this.activeFilters = filters;
    this.error = undefined;
    this.reconnectAttempt = 0;
    this.tailBlockedByStoreOnlyFilters = false;
    this.phase = "catching_up";
    if (shown === undefined) this.buffer.replace([]);
    this.emit();
    const abort = new AbortController();
    this.abort = abort;
    const handoff = this.now().toISOString();
    try {
      if (shown === undefined) {
        const page = await this.transport.history(
          { ...filters, endTime: handoff, limit: filters.limit ?? 100 },
          abort.signal,
        );
        if (abort.signal.aborted) return;
        this.buffer.replace(oldestFirst(filters, page.logs));
      } else if (!(await this.catchUp(filters, shown, handoff, abort.signal)))
        return;
      if (hasStoreOnlyTailFilters(filters)) {
        this.tailBlockedByStoreOnlyFilters = true;
        this.phase = "history_only";
        this.emit();
        return;
      }
      this.phase = "connecting";
      this.emit();
      await this.connect(
        { ...filters, startTime: this.tailStart(handoff) },
        generation,
      );
    } catch (error) {
      if (abort.signal.aborted) return;
      this.fail(error);
    }
  }

  /**
   * Reads everything written since the `shown` line, page by page. More than
   * the buffer holds replaces what is shown, so no gap is left in the middle.
   */
  private async catchUp(
    filters: LogFilters,
    shown: string,
    handoff: string,
    signal: AbortSignal,
  ): Promise<boolean> {
    const missed: LogLine[] = [];
    let window = { startTime: overlapped(shown), endTime: handoff };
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
        else this.buffer.replace(missed);
        return true;
      }
      window = { startTime: page.nextStartTime, endTime: page.nextEndTime };
    }
  }

  private newestTimestamp(): string | undefined {
    return this.buffer.snapshot().lines.at(-1)?.timestamp;
  }

  /**
   * The overlap before `boundary`: from the newest line when that is older, and
   * never from before a full buffer, which would drop those lines.
   */
  private tailStart(boundary: string): string {
    const { lines } = this.buffer.snapshot();
    const overlap = overlapped(boundary);
    const isBefore = (line: LogLine) =>
      Date.parse(line.timestamp) < Date.parse(overlap);
    const newest = lines.at(-1);
    if (newest && isBefore(newest)) return newest.timestamp;
    return lines.length >= this.buffer.capacity && !isBefore(lines[0])
      ? lines[0].timestamp
      : overlap;
  }

  setPaused(paused: boolean): void {
    this.buffer.setPaused(paused);
    this.emit();
  }

  stop(clear = false): void {
    ++this.generation;
    this.stopActive();
    this.phase = "idle";
    if (clear) this.buffer.replace([]);
    this.emit();
  }

  private async connect(
    filters: LogFilters,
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
            if (this.buffer.append([line]) > 0) this.reconnectAttempt = 0;
            else if (this.phase === "live") return;
            this.error = undefined;
            this.phase = "live";
            this.emit();
          },
          onError: (error) => {
            if (generation !== this.generation) return;
            if (error.code === "invalid_filter" || error.code === "forbidden") {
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
              new LogApiError("network", "Log stream closed."),
            );
          },
        },
        abort.signal,
      );
      if (generation !== this.generation) this.connection.close();
      else {
        this.error = undefined;
        this.phase = "live";
        this.emit();
      }
    } catch (error) {
      if (generation === this.generation && !abort.signal.aborted) {
        this.queueReconnect(filters, generation, error);
      }
    }
  }

  private queueReconnect(
    filters: LogFilters,
    generation: number,
    error: unknown,
  ): void {
    if (this.cancelReconnect || generation !== this.generation) return;
    this.connection?.close();
    this.connection = undefined;
    this.reconnectAttempt += 1;
    this.error = asLogError(error);
    this.phase = "reconnecting";
    this.emit();
    const delay = Math.min(1_000 * 2 ** (this.reconnectAttempt - 1), 30_000);
    this.cancelReconnect = this.schedule(() => {
      this.cancelReconnect = undefined;
      if (generation !== this.generation || !this.activeFilters) return;
      const newest = this.newestTimestamp();
      void this.connect(
        {
          ...this.activeFilters,
          startTime: newest ? this.tailStart(newest) : filters.startTime,
        },
        generation,
      );
    }, delay);
  }

  private fail(error: unknown): void {
    this.error = asLogError(error);
    this.phase = "error";
    this.connection?.close();
    this.connection = undefined;
    this.emit();
  }

  private stopActive(): void {
    this.cancelReconnect?.();
    this.cancelReconnect = undefined;
    this.connection?.close();
    this.connection = undefined;
    this.abort?.abort();
    this.abort = undefined;
  }

  private emit(): void {
    const snapshot = this.snapshot();
    for (const listener of this.listeners) listener(snapshot);
  }
}

function overlapped(timestamp: string): string {
  return new Date(Date.parse(timestamp) - TAIL_OVERLAP_MS).toISOString();
}

/** A backward page (the default) lists the most recent line first (Render's
 * contract, w8/m116); the buffer runs oldest to newest. */
function oldestFirst(
  filters: LogFilters,
  lines: readonly LogLine[],
): readonly LogLine[] {
  return filters.direction === "forward" ? lines : [...lines].reverse();
}

function asLogError(error: unknown): LogApiError {
  return error instanceof LogApiError
    ? error
    : new LogApiError(
        "unknown",
        error instanceof Error ? error.message : "Log request failed.",
      );
}
