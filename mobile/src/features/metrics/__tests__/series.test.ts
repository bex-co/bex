import {
  adaptMetricSeries,
  formatMetricValue,
  newestMetricTimestamp,
} from "../series";
import {
  CATALOGS,
  translator,
} from "../../../translations/__tests__/translator";
import { degradedSourcesNote } from "../../usage/usage-glance";

const t = translator("en");

describe("mobile metric snapshots", () => {
  it("sorts irregular points, totals aligned instances, and keeps resets", () => {
    const snapshot = adaptMetricSeries([
      {
        unit: "bytes",
        labels: [{ field: "instance", value: "a" }],
        values: [
          { time: "2026-01-01T00:02:00Z", value: 2 },
          { time: "2026-01-01T00:00:00Z", value: 8 },
          { time: "2026-01-01T00:01:00Z", value: 0 },
        ],
      },
      {
        unit: "bytes",
        labels: [{ field: "instance", value: "b" }],
        values: [{ time: "2026-01-01T00:02:00Z", value: 3 }],
      },
    ]);
    expect(snapshot.points.map((point) => point.value)).toEqual([8, 0, 5]);
    expect(snapshot.current).toBe(5);
    expect(snapshot.partial).toBe(false);
  });

  it("distinguishes empty and partial data while retaining valid samples", () => {
    expect(adaptMetricSeries([]).current).toBe(null);
    const partial = adaptMetricSeries([
      {
        unit: "cpu",
        labels: null,
        values: [
          { time: "bad", value: 4 },
          { time: "2026-01-01T00:00:00Z", value: 1 },
        ],
      },
    ]);
    expect(partial.points.length).toBe(1);
    expect(partial.partial).toBe(true);
  });

  it("carries degraded-source semantics and formats units", () => {
    const snapshot = adaptMetricSeries([
      {
        unit: "bytes",
        labels: [{ field: "degraded_sources", value: "direct,websocket" }],
        values: [{ time: "2026-01-01T00:00:00Z", value: 1024 }],
      },
    ]);
    expect(snapshot.degradedSources).toEqual(["websocket", "direct"]);
    expect(formatMetricValue(snapshot.unit, snapshot.current, t, "en")).toBe(
      "1.0 KiB",
    );
  });

  it("names the undercounted sources, and newer ones as one, in every language", () => {
    const degraded = (value: string) => ({
      unit: "bytes",
      labels: [{ field: "degraded_sources", value }],
      values: [],
    });
    const { degradedSources } = adaptMetricSeries([
      degraded("future_source,key_value"),
      degraded("direct,key_value,newer_source"),
    ]);
    expect(degradedSourcesNote(t, degradedSources, "metrics.degraded")).toBe(
      "May be undercounted: Service-Initiated, Key Value bandwidth, Other sources",
    );
    for (const language of Object.keys(CATALOGS) as (keyof typeof CATALOGS)[]) {
      const { direct, key_value, other } =
        CATALOGS[language].usageGlance.sources;
      expect(
        degradedSourcesNote(
          translator(language),
          degradedSources,
          "metrics.degraded",
        ),
      ).toBe(
        translator(language)("metrics.degraded", {
          sources: [direct, key_value, other].join(", "),
        }),
      );
    }
  });

  const shown = (
    language: keyof typeof CATALOGS,
    unit: string,
    value: number,
  ) =>
    // A percent sign's space does not break the line.
    formatMetricValue(unit, value, translator(language), language).replace(
      /\u00a0/g,
      " ",
    );

  it("writes every unit the chosen language's way", () => {
    for (const [unit, value, en, de, ru] of [
      ["cpu", 0.05, "0.050 cores", "0,050 Kerne", "0,050 ядер"],
      ["cpu", 0, "0.000 cores", "0,000 Kerne", "0,000 ядер"],
      ["bytes", 1_536, "1.5 KiB", "1,5 KiB", "1,5 KiB"],
      ["bytes", 512, "512 B", "512 B", "512 B"],
      ["MB", 0.5, "512.0 KiB", "512,0 KiB", "512,0 KiB"],
      ["percentage", 42.25, "42.3%", "42,3 %", "42,3 %"],
      ["seconds", 1.5, "1,500 ms", "1.500 ms", "1 500 ms"],
      ["count", 12_345, "12,345", "12.345", "12 345"],
      ["", 1.25, "1.25", "1,25", "1,25"],
    ] as const) {
      expect(shown("en", unit, value)).toBe(en);
      expect(shown("de", unit, value)).toBe(de);
      expect(shown("ru", unit, value)).toBe(ru);
    }
  });

  it("never shows a use above zero as zero", () => {
    expect(shown("en", "cpu", 0.0002)).toBe("<0.001 cores");
    expect(shown("de", "cpu", 0.0002)).toBe("<0,001 Kerne");
    expect(shown("ru", "cpu", 0.0002)).toBe("<0,001 ядер");
    expect(shown("en", "cpu", 0.001)).toBe("0.001 cores");
    expect(shown("de", "percentage", 0.04)).toBe("<0,1 %");
    expect(shown("en", "percentage", 0.1)).toBe("0.1%");
    expect(shown("en", "bytes", 0.2)).toBe("<1 B");
  });

  it("selects the newest real observation across sparse snapshots", () => {
    const older = adaptMetricSeries([
      {
        unit: "count",
        labels: null,
        values: [{ time: "2026-01-01T00:00:00Z", value: 1 }],
      },
    ]);
    const newer = adaptMetricSeries([
      {
        unit: "count",
        labels: null,
        values: [{ time: "2026-01-01T00:01:00Z", value: 2 }],
      },
    ]);
    expect(newestMetricTimestamp([older, newer])).toBe(
      "2026-01-01T00:01:00.000Z",
    );
    expect(newestMetricTimestamp([adaptMetricSeries([])])).toBe(null);
  });
});
