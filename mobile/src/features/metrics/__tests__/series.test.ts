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
    expect(formatMetricValue(snapshot.unit, snapshot.current ?? 0, t)).toBe(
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

  it("names the CPU unit in the chosen language", () => {
    expect(formatMetricValue("cpu", 0.05, t)).toBe("0.050 cores");
    expect(formatMetricValue("cpu", 0.05, translator("ru"))).toBe("0.050 ядер");
  });

  it("formats the GraphQL MB bandwidth unit", () => {
    expect(formatMetricValue("MB", 0.5, t)).toBe("512.0 KiB");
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
