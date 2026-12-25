import { describe, expect, it } from "vitest";
import {
  nextLatency,
  pageSizer,
  readAheadPx,
  scrolledTo,
  velocityAt,
} from "@/features/sandbox-group-pages/lib/read-ahead";

// Render's helpers of the bundle of 2026-12-25 (`fm`, `dm`, `um`, `pm`,
// `mf`), read by w8-routine/514; the Events panel's tests in
// sandbox-drawer.test.tsx drive them through scrolling.
describe("the Events panel's read-ahead (w8-routine/514)", () => {
  it("smooths the reader's speed, drops it on a turn, and starts from rest after a pause", () => {
    const rest = { top: 1000, time: 0, velocity: 0 };
    const up = scrolledTo(rest, 600, 100);
    expect(up).toEqual({ top: 600, time: 100, velocity: -1.6 });
    expect(scrolledTo(up, 200, 200).velocity).toBeCloseTo(-2.56);
    // Back down: the old speed toward the top is dropped.
    expect(scrolledTo(up, 700, 200).velocity).toBeCloseTo(0.4);
    expect(scrolledTo(up, 200, 601)).toEqual({
      top: 200,
      time: 601,
      velocity: 0,
    });
    // No time passed: nothing to measure.
    expect(scrolledTo(up, 500, 100)).toBe(up);
  });

  it("fades the reader's speed to rest over 500 ms", () => {
    const motion = { top: 0, time: 1000, velocity: -2 };
    expect(velocityAt(motion, 1000)).toBe(-2);
    expect(velocityAt(motion, 1250)).toBe(-1);
    expect(velocityAt(motion, 1500)).toBeCloseTo(0);
    expect(velocityAt(motion, 9000)).toBeCloseTo(0);
  });

  it("plans with a slower page at once, a faster one a tenth at a time, and no more than 3 s", () => {
    expect(nextLatency(500, 1500)).toBe(1500);
    expect(nextLatency(1500, 500)).toBeCloseTo(1400);
    expect(nextLatency(500, 60_000)).toBe(3000);
  });

  it("reads ahead one panel height at rest, two toward the top, or the reader's reach in twice the latency, up to 150 rows", () => {
    expect(readAheadPx(0, 500, 700)).toBe(700);
    expect(readAheadPx(0, 500, 0)).toBe(20);
    expect(readAheadPx(0.1, 500, 700)).toBe(1400);
    expect(readAheadPx(3, 500, 700)).toBe(3000);
    expect(readAheadPx(3, 1500, 700)).toBe(6600);
    // A panel taller than 150 rows reads ahead two of its heights.
    expect(readAheadPx(3, 1500, 4000)).toBe(8000);
  });

  it("grows the page to 100 and then 150 for a reader who keeps scrolling toward the top, near enough to it", () => {
    const sizer = pageSizer();
    expect(sizer.pageSize(10, 0)).toBe(50);
    sizer.noteScroll(-20, 0);
    sizer.noteScroll(-17, 100);
    // 37 rows: not yet three quarters of 50.
    expect(sizer.pageSize(10, 100)).toBe(50);
    sizer.noteScroll(-1, 150);
    expect(sizer.pageSize(10, 150)).toBe(100);
    expect(sizer.pageSize(150, 150)).toBe(100);
    expect(sizer.pageSize(151, 150)).toBe(50);
    sizer.noteScroll(-40, 200);
    sizer.noteScroll(-40, 300);
    expect(sizer.pageSize(100, 300)).toBe(150);
    expect(sizer.pageSize(101, 300)).toBe(100);
  });

  it("needs two moves 100 ms apart to grow the page", () => {
    const sizer = pageSizer();
    sizer.noteScroll(-60, 0);
    expect(sizer.pageSize(10, 0)).toBe(50);
    sizer.noteScroll(-1, 99);
    expect(sizer.pageSize(10, 99)).toBe(50);
    sizer.noteScroll(-1, 100);
    expect(sizer.pageSize(10, 100)).toBe(100);
  });

  it("asks 50 events again after a turn, a second with no move, or of a reader moving away from the top", () => {
    const grown = () => {
      const sizer = pageSizer();
      sizer.noteScroll(-20, 0);
      sizer.noteScroll(-20, 100);
      expect(sizer.pageSize(10, 100)).toBe(100);
      return sizer;
    };
    const turned = grown();
    turned.noteScroll(1, 200);
    expect(turned.pageSize(10, 200)).toBe(50);
    turned.noteScroll(-1, 300);
    expect(turned.pageSize(10, 300)).toBe(50);

    expect(grown().pageSize(10, 1101)).toBe(50);
    expect(grown().pageSize(10, 1100)).toBe(100);

    const down = pageSizer();
    down.noteScroll(20, 0);
    down.noteScroll(20, 100);
    expect(down.pageSize(10, 100)).toBe(50);
  });

  it("restarts its window after 2 s, so slow scrolling never grows the page", () => {
    const sizer = pageSizer();
    for (let at = 0; at <= 8000; at += 900) sizer.noteScroll(-10, at);
    expect(sizer.pageSize(10, 8100)).toBe(50);
  });
});
