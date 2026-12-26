import type { LogLine } from "./types";

export type LogBufferSnapshot = {
  /** What to show: while paused, the lines there were when it was paused. */
  lines: readonly LogLine[];
  paused: boolean;
  unseen: number;
  /** The last pause outlasted the buffer, so lines nobody saw are gone. */
  skipped: boolean;
  /** Counts the results shown: another number, other lines from the start. */
  results: number;
};

type Instant = { milliseconds: number; fraction: string };

// The server writes up to nine fractional digits and Date keeps three.
function instant(timestamp: string): Instant {
  return {
    milliseconds: Date.parse(timestamp),
    fraction: (/\.(\d+)/.exec(timestamp)?.[1] ?? "").padEnd(9, "0"),
  };
}

function isLater(left: Instant, right: Instant): boolean {
  return left.milliseconds === right.milliseconds
    ? left.fraction > right.fraction
    : left.milliseconds > right.milliseconds;
}

// How much the kept lines may hold, counted as the JSON they arrive in. A
// reconnect can read a full buffer again, and a stream ends at 32 MiB
// (rest-transport): even with every character escaped as six, this fits.
const MAX_SIZE = 4 * 1024 * 1024;

/** Log lines in time order, each id once: the newest `capacity` of them, or
 * fewer when those hold more than 4 MiB. The newest line always stays. */
export class LogBuffer {
  private entries: { line: LogLine; at: Instant; size: number }[] = [];
  private size = 0;
  /** Newer lines have pushed older ones out. */
  private trimmed = false;
  private newest: readonly LogLine[] = [];
  /** Set while paused. `newest` is never mutated, so holding it is enough. */
  private held?: readonly LogLine[];
  private ids = new Set<string>();
  private unseen = 0;
  private gap = false;
  private skipped = false;
  private results = 0;

  constructor(readonly capacity = 500) {
    if (!Number.isInteger(capacity) || capacity < 1) {
      throw new Error("Log buffer capacity must be a positive integer.");
    }
  }

  /** The newest lines, also while paused. */
  get lines(): readonly LogLine[] {
    return this.newest;
  }

  /** Whether it takes no more lines from before its oldest one. */
  get full(): boolean {
    return this.trimmed || this.entries.length >= this.capacity;
  }

  /** Of the oldest line that has a time: bex-api's own line for a removed
   * container has none. */
  get oldestTimestamp(): string | undefined {
    return this.oldestTimed()?.line.timestamp;
  }

  private oldestTimed() {
    return this.entries.find(({ at }) => !Number.isNaN(at.milliseconds));
  }

  /** Other results: they are shown at once, also while paused. */
  replace(lines: readonly LogLine[]): void {
    this.load(lines);
    this.results += 1;
    this.unseen = 0;
    this.gap = false;
    this.skipped = false;
    if (this.held) this.held = this.newest;
  }

  /** Newer lines of the same results, with a gap before them. */
  skipTo(lines: readonly LogLine[]): void {
    this.load(lines);
    this.gap = true;
  }

  private load(lines: readonly LogLine[]): void {
    this.entries = [];
    this.newest = [];
    this.size = 0;
    this.trimmed = false;
    this.ids.clear();
    this.append(lines);
  }

  append(lines: readonly LogLine[]): number {
    const { entries } = this;
    let added = 0;
    for (const line of lines) {
      if (this.ids.has(line.id)) continue;
      const at = instant(line.timestamp);
      // Older than everything a full buffer kept: it was dropped before.
      const first = this.full ? this.oldestTimed() : undefined;
      if (first && isLater(first.at, at)) continue;
      // Lines arrive nearly in order, so the place is close to the end.
      let index = entries.length;
      while (index > 0 && isLater(entries[index - 1].at, at)) index -= 1;
      const size = JSON.stringify(line).length;
      entries.splice(index, 0, { line, at, size });
      this.size += size;
      this.ids.add(line.id);
      added += 1;
      while (
        entries.length > this.capacity ||
        (this.size > MAX_SIZE && entries.length > 1)
      ) {
        const oldest = entries.shift()!;
        this.size -= oldest.size;
        this.ids.delete(oldest.line.id);
        this.trimmed = true;
      }
    }
    // A new array: a list that was handed the previous one sees the change.
    if (added > 0) this.newest = entries.map(({ line }) => line);
    if (this.held) this.unseen += added;
    return added;
  }

  setPaused(paused: boolean): void {
    if (paused === (this.held !== undefined)) return;
    // Fewer new lines are left than came: the others were pushed out unseen.
    const seen = new Set(this.held);
    const left = this.newest.filter((line) => !seen.has(line)).length;
    this.skipped = !paused && (this.gap || this.unseen > left);
    this.held = paused ? this.newest : undefined;
    this.gap = false;
    this.unseen = 0;
  }

  snapshot(): LogBufferSnapshot {
    return {
      lines: this.held ?? this.newest,
      paused: this.held !== undefined,
      unseen: this.unseen,
      skipped: this.skipped,
      results: this.results,
    };
  }
}
