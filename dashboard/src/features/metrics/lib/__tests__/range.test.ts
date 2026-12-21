import { describe, it, expect } from "vitest";
import {
  BANDWIDTH_ONLY_RANGE_PRESETS,
  CLEARED_RANGE_SEARCH,
  RANGE_PRESETS,
  DEFAULT_RANGE_PRESET,
  MAX_CUSTOM_RANGE_HOURS,
  boundFloorMs,
  clusterZoomWindow,
  makeCustomRange,
  metricsPeriodSearch,
  metricsResolutions,
  parseCustomRange,
  parseMetricsRangeSearch,
  parseRangePreset,
  parseRangeSearch,
  presetWithinBound,
  rangeFromSearch,
  rangeToSearch,
  resolutionForSpan,
  resolveRange,
  youngServiceRangePreset,
  zoomRange,
  zoomWindow,
} from "../range";

describe("RANGE_PRESETS", () => {
  it("offers Render's preset ladder in ascending span order (w5/m42, +30d w5/m56)", () => {
    expect(RANGE_PRESETS.map((p) => p.id)).toEqual([
      "30m",
      "1h",
      "4h",
      "12h",
      "24h",
      "2d",
      "7d",
      "14d",
      "30d",
    ]);
    for (let i = 1; i < RANGE_PRESETS.length; i++) {
      expect(RANGE_PRESETS[i].spanSeconds).toBeGreaterThan(
        RANGE_PRESETS[i - 1].spanSeconds,
      );
    }
  });

  it("keeps every preset readable: ~120-150 points at its own resolution", () => {
    for (const p of RANGE_PRESETS) {
      const points = p.spanSeconds / p.resolutionSeconds;
      expect(points).toBeGreaterThanOrEqual(60);
      expect(points).toBeLessThanOrEqual(150);
    }
  });

  it("defaults to the 12h preset (Render's own default)", () => {
    expect(DEFAULT_RANGE_PRESET.id).toBe("12h");
  });

  it("parses supported URL values and rejects malformed/retired ones", () => {
    expect(parseRangePreset("4h")?.id).toBe("4h");
    expect(parseRangePreset("14d")?.id).toBe("14d");
    expect(parseRangePreset("30d")?.id).toBe("30d"); // w5/m56 — now offered
    // retired pre-w5/m42 ids and unsupported spans are rejected, not guessed
    expect(parseRangePreset("6h")).toBeNull();
    expect(parseRangePreset("1d")).toBeNull();
    expect(parseRangePreset("custom")).toBeNull(); // custom is not a preset
    expect(parseRangePreset(["1h"])).toBeNull();
  });
});

describe("custom range (w5/m56)", () => {
  it("builds an absolute window with a span-scaled resolution", () => {
    const made = makeCustomRange(
      "2026-07-01T00:00:00.000Z",
      "2026-07-01T04:00:00.000Z",
    );
    expect(made).toEqual({
      id: "custom",
      startTime: "2026-07-01T00:00:00.000Z",
      endTime: "2026-07-01T04:00:00.000Z",
      resolutionSeconds: resolutionForSpan(4 * 60 * 60),
    });
  });

  it("rejects a non-ascending window and one past the max query window", () => {
    expect(
      makeCustomRange("2026-07-02T00:00:00Z", "2026-07-01T00:00:00Z"),
    ).toBe("order");
    expect(makeCustomRange("bad", "also-bad")).toBe("order");
    const start = new Date("2026-07-01T00:00:00Z");
    const tooLong = new Date(
      start.getTime() + (MAX_CUSTOM_RANGE_HOURS + 1) * 60 * 60 * 1000,
    );
    expect(makeCustomRange(start.toISOString(), tooLong.toISOString())).toBe(
      "tooLong",
    );
  });

  it("round-trips a stored custom window and rejects an invalid one", () => {
    const custom = parseCustomRange(
      "2026-07-01T00:00:00.000Z",
      "2026-07-01T06:00:00.000Z",
    );
    expect(custom?.id).toBe("custom");
    expect(custom?.startTime).toBe("2026-07-01T00:00:00.000Z");
    expect(
      parseCustomRange("2026-07-02T00:00:00Z", "2026-07-01T00:00:00Z"),
    ).toBeNull();
    expect(parseCustomRange(undefined, undefined)).toBeNull();
  });
});

