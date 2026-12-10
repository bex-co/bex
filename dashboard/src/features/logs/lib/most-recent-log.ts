import {
  presetWithinBound,
  type RangeBound,
  type RangePreset,
} from "@/features/metrics/lib/range";
import { LOG_RANGE_PRESETS } from "./log-range";

// The empty explorer's newest line (w4/m884), as Render's explorer reads it
// and jumps to it (its dashboard bundle's Logs-*.js, read 2026-12-09); how
// long ago it was captured is `formatWholeUnitsAgo`.

const MINUTE_MS = 60_000;
const DAY_MS = 24 * 60 * MINUTE_MS;

/** How far back the newest-line read reaches: Render's longest log range,
 *  Last 30 days. bex-api floors it at the plan's window, as Render asks for
 *  the plan's own 7, 14 or 30 days. */
export const MOST_RECENT_LOG_WINDOW_MS = 30 * DAY_MS;

/**
 * Render's Jump to most recent logs: the shortest log range that reaches the
 * newest line (its age in whole minutes, plus one), among the ranges the
 * plan's window allows, else the longest of those.
 */
export function jumpRange(
  ageMs: number,
  bound?: RangeBound,
): RangePreset | undefined {
  const allowed = LOG_RANGE_PRESETS.filter((preset) =>
    presetWithinBound(preset, bound),
  );
  const reach = (Math.floor(ageMs / MINUTE_MS) + 1) * 60;
  return (
    allowed.find((preset) => preset.spanSeconds >= reach) ?? allowed.at(-1)
  );
}
