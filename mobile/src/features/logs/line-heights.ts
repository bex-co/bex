import type { LogLine } from "./types";

const NONE: readonly LogLine[] = [];

/**
 * How tall the row of each line is, for FlatList's `getItemLayout`. FlatList
 * itself keeps a height with the row's index: once a full log drops its oldest
 * line, it goes by the average for every row it does not draw, and drawing one
 * of another height moves the rows below it.
 */
export class LineHeights {
  private known = new Map<string, number>();
  /** Those of another text size or width. They stand in for the right ones:
   * without them a reader who turns the phone would lose the place. */
  private outdated = new Set<string>();
  /** Of rows drawn out of sight, until there is one for every line. */
  private found = new Map<string, number>();
  /** Stands in for a height not known yet. Only other lines change it: a paused
   * log's do not, so the rows not drawn stay where they are. */
  private average = 0;
  /** Where each row starts, and where the last one ends. */
  private tops: number[] = [];
  /** What `tops` is of. */
  private lines?: ArrayLike<LogLine>;
  private stale = false;

  /** The list drew the row. Answers whether all others are outdated now. */
  drawn(id: string, height: number): boolean {
    const wasOutdated = this.outdated.delete(id);
    const before = this.known.get(id);
    if (before === height) return false;
    // A line stays as it is, so the text size or the width changed, for all.
    // Less than a point is the rounding to the screen's pixels.
    const resized =
      before !== undefined && Math.abs(before - height) > 1 && !wasOutdated;
    if (resized) {
      this.outdated = new Set(this.known.keys());
      this.outdated.delete(id);
      this.found.clear();
    }
    this.known.set(id, height);
    this.stale = true;
    return resized;
  }

  /** The row was drawn out of sight. */
  measured(id: string, height: number): void {
    this.found.set(id, height);
  }

  /**
   * The next lines to draw out of sight, or none. The heights found this way
   * count from when the last one is in: they move the end, once.
   */
  toMeasure(lines: readonly LogLine[], most: number): readonly LogLine[] {
    const missing = lines.filter(
      ({ id }) => this.isMissing(id) && !this.found.has(id),
    );
    if (missing.length > 0) return missing.slice(-most);
    for (const [id, height] of this.found)
      if (this.isMissing(id)) this.known.set(id, height);
    this.stale ||= this.found.size > 0;
    this.found.clear();
    this.outdated.clear();
    return NONE;
  }

  private isMissing(id: string): boolean {
    return !this.known.has(id) || this.outdated.has(id);
  }

  layout = (
    lines: ArrayLike<LogLine> | null | undefined,
    index: number,
  ): { index: number; offset: number; length: number } => {
    if (lines && (lines !== this.lines || this.stale)) this.stack(lines);
    const offset = this.tops[index];
    return { index, offset, length: this.tops[index + 1] - offset };
  };

  private stack(lines: ArrayLike<LogLine>): void {
    const ids = Array.from(lines, ({ id }) => id);
    const heights = ids.map((id) => this.known.get(id));
    if (lines !== this.lines) {
      const known = heights.filter((height) => height !== undefined);
      if (known.length > 0)
        this.average =
          known.reduce((sum, height) => sum + height) / known.length;
    }
    let top = 0;
    this.tops = [0];
    for (const height of heights)
      this.tops.push((top += height ?? this.average));
    this.lines = lines;
    this.stale = false;
    // Lines that left the log.
    if (this.known.size > 2 * ids.length) {
      const kept = new Set(ids);
      for (const id of this.known.keys())
        if (!kept.has(id)) this.known.delete(id);
    }
  }
}