describe("range URL search params (w6/065)", () => {
  it("round-trips a picked preset through serialize → validate → restore", () => {
    const preset = parseRangePreset("24h")!;

    const validated = parseRangeSearch(
      rangeToSearch(preset) as Record<string, unknown>,
    );

    expect(validated).toEqual({ range: "24h" });
    expect(rangeFromSearch(validated, DEFAULT_RANGE_PRESET)).toBe(preset);
  });

  it("round-trips a custom absolute window with its bounds intact", () => {
    const custom = parseCustomRange(
      "2026-07-01T00:00:00.000Z",
      "2026-07-01T06:00:00.000Z",
    )!;

    const validated = parseRangeSearch(
      rangeToSearch(custom) as Record<string, unknown>,
    );

    expect(validated).toEqual({
      range: "custom",
      rangeStart: "2026-07-01T00:00:00.000Z",
      rangeEnd: "2026-07-01T06:00:00.000Z",
    });
    expect(rangeFromSearch(validated, DEFAULT_RANGE_PRESET)).toEqual(custom);
  });

  it("serializes every key explicitly so a preset write clears stale custom bounds", () => {
    // The router retains params an update merely omits (w7/m42) — the
    // undefineds must be present, not absent (toStrictEqual checks that).
    expect(rangeToSearch(parseRangePreset("4h")!)).toStrictEqual({
      range: "4h",
      rangeStart: undefined,
      rangeEnd: undefined,
    });
  });

  it("rejects malformed values so a bad link falls back to the surface default", () => {
    expect(parseRangeSearch({})).toStrictEqual(CLEARED_RANGE_SEARCH);
    expect(parseRangeSearch({ range: "6h" })).toStrictEqual(
      CLEARED_RANGE_SEARCH,
    ); // retired id
    expect(parseRangeSearch({ range: ["1h"] })).toStrictEqual(
      CLEARED_RANGE_SEARCH,
    );
    // custom without bounds, and custom with a backwards window
    expect(parseRangeSearch({ range: "custom" })).toStrictEqual(
      CLEARED_RANGE_SEARCH,
    );
    expect(
      parseRangeSearch({
        range: "custom",
        rangeStart: "2026-07-02T00:00:00Z",
        rangeEnd: "2026-07-01T00:00:00Z",
      }),
    ).toStrictEqual(CLEARED_RANGE_SEARCH);
    // the Logs-specific `r` Render alias deliberately does not spread here
    expect(parseRangeSearch({ r: "15m" })).toStrictEqual(CLEARED_RANGE_SEARCH);

    expect(rangeFromSearch({}, DEFAULT_RANGE_PRESET)).toBe(
      DEFAULT_RANGE_PRESET,
    );
  });
});

