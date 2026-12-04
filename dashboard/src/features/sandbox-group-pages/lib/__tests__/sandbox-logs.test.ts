import { describe, expect, it } from "vitest";
import {
  DEFAULT_LOG_RANGE,
  isCustomLogRange,
  isLiveTail,
} from "@/features/logs/lib/log-range";
import {
  SANDBOX_STATUSES,
  isEndedSandbox,
} from "@/features/sandbox-group-pages/lib/sandbox-view";
import {
  executionLogRange,
  sandboxLogRange,
} from "@/features/sandbox-group-pages/lib/sandbox-logs";

/**
 * A sandbox drawer's Logs tab opens on a range it picks from the sandbox, or
 * from the command a "View in logs" focuses (w1/m757). The contract, as the
 * drawer reads it: Live tail for a sandbox that has not ended, else the
 * sandbox's own run padded 15 s on each side, and the last hour when its
 * start is unknown; a command's run, or Live tail while it still runs.
 */

const T0 = Date.parse("2026-12-03T12:00:00.000Z");
const iso = (ms: number) => new Date(ms).toISOString();

describe("a sandbox's Logs tab range (w1/m757)", () => {
  it("is Live tail exactly while the sandbox has not ended", () => {
    const probed: string[] = [];
    for (const status of [...SANDBOX_STATUSES, "adrift", ""]) {
      probed.push(status);
      const range = sandboxLogRange({
        status,
        startedAt: iso(T0 - 3_600_000),
        createdAt: iso(T0 - 3_600_000),
        endedAt: iso(T0),
      });
      expect(
        isLiveTail(range),
        `${status || "(empty)"} opens on ${JSON.stringify(range)}`,
      ).toBe(!isEndedSandbox(status));
    }
    // Every known status plus an unknown and an empty one took part.
    expect(probed).toHaveLength(SANDBOX_STATUSES.length + 2);
  });

  it("covers an ended sandbox's run, 15 s wider on each side", () => {
    const start = T0 - 3_600_000;
    const end = T0 - 600_000;
    for (const status of ["terminated", "errored"]) {
      const range = sandboxLogRange({
        status,
        startedAt: iso(start),
        createdAt: iso(start - 60_000),
        endedAt: iso(end),
      });
      expect(isCustomLogRange(range), `${status} opens on a window`).toBe(
        true,
      );
      if (!isCustomLogRange(range)) continue;
      expect(range.startTime).toBe(iso(start - 15_000));
      expect(range.endTime).toBe(iso(end + 15_000));
    }
  });

  it("falls back to the creation when the start is unknown, and to the last hour without one", () => {
    const created = T0 - 3_600_000;
    const ended = T0 - 600_000;
    const fromCreated = sandboxLogRange({
      status: "terminated",
      startedAt: null,
      createdAt: iso(created),
      endedAt: iso(ended),
    });
    expect(isCustomLogRange(fromCreated)).toBe(true);
    if (isCustomLogRange(fromCreated)) {
      expect(fromCreated.startTime).toBe(iso(created - 15_000));
      expect(fromCreated.endTime).toBe(iso(ended + 15_000));
    }
    // An ended sandbox with no start at all reads the last hour, never Live.
    expect(
      sandboxLogRange({
        status: "errored",
        startedAt: null,
        createdAt: null,
        endedAt: iso(ended),
      }),
    ).toBe(DEFAULT_LOG_RANGE);
  });

  it("reads an ended sandbox with no end time on its start alone", () => {
    const start = T0 - 3_600_000;
    const range = sandboxLogRange({
      status: "terminated",
      startedAt: iso(start),
      createdAt: iso(start),
      endedAt: null,
    });
    expect(isCustomLogRange(range)).toBe(true);
    if (isCustomLogRange(range)) {
      expect(range.startTime).toBe(iso(start - 15_000));
      expect(range.endTime).toBe(iso(start + 15_000));
    }
  });

  it("reads the last hour when the timestamps do not parse, or the end predates the padded start", () => {
    expect(
      sandboxLogRange({
        status: "terminated",
        startedAt: "not-a-time",
        createdAt: "also-not-a-time",
        endedAt: iso(T0),
      }),
    ).toBe(DEFAULT_LOG_RANGE);
    // An end more than the padding before the start is no window at all.
    expect(
      sandboxLogRange({
        status: "terminated",
        startedAt: iso(T0),
        createdAt: iso(T0),
        endedAt: iso(T0 - 3_600_000),
      }),
    ).toBe(DEFAULT_LOG_RANGE);
  });
});

describe("an execution event's View in logs (w1/m757)", () => {
  it("is Live tail while the command still runs", () => {
    expect(
      executionLogRange({ startedAt: iso(T0 - 60_000), completedAt: null }),
    ).toEqual({ id: "live" });
  });

  it("covers the command's run, 15 s wider on each side", () => {
    const start = T0 - 300_000;
    const end = T0 - 60_000;
    const range = executionLogRange({
      startedAt: iso(start),
      completedAt: iso(end),
    });
    expect(isCustomLogRange(range)).toBe(true);
    if (isCustomLogRange(range)) {
      expect(range.startTime).toBe(iso(start - 15_000));
      expect(range.endTime).toBe(iso(end + 15_000));
    }
  });

  it("reads a command with no start on its completion alone", () => {
    const end = T0 - 60_000;
    const range = executionLogRange({ startedAt: null, completedAt: iso(end) });
    expect(isCustomLogRange(range)).toBe(true);
    if (isCustomLogRange(range)) {
      expect(range.startTime).toBe(iso(end - 15_000));
      expect(range.endTime).toBe(iso(end + 15_000));
    }
  });

  it("stays Live tail when a finished command's timestamps do not parse", () => {
    // The twin above falls back to the last hour there; a command's event
    // keeps Live tail. Both are unreachable from the server's RFC 3339
    // timestamps — this pins the current contract, not a preference.
    expect(
      isLiveTail(
        executionLogRange({ startedAt: "not-a-time", completedAt: "nope" }),
      ),
    ).toBe(true);
  });
});
