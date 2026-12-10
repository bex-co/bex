import { describe, expect, it } from "vitest";
import { jumpRange } from "../most-recent-log";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

// w4/m884: Render's empty explorer's Jump picks the shortest range reaching
// its newest line (its Logs-*.js `nearestTimeRange`).
describe("jumpRange", () => {
  it("picks the shortest log range that reaches past the line", () => {
    expect(jumpRange(30 * MINUTE)?.id).toBe("1h");
    expect(jumpRange(58 * MINUTE + 59_000)?.id).toBe("1h");
    // An hour and a minute's reach is past Last hour.
    expect(jumpRange(HOUR)?.id).toBe("4h");
    expect(jumpRange(3 * HOUR)?.id).toBe("4h");
    expect(jumpRange(5 * HOUR)?.id).toBe("24h");
    expect(jumpRange(30 * HOUR)?.id).toBe("2d");
    expect(jumpRange(3 * DAY)?.id).toBe("7d");
    expect(jumpRange(10 * DAY)?.id).toBe("14d");
    expect(jumpRange(20 * DAY)?.id).toBe("30d");
  });

  it("stays inside the plan's window, else its longest range", () => {
    const hobby = { maxSpanSeconds: 7 * 24 * 60 * 60 };
    expect(jumpRange(3 * HOUR, hobby)?.id).toBe("4h");
    expect(jumpRange(7 * DAY, hobby)?.id).toBe("7d");
    expect(jumpRange(45 * DAY)?.id).toBe("30d");
  });
});
