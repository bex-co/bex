import { parseCustomRange } from "@/features/metrics/lib/range";
import {
  DEFAULT_LOG_RANGE,
  LIVE_TAIL,
  type LogRange,
} from "@/features/logs/lib/log-range";
import { isEndedSandbox } from "./sandbox-view";

// A sandbox's Logs tab (w1/m757): Render's sandbox drawer reads the log
// explorer for the sandbox's group and the sandbox, on a range it picks from
// the sandbox, or from the command a "View in logs" focuses, 15 seconds wider
// on each side (its `SZ`).
const PAD_MS = 15_000;

function padded(start: string, end: string): LogRange | null {
  const from = Date.parse(start);
  const to = Date.parse(end);
  if (Number.isNaN(from) || Number.isNaN(to)) return null;
  return parseCustomRange(
    new Date(from - PAD_MS).toISOString(),
    new Date(to + PAD_MS).toISOString(),
  );
}

/**
 * The range a sandbox's Logs tab opens on when its URL names none, Render's:
 * Live tail for a sandbox that has not ended, else the sandbox's own run,
 * from its start to its end, and the last hour when its start is unknown.
 */
export function sandboxLogRange(sandbox: {
  status: string;
  startedAt?: string | null;
  createdAt?: string | null;
  endedAt?: string | null;
}): LogRange {
  if (!isEndedSandbox(sandbox.status)) return LIVE_TAIL;
  const start = sandbox.startedAt ?? sandbox.createdAt;
  if (!start) return DEFAULT_LOG_RANGE;
  return padded(start, sandbox.endedAt ?? start) ?? DEFAULT_LOG_RANGE;
}

/**
 * The range an execution event's "View in logs" opens, Render's
 * `onViewLogs({startedAt, completedAt})`: the command's run, or Live tail
 * from now for a command still running.
 */
export function executionLogRange(event: {
  startedAt: string | null;
  completedAt: string | null;
}): LogRange {
  if (!event.completedAt) return LIVE_TAIL;
  return (
    padded(event.startedAt ?? event.completedAt, event.completedAt) ??
    LIVE_TAIL
  );
}