// w4/766: Render's `ut(hasBandwidthOnly)` drops its three shortest ranges
// on a page whose only chart is Outbound Bandwidth, and its page shows a
// range the list lacks as the list's first, Last 12 hours.
describe("a bandwidth-only page's ranges (w4/766)", () => {
  it("offers Last 12 hours to Last 30 days, at the full ladder's resolutions", () => {
    expect(BANDWIDTH_ONLY_RANGE_PRESETS.map((p) => p.id)).toEqual([
      "12h",
      "24h",
      "2d",
      "7d",
      "14d",
      "30d",
    ]);
    for (const preset of BANDWIDTH_ONLY_RANGE_PRESETS) {
      expect(preset).toBe(parseRangePreset(preset.id));
    }
    expect(BANDWIDTH_ONLY_RANGE_PRESETS[0]).toBe(DEFAULT_RANGE_PRESET);
  });

  it("opens a link naming a range under 12 hours on the default", () => {
    for (const range of ["30m", "1h", "4h"] as const) {
      expect(parseRangePreset(range, BANDWIDTH_ONLY_RANGE_PRESETS)).toBeNull();
      expect(
        rangeFromSearch(
          { range },
          DEFAULT_RANGE_PRESET,
          BANDWIDTH_ONLY_RANGE_PRESETS,
        ),
      ).toBe(DEFAULT_RANGE_PRESET);
      // Every other page keeps it.
      expect(rangeFromSearch({ range }, DEFAULT_RANGE_PRESET).id).toBe(range);
    }
    expect(
      rangeFromSearch(
        { range: "7d" },
        DEFAULT_RANGE_PRESET,
        BANDWIDTH_ONLY_RANGE_PRESETS,
      ).id,
    ).toBe("7d");
  });

  it("keeps a custom window, as Render's page does", () => {
    const search = {
      range: "custom" as const,
      rangeStart: "2026-07-01T00:00:00.000Z",
      rangeEnd: "2026-07-01T00:30:00.000Z",
    };
    expect(
      rangeFromSearch(
        search,
        DEFAULT_RANGE_PRESET,
        BANDWIDTH_ONLY_RANGE_PRESETS,
      ),
    ).toMatchObject({ id: "custom", startTime: search.rangeStart });
  });
});

describe("resolveRange", () => {
  it("computes startTime as now minus the preset's span, endTime as now", () => {
    const now = new Date("2026-07-06T12:00:00.000Z");
    const preset = RANGE_PRESETS.find((p) => p.id === "30m")!;

    const { startTime, endTime, resolutionSeconds } = resolveRange(preset, now);

    expect(endTime).toBe("2026-07-06T12:00:00.000Z");
    expect(startTime).toBe("2026-07-06T11:30:00.000Z");
    expect(resolutionSeconds).toBe(preset.resolutionSeconds);
  });

  it("slides forward with the given `now` (a later call gets a later window)", () => {
    const preset = RANGE_PRESETS.find((p) => p.id === "1h")!;
    const earlier = resolveRange(preset, new Date("2026-07-06T12:00:00.000Z"));
    const later = resolveRange(preset, new Date("2026-07-06T12:05:00.000Z"));

    expect(new Date(later.startTime).getTime()).toBeGreaterThan(
      new Date(earlier.startTime).getTime(),
    );
    expect(new Date(later.endTime).getTime()).toBeGreaterThan(
      new Date(earlier.endTime).getTime(),
    );
  });
});

// Render's two steps (its `Q` and `$`, w22/108): each threshold is inclusive.
describe("metricsResolutions", () => {
  const hours = (n: number) => n * 3600;
  const spanning = (seconds: number) => ({
    startTime: "2026-12-01T00:00:00.000Z",
    endTime: new Date(
      Date.parse("2026-12-01T00:00:00.000Z") + seconds * 1000,
    ).toISOString(),
  });

  it.each([
    [hours(0.5), 30, 240],
    [hours(12), 30, 240],
    [hours(12) + 1, 60, 1800],
    [hours(48), 60, 1800],
    [hours(48) + 1, 600, 86400],
    [hours(7 * 24), 600, 86400],
    [hours(7 * 24) + 1, 3600, 86400],
    [hours(30 * 24), 3600, 86400],
  ])(
    "reads %i seconds at %i s (app) and %i s (requests)",
    (span, app, request) => {
      expect(metricsResolutions(spanning(span))).toEqual({ app, request });
    },
  );

  it("reads a live preset's window at the steps its span takes", () => {
    const now = new Date("2026-12-01T12:00:00.000Z");
    const steps = (id: string) =>
      metricsResolutions(resolveRange(parseRangePreset(id)!, now));
    expect(steps("12h")).toEqual({ app: 30, request: 240 });
    expect(steps("7d")).toEqual({ app: 600, request: 86400 });
  });
});

