import type { LogLine } from "./types";

export type LogBufferSnapshot = {
  lines: readonly LogLine[];
  paused: boolean;
  unseen: number;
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

/** Log lines in time order, each id once, the newest `capacity` of them. */
export class LogBuffer {
  private entries: { line: LogLine; at: Instant }[] = [];
  private lines: readonly LogLine[] = [];
  private ids = new Set<string>();
  private paused = false;
  private unseen = 0;

  constructor(readonly capacity = 500) {
    if (!Number.isInteger(capacity) || capacity < 1) {
      throw new Error("Log buffer capacity must be a positive integer.");
    }
  }

  replace(lines: readonly LogLine[]): void {
    this.entries = [];
    this.lines = [];
    this.ids.clear();
    this.unseen = 0;
    this.append(lines);
    this.unseen = 0;
  }

  append(lines: readonly LogLine[]): number {
    const { entries } = this;
    let added = 0;
    for (const line of lines) {
      if (this.ids.has(line.id)) continue;
      const at = instant(line.timestamp);
      // Older than everything a full buffer kept: it was dropped before.
      if (entries.length >= this.capacity && isLater(entries[0].at, at))
        continue;
      // Lines arrive nearly in order, so the place is close to the end.
      let index = entries.length;
      while (index > 0 && isLater(entries[index - 1].at, at)) index -= 1;
      entries.splice(index, 0, { line, at });
      this.ids.add(line.id);
      added += 1;
      if (entries.length > this.capacity)
        this.ids.delete(entries.shift()!.line.id);
    }
    // A new array: a list that was handed the previous one sees the change.
    if (added > 0) this.lines = entries.map(({ line }) => line);
    if (this.paused) this.unseen += added;
    return added;
  }

  setPaused(paused: boolean): void {
    this.paused = paused;
    if (!paused) this.unseen = 0;
  }

  snapshot(): LogBufferSnapshot {
    return { lines: this.lines, paused: this.paused, unseen: this.unseen };
  }
}
