import {
  aggregateTotals,
  buildUsageGlance,
  degradedSourcesNote,
  formatUsageTotal,
  usageMeterLabel,
} from "../usage-glance";
import {
  CATALOGS,
  translator,
} from "../../../translations/__tests__/translator";
import { en } from "../../../translations/en";

const t = translator("en");
const amount = (kind: string, total: number) =>
  formatUsageTotal(kind, total, t, "en");

describe("mobile usage glance", () => {
  it("keeps partial totals visible with the common evidence watermark", () => {
    const glance = buildUsageGlance({
      summary: {
        period: "2026-08",
        coverage: {
          state: "partial",
          through: "2026-08-02T10:00:00Z",
          degradedSources: ["http", "other", " direct ", "http", null],
        },
        services: [
          {
            rows: [
              { kind: "egress_bytes", total: 2_048 },
              { kind: "instance_seconds", total: 3_600 },
            ],
          },
          { rows: [{ kind: "egress_bytes", total: 1_024 }] },
        ],
      },
    });

    expect(glance).toEqual({
      period: "2026-08",
      state: "partial",
      refreshUnavailable: false,
      through: "2026-08-02T10:00:00.000Z",
      degradedSources: ["http", "direct", "other"],
      totals: [
        { kind: "instance_seconds", total: 3_600 },
        { kind: "egress_bytes", total: 3_072 },
      ],
    });
  });

  it("does not present legacy totals as complete", () => {
    const glance = buildUsageGlance({
      summary: {
        period: "2026-08",
        coverage: null,
        services: [{ rows: [{ kind: "egress_bytes", total: 512 }] }],
      },
    });
    expect(glance.state).toBe("unknown");
    expect(glance.totals).toEqual([{ kind: "egress_bytes", total: 512 }]);
    expect(glance.through).toBe(null);
  });

  it("distinguishes proven healthy empty from unavailable and unknown", () => {
    expect(
      buildUsageGlance({
        summary: {
          coverage: { state: "complete" },
          services: [],
        },
      }).state,
    ).toBe("healthy-empty");
    expect(buildUsageGlance({ summary: null, unavailable: true }).state).toBe(
      "unavailable",
    );
    expect(buildUsageGlance({ summary: null }).state).toBe("unknown");
  });

  it("requires genuine empty or explicit zero evidence for healthy empty", () => {
    expect(
      buildUsageGlance({
        summary: {
          coverage: { state: "complete" },
          services: [{ rows: [] }],
        },
      }).state,
    ).toBe("healthy-empty");
    for (const services of [
      undefined,
      [{ rows: [{ kind: "egress_bytes", total: null }] }],
      [
        {
          rows: [
            { kind: "egress_bytes", total: 0 },
            { kind: "build_seconds", total: null },
          ],
        },
      ],
    ]) {
      const glance = buildUsageGlance({
        summary: { coverage: { state: "complete" }, services },
      });
      expect(glance.state).toBe("complete");
    }
  });

  it("never upgrades partial or unknown zero totals to complete", () => {
    for (const coverage of ["partial", "mystery"]) {
      const glance = buildUsageGlance({
        summary: {
          coverage: { state: coverage },
          services: [{ rows: [{ kind: "instance_seconds", total: 0 }] }],
        },
      });
      expect(glance.state).toBe(coverage === "partial" ? "partial" : "unknown");
      expect(glance.totals).toEqual([{ kind: "instance_seconds", total: 0 }]);
    }
  });

  it("retains explicit zero but never invents it from missing totals", () => {
    const totals = aggregateTotals([
      {
        rows: [
          { kind: "instance_seconds", total: 0 },
          { kind: "egress_bytes", total: null },
          { kind: "build_seconds" },
          { kind: "storage_gb_seconds", total: Number.NaN },
          { kind: "negative", total: -1 },
        ],
      },
    ]);
    expect(totals).toEqual([{ kind: "instance_seconds", total: 0 }]);
    expect(
      buildUsageGlance({
        summary: {
          coverage: { state: "complete" },
          services: [{ rows: [{ kind: "instance_seconds", total: 0 }] }],
        },
      }).state,
    ).toBe("healthy-empty");
  });

  it("keeps cached evidence visible when refresh becomes unavailable", () => {
    const glance = buildUsageGlance({
      summary: {
        coverage: { state: "complete" },
        services: [{ rows: [{ kind: "egress_bytes", total: 256 }] }],
      },
      unavailable: true,
    });
    expect(glance.state).toBe("complete");
    expect(glance.refreshUnavailable).toBe(true);
    expect(glance.totals).toEqual([{ kind: "egress_bytes", total: 256 }]);
  });

  it("preserves future meter totals", () => {
    const glance = buildUsageGlance({
      summary: {
        coverage: { state: "mystery" },
        services: [{ rows: [{ kind: "future_meter", total: 12.5 }] }],
      },
    });
    expect(glance.state).toBe("unknown");
    expect(glance.totals).toEqual([{ kind: "future_meter", total: 12.5 }]);
  });

  const delayed = (
    language: keyof typeof CATALOGS,
    degradedSources: (string | null)[],
  ) =>
    degradedSourcesNote(
      translator(language),
      buildUsageGlance({ summary: { coverage: { degradedSources } } })
        .degradedSources,
    );

  it("names the delayed sources in the chosen language", () => {
    expect(delayed("en", ["direct", "key_value", " instance ", "direct"])).toBe(
      "Some usage sources are delayed: Compute, Service-Initiated, Key Value bandwidth",
    );
    expect(delayed("zh", ["key_value", "sandbox"])).toBe(
      "部分用量数据源存在延迟：沙箱, Key Value 带宽",
    );
  });

  it("shows sources newer than the app as one generic name", () => {
    for (const language of Object.keys(CATALOGS) as (keyof typeof CATALOGS)[]) {
      const { disk, other } = CATALOGS[language].usageGlance.sources;
      const want = translator(language)("usageGlance.degraded", {
        sources: `${disk}, ${other}`,
      });
      expect(delayed(language, ["future_source", "disk", "", null])).toBe(want);
      // The server's own "other" stands for the rest of a long list.
      expect(
        delayed(language, ["selector={tenant=secret}", "other", "disk"]),
      ).toBe(want);
    }
  });

  it("formats each meter in the unit a person reads", () => {
    for (const [kind, total, want] of [
      ["instance_seconds", 3_600, "1 h"],
      ["cron_instance_seconds", 50, "0.83 min"],
      ["build_seconds", 90, "1.5 min"],
      ["egress_bytes", 1_024, "1 KB"],
      // The run that found the raw numbers (w42-routine/m2/t004).
      ["object_storage_egress_bytes", 138_014_567, "131.6 MB"],
      ["disk_gb_seconds", 380_907, "105.8 GB-h"],
      ["sandbox_memory_gb_seconds", 99_646, "27.7 GB-h"],
      ["agent_model_cost_microusd", 13_647, "$0.01"],
      ["agent_model_cost_microusd", 1_234_567_890, "$1,234.57"],
      ["cron_minimum_microusd", 4_000, "<$0.01"],
      ["cron_minimum_microusd", 0, "$0.00"],
      ["sandbox_compute_seconds", 3_600_000, "1 vCPU-h"],
      ["sandbox_cpu_seconds", 1_800, "0.5 CPU-h"],
      ["agent_model_input_tokens", 12_345, "12,345"],
    ] as const)
      expect(amount(kind, total)).toBe(want);
    expect(
      formatUsageTotal("instance_seconds", 5_400, translator("ru"), "ru"),
    ).toBe("1,5 ч");
    expect(
      formatUsageTotal("egress_bytes", 138_014_567, translator("ru"), "ru"),
    ).toBe("131,6 МБ");
  });

  it("shows a newer server's meter without its id or its base unit", () => {
    for (const language of Object.keys(CATALOGS) as (keyof typeof CATALOGS)[]) {
      const label = usageMeterLabel(translator(language), "future_gb_seconds");
      expect(label).toBe(CATALOGS[language].usageGlance.otherMeter);
    }
    expect(amount("future_gb_seconds", 7_200)).toBe("2 GB-h");
    expect(amount("future_seconds", 7_200)).toBe("2 h");
    expect(amount("future_bytes", 2_048)).toBe("2 KB");
    expect(amount("future_microusd", 2_000_000)).toBe("$2.00");
  });

  it("gives no two meters, and no two sources, the same name", () => {
    for (const catalog of [en.usageGlance.meters, en.usageGlance.sources]) {
      const names = Object.values(catalog);
      expect(new Set(names).size).toBe(names.length);
    }
  });

  it("reads the billed storage capacity beside the used reading (w4/m713)", () => {
    // A Postgres's provisioned capacity is the billed storage line from the
    // switch; its used bytes stay a $0 reading. Both arrive in GB-seconds and
    // both read in GB-h, adjacent in meter order.
    expect(amount("storage_capacity_gb_seconds", 36_000)).toBe("10 GB-h");
    expect(
      aggregateTotals([
        {
          rows: [
            { kind: "storage_capacity_gb_seconds", total: 36_000 },
            { kind: "storage_gb_seconds", total: 7_200 },
          ],
        },
      ]).map((row) => row.kind),
    ).toEqual(["storage_gb_seconds", "storage_capacity_gb_seconds"]);
  });
});