// A bound (a log plan's retention, w9/m389) admits the presets inside its
// span, and its floor slides forward with the clock but never lies before
// notBeforeMs (an upgrade's kept floor).
describe("RangeBound", () => {
  const DAY = 24 * 60 * 60;
  const preset = (id: string) => RANGE_PRESETS.find((p) => p.id === id)!;

  it("admits presets up to the window", () => {
    const bound = { maxSpanSeconds: 14 * DAY };
    expect(presetWithinBound(preset("14d"), bound)).toBe(true);
    expect(presetWithinBound(preset("30d"), bound)).toBe(false);
    expect(presetWithinBound(preset("30d"), undefined)).toBe(true);
  });

  it("floors at the later of now minus the span and notBeforeMs", () => {
    const now = Date.parse("2026-11-14T12:00:00Z");
    const sliding = { maxSpanSeconds: 7 * DAY };
    expect(boundFloorMs(sliding, now)).toBe(now - 7 * DAY * 1000);
    const lapsed = {
      maxSpanSeconds: 7 * DAY,
      notBeforeMs: now - 8 * DAY * 1000,
    };
    expect(boundFloorMs(lapsed, now)).toBe(now - 7 * DAY * 1000);
    const kept = {
      maxSpanSeconds: 14 * DAY,
      notBeforeMs: now - 9 * DAY * 1000,
    };
    expect(boundFloorMs(kept, now)).toBe(now - 9 * DAY * 1000);
  });
});

describe("Render's Metrics URL (w3/m707)", () => {
  it("reads Render's t as a preset", () => {
    expect(parseMetricsRangeSearch({ t: "14d" })).toStrictEqual({
      ...CLEARED_RANGE_SEARCH,
      range: "14d",
      t: undefined,
    });
  });

  it("reads Render's <startMs>,<endMs> as a custom window", () => {
    expect(
      parseMetricsRangeSearch({ t: "1764237600000,1764241200000" }),
    ).toStrictEqual({
      range: "custom",
      rangeStart: "2025-11-27T10:00:00.000Z",
      rangeEnd: "2025-11-27T11:00:00.000Z",
      t: undefined,
    });
  });

  it.each([
    "1764241200000,1764237600000", // reversed
    "1764237600000", // one bound
    "1764237600000,1764241200000,1764244800000",
    "1.5,2.5",
    "-1,5",
    "99999999999999999999,99999999999999999999", // past a Date's range
    "1700000000000,1764241200000", // wider than 30 days
    "6h", // a log preset, not Metrics'
  ])("opens the default window for a t it cannot read (%s)", (t) => {
    expect(parseMetricsRangeSearch({ t })).toStrictEqual({
      ...CLEARED_RANGE_SEARCH,
      t: undefined,
    });
  });

  it("ignores a t the router parsed as a number", () => {
    expect(parseMetricsRangeSearch({ t: 1764237600000 })).toStrictEqual({
      ...CLEARED_RANGE_SEARCH,
      t: undefined,
    });
  });

  it("lets bex's own range win, even a custom one t would replace", () => {
    expect(parseMetricsRangeSearch({ range: "1h", t: "7d" })).toMatchObject({
      range: "1h",
    });
    expect(parseMetricsRangeSearch({ range: "custom", t: "7d" })).toStrictEqual(
      { ...CLEARED_RANGE_SEARCH, t: undefined },
    );
  });

  it.each([
    ["5m", "30m"],
    ["15m", "30m"],
    ["30m", "30m"],
    ["1h", "1h"],
    ["4h", "4h"],
    ["12h", "12h"],
    ["24h", "24h"],
    ["2d", "2d"],
    ["1w", "7d"],
  ])("maps Render's legacy period %s to %s", (period, range) => {
    expect(metricsPeriodSearch(period)).toEqual({ range });
  });

  it("maps no other period", () => {
    for (const period of [undefined, "", "7d", "30d", "toString"]) {
      expect(metricsPeriodSearch(period)).toBeUndefined();
    }
  });
});

// Render's `Wt` (service-metrics-utils, read 2026-12-01): the first of 30m,
// 1h, 4h and 12h whose span covers the service's age, and nothing from 12
// hours on (w4/769).
describe("youngServiceRangePreset", () => {
  const CREATED = "2026-12-01T00:00:00.000Z";
  const MINUTE = 60 * 1000;
  const at = (ms: number) => Date.parse(CREATED) + ms;

  it.each([
    [0, "30m"],
    [10 * MINUTE, "30m"],
    [30 * MINUTE, "30m"],
    [30 * MINUTE + 1, "1h"],
    [60 * MINUTE, "1h"],
    [60 * MINUTE + 1, "4h"],
    [4 * 60 * MINUTE, "4h"],
    [4 * 60 * MINUTE + 1, "12h"],
    [12 * 60 * MINUTE - 1, "12h"],
  ])("opens a service %i ms old on %s", (ageMs, preset) => {
    expect(youngServiceRangePreset(CREATED, at(ageMs))?.id).toBe(preset);
  });

  it.each([
    ["12 hours old", CREATED, at(12 * 60 * MINUTE)],
    ["2 days old", CREATED, at(48 * 60 * MINUTE)],
    ["created in the future", CREATED, at(-1)],
    ["with no creation time", null, at(0)],
    ["with an empty creation time", "", at(0)],
    ["with an unreadable creation time", "yesterday", at(0)],
  ])("opens a service %s on the default", (_name, createdAt, nowMs) => {
    expect(youngServiceRangePreset(createdAt, nowMs)).toBeNull();
  });
});

// w37/m925: a chart zoom, Render's `ut` and `rn` (metrics-*.js, 2026-12-10).
describe("chart zoom windows", () => {
  const T = Date.parse("2026-12-10T12:00:00Z");
  const S = 1000;
  const MIN = 60 * S;
  const H = 60 * MIN;

  it("orders a window and keeps one 30 s or wider as it is", () => {
    expect(zoomWindow(T + 30 * S, T)).toEqual([T, T + 30 * S]);
    expect(zoomWindow(T, T + 5 * MIN)).toEqual([T, T + 5 * MIN]);
  });

  it("widens a window under 30 s to 30 s about its midpoint", () => {
    expect(zoomWindow(T, T + 10 * S)).toEqual([T - 10 * S, T + 20 * S]);
    expect(zoomWindow(T, T)).toEqual([T - 15 * S, T + 15 * S]);
  });

  it.each([
    ["under 5 minutes", 2 * MIN, 10 * S],
    ["of 5 minutes", 5 * MIN, MIN],
    ["under an hour", 30 * MIN, MIN],
    ["under a day", 3 * H, 10 * MIN],
    ["of a day or more", 24 * H, H],
  ])("pads a cluster spanning %s as Render pads it", (_name, span, pad) => {
    // Events out of order: the window runs from the first to the last.
    expect(clusterZoomWindow([T + span, T, T + span / 2])).toEqual([
      T - pad,
      T + span + pad,
    ]);
  });

  it("widens a cluster of events a moment apart to Render's 30 s", () => {
    expect(clusterZoomWindow([T, T + 2 * S])).toEqual([T - 14 * S, T + 16 * S]);
  });

  it("makes a zoom the page's custom range, in either order", () => {
    expect(zoomRange(T + 40 * MIN, T + 10 * MIN)).toEqual({
      id: "custom",
      startTime: "2026-12-10T12:10:00.000Z",
      endTime: "2026-12-10T12:40:00.000Z",
      resolutionSeconds: 15,
    });
    // A drag lands between milliseconds; the range holds whole ones.
    expect(zoomRange(T + 0.4, T + MIN + 0.6)).toMatchObject({
      startTime: "2026-12-10T12:00:00.000Z",
      endTime: "2026-12-10T12:01:00.001Z",
    });
  });

  it("makes no range of a window it cannot read", () => {
    expect(zoomRange(Number.NaN, T)).toBeNull();
    expect(zoomRange(T, Number.POSITIVE_INFINITY)).toBeNull();
  });
});
