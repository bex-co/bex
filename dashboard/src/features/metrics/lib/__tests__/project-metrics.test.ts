import { describe, expect, it } from "vitest";
import { seriesHue } from "@/features/metrics/components/chart-layout";
import type { ChartSeries } from "@/features/metrics/types";
import {
  DEFAULT_PROJECT_METRICS_CHOICES,
  choicesDocument,
  projectChartLines,
  projectMetricsRefusal,
  projectMetricsResolutions,
  projectMetricsSections,
  projectResourceNames,
  projectSeriesKey,
  projectSeriesName,
  sectionResourceTypes,
  viewChoices,
  type ProjectResource,
  type ProjectResourceType,
} from "../project-metrics";
import { makeCustomRange, parseRangePreset, type CustomRange } from "../range";

// A project's Service Metrics page (w2/m853), as Render's ProjectMetrics and
// project-metrics-config chunks draw it: the sections a project shows, what
// each reads, a series' name and the steps a window reads at.

const resource = (
  id: string,
  name: string,
  type: string,
  environmentId: string | null = "evm-prod",
  region: string | null = "oregon",
): ProjectResource => ({ id, name, type, environmentId, region });

const series = (labels: Record<string, string>): ChartSeries => ({
  unit: "cpu",
  labels,
  points: [{ timestamp: "2026-12-08T10:00:00Z", value: 1 }],
});

describe("projectMetricsSections", () => {
  it.each([
    [
      "every kind",
      ["web_service", "cron_job", "postgres", "key_value"],
      ["application", "network", "postgres", "redis"],
    ],
    ["a cron job", ["cron_job"], ["application"]],
    ["a static site", ["static_site"], ["network"]],
    ["a background worker", ["background_worker"], ["application", "network"]],
    ["a private service", ["private_service"], ["application", "network"]],
    ["a Postgres", ["postgres"], ["postgres"]],
    ["a Key Value", ["key_value"], ["redis"]],
    ["nothing", [], []],
  ])("shows %s Render's sections for it", (_, types, sections) => {
    const resources = types.map((type, i) => resource(`r-${i}`, type, type));
    expect(projectMetricsSections(resources, "oregon")).toEqual(sections);
  });

  it("counts only what is in the picked region, a static site in every one", () => {
    const resources = [
      resource("dpg-eu", "db", "postgres", "evm-prod", "frankfurt"),
      resource("srv-docs", "docs", "static_site", "evm-prod", "frankfurt"),
      resource("srv-api", "api", "web_service", "evm-prod", "frankfurt"),
    ];
    expect(projectMetricsSections(resources, "oregon")).toEqual(["network"]);
    expect(projectMetricsSections(resources, "frankfurt")).toEqual([
      "application",
      "network",
      "postgres",
    ]);
    // No region named: every resource counts.
    expect(projectMetricsSections(resources, undefined)).toEqual([
      "application",
      "network",
      "postgres",
    ]);
  });
});

describe("viewChoices", () => {
  const doc = (operator: string, values: unknown[]) => ({
    version: 1,
    filters: [
      { field: "ENVIRONMENT", operator: "IS", values: ["evm-prod"] },
      { field: "RESOURCE_TYPE", operator, values },
    ],
  });

  it("opens a view that sets nothing on the page's defaults", () => {
    expect(viewChoices({ version: 1, filters: [] })).toEqual(
      DEFAULT_PROJECT_METRICS_CHOICES,
    );
    expect(viewChoices({})).toEqual(DEFAULT_PROJECT_METRICS_CHOICES);
    expect(DEFAULT_PROJECT_METRICS_CHOICES).toMatchObject({
      environmentId: undefined,
      resourceTypes: [],
      aggregation: "NONE",
      requestGroupBy: "RESOURCE",
    });
    expect(DEFAULT_PROJECT_METRICS_CHOICES.range.id).toBe("12h");
  });

  it("opens a view on its stored range, environment, types and display choices", () => {
    const choices = viewChoices({
      ...doc("IS", ["postgres"]),
      timeRange: { relative: "7d" },
      display: {
        aggregationMethod: "MAX",
        requestGroupBy: "STATUS_CODE",
        rootTasksOnly: true,
      },
    });
    expect(choices).toEqual({
      range: parseRangePreset("7d"),
      environmentId: "evm-prod",
      resourceTypes: ["postgres"],
      aggregation: "MAX",
      requestGroupBy: "STATUS_CODE",
    });
  });

  it("reads Render's spelling and bex's alike", () => {
    expect(viewChoices(doc("IS", ["redis", "SERVICE"])).resourceTypes).toEqual([
      "server",
      "redis",
    ]);
    expect(
      viewChoices(doc("IS", ["CRON_JOB", "KEY_VALUE"])).resourceTypes,
    ).toEqual(["cron_job", "redis"]);
  });

  it("keeps the others under is not, and reads every type, or none known, as All", () => {
    expect(
      viewChoices(doc("IS_NOT", ["POSTGRES", "redis"])).resourceTypes,
    ).toEqual(["server", "cron_job"]);
    expect(viewChoices(doc("IS", ["WORKFLOW", 3])).resourceTypes).toEqual([]);
    expect(
      viewChoices(doc("IS", ["server", "cron_job", "postgres", "redis"]))
        .resourceTypes,
    ).toEqual([]);
  });

  it("opens on the defaults for what the page cannot show", () => {
    const choices = viewChoices({
      version: 1,
      filters: [
        { field: "ENVIRONMENT", operator: "IS_NOT", values: ["evm-prod"] },
      ],
      timeRange: { relative: "90d" },
      // Render's enum, but not one of the Aggregation control's four; and
      // the group-by the page no longer offers.
      display: { aggregationMethod: "QUANTILE", requestGroupBy: "NONE" },
    });
    expect(choices).toEqual(DEFAULT_PROJECT_METRICS_CHOICES);
  });

  it("reads a range bex stored before w3/083 as a TIME_RANGE row", () => {
    expect(
      viewChoices({
        version: 1,
        filters: [{ field: "TIME_RANGE", operator: "IS", values: ["4h"] }],
      }).range.id,
    ).toBe("4h");
  });
});

describe("choicesDocument", () => {
  it("is the document Render's page sends: its range, environment and types, display at the defaults", () => {
    const choices = {
      ...DEFAULT_PROJECT_METRICS_CHOICES,
      range: parseRangePreset("24h")!,
      resourceTypes: ["server", "postgres"] as ProjectResourceType[],
      aggregation: "MAX" as const,
      requestGroupBy: "STATUS_CODE" as const,
    };
    expect(choicesDocument({ ...choices, environmentId: "evm-prod" })).toEqual({
      version: 1,
      timeRange: { relative: "24h" },
      filters: [
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-prod"] },
        {
          field: "RESOURCE_TYPE",
          operator: "IS",
          values: ["server", "postgres"],
        },
      ],
      display: { aggregationMethod: "NONE", requestGroupBy: "RESOURCE" },
    });
  });

  it("names no filter it does not set, and no document on a custom range", () => {
    expect(choicesDocument(DEFAULT_PROJECT_METRICS_CHOICES)?.filters).toEqual(
      [],
    );
    const custom = makeCustomRange(
      "2026-12-01T00:00:00.000Z",
      "2026-12-02T00:00:00.000Z",
    ) as CustomRange;
    expect(
      choicesDocument({
        ...DEFAULT_PROJECT_METRICS_CHOICES,
        range: custom,
        environmentId: "evm-prod",
      }),
    ).toBeUndefined();
  });
});

describe("sectionResourceTypes", () => {
  const shown = ["application", "network"] as const;

  it("reads a shown section's own types, all of them while none is picked", () => {
    expect(sectionResourceTypes("application", shown, [])).toEqual([
      "server",
      "cron_job",
    ]);
    expect(sectionResourceTypes("application", shown, ["cron_job"])).toEqual([
      "cron_job",
    ]);
  });

  it("reads nothing for a section the project does not show or none picked of", () => {
    expect(sectionResourceTypes("postgres", shown, [])).toEqual([]);
    expect(
      sectionResourceTypes("postgres", shown, ["server", "postgres"]),
    ).toEqual([]);
    expect(sectionResourceTypes("network", shown, ["cron_job"])).toEqual([]);
  });
});

describe("projectMetricsRefusal", () => {
  it("names the first of Render's refusals among the charts, and nothing else", () => {
    expect(
      projectMetricsRefusal(
        [undefined, "BAD_REQUEST", "too_many_resources"],
        "oregon",
        false,
      ),
    ).toBe("too_many_resources");
    expect(projectMetricsRefusal(["unsupported_region"], "oregon", false)).toBe(
      "unsupported_region",
    );
    expect(
      projectMetricsRefusal(
        [undefined, "PLAN_FEATURE_REQUIRED"],
        "oregon",
        false,
      ),
    ).toBeUndefined();
  });

  it("reads multiple_regions as Render does: the region picked, else whether the regions loaded", () => {
    expect(projectMetricsRefusal(["multiple_regions"], "oregon", false)).toBe(
      "unsupported_region",
    );
    expect(projectMetricsRefusal(["multiple_regions"], undefined, true)).toBe(
      "regions_unavailable",
    );
    expect(projectMetricsRefusal(["multiple_regions"], undefined, false)).toBe(
      "multiple_regions",
    );
  });
});

describe("projectResourceNames", () => {
  const env = (id: string) =>
    ({ "evm-prod": "Production", "evm-staging": "Staging" })[id] ?? "";
  const kind = (type: string) =>
    ({ web_service: "Web Service", postgres: "Postgres" })[type] ?? type;

  it("names a resource whose name is its own by that name alone", () => {
    const names = projectResourceNames(
      [resource("srv-api", "api", "web_service")],
      env,
      kind,
    );
    expect(names.get("srv-api")).toBe("api");
  });

  it("adds the environment when another environment has the name", () => {
    const names = projectResourceNames(
      [
        resource("srv-a", "api", "web_service", "evm-prod"),
        resource("srv-b", "api", "web_service", "evm-staging"),
      ],
      env,
      kind,
    );
    expect(names.get("srv-a")).toBe("api (Production)");
    expect(names.get("srv-b")).toBe("api (Staging)");
  });

  it("adds the kind when another resource in the environment has the name", () => {
    const names = projectResourceNames(
      [
        resource("srv-a", "api", "web_service"),
        resource("dpg-a", "api", "postgres"),
      ],
      env,
      kind,
    );
    expect(names.get("srv-a")).toBe("api (Web Service)");
    expect(names.get("dpg-a")).toBe("api (Postgres)");
  });

  it("adds both when both are shared", () => {
    const names = projectResourceNames(
      [
        resource("srv-a", "api", "web_service", "evm-prod"),
        resource("dpg-a", "api", "postgres", "evm-prod"),
        resource("srv-b", "api", "web_service", "evm-staging"),
      ],
      env,
      kind,
    );
    expect(names.get("srv-a")).toBe("api (Production, Web Service)");
    expect(names.get("dpg-a")).toBe("api (Production, Postgres)");
    expect(names.get("srv-b")).toBe("api (Staging)");
  });
});

describe("projectSeriesName", () => {
  const names = new Map([["srv-web", "web"]]);

  it("names a resource's series by its name, an instance's after a dot", () => {
    expect(projectSeriesName(series({ RESOURCE: "srv-web" }), 0, names)).toBe(
      "web",
    );
    expect(
      projectSeriesName(
        series({ RESOURCE: "srv-web", INSTANCE: "srv-web-a1b2c" }),
        0,
        names,
      ),
    ).toBe("web · a1b2c");
  });

  it("keeps Render's key for a resource it cannot name", () => {
    expect(projectSeriesName(series({ RESOURCE: "srv-x" }), 0, names)).toBe(
      "srv-x",
    );
    expect(
      projectSeriesName(
        series({ RESOURCE: "srv-x", INSTANCE: "srv-x-a1b2c" }),
        0,
        names,
      ),
    ).toBe("srv-x-a1b2c");
  });

  it("names a status code as it is, and a series with no resource by its instance or place", () => {
    expect(projectSeriesName(series({ STATUS_CODE: "503" }), 0, names)).toBe(
      "503",
    );
    expect(projectSeriesName(series({ INSTANCE: "i-1" }), 2, names)).toBe(
      "i-1",
    );
    expect(projectSeriesName(series({}), 2, names)).toBe("series-2");
  });
});

describe("projectSeriesKey", () => {
  it("keys a series as Render's page does: its resource, an instance's segment after it", () => {
    expect(projectSeriesKey(series({ RESOURCE: "srv-web" }), 0)).toBe(
      "srv-web",
    );
    expect(
      projectSeriesKey(
        series({ RESOURCE: "srv-web", INSTANCE: "srv-web-a1b2c" }),
        0,
      ),
    ).toBe("srv-web-a1b2c");
    expect(projectSeriesKey(series({ INSTANCE: "i-1" }), 2)).toBe("i-1");
    expect(projectSeriesKey(series({}), 2)).toBe("series-2");
    expect(
      projectSeriesKey(series({ RESOURCE: "srv-web", STATUS_CODE: "503" }), 0),
    ).toBe("503");
  });
});

describe("projectChartLines", () => {
  const names = new Map([
    ["srv-web", "web"],
    ["srv-api", "api"],
  ]);

  it("draws every series under its name, in the hue its key picks", () => {
    const lines = projectChartLines(
      [series({ RESOURCE: "srv-web" }), series({ RESOURCE: "srv-api" })],
      names,
    );
    expect(lines.map((l) => [l.label, l.color])).toEqual([
      ["web", seriesHue("srv-web")],
      ["api", seriesHue("srv-api")],
    ]);
  });

  // w2/089: a hue by place would hand api web's hue on a chart web is
  // missing from.
  it("keeps a resource's hue wherever it sits on a chart", () => {
    const [, api] = projectChartLines(
      [series({ RESOURCE: "srv-web" }), series({ RESOURCE: "srv-api" })],
      names,
    );
    const [apiAlone] = projectChartLines(
      [series({ RESOURCE: "srv-api" })],
      names,
    );
    expect(apiAlone.color).toBe(api.color);
  });
});

describe("projectMetricsResolutions", () => {
  const hours = (n: number) => n * 3600;

  it.each([
    [hours(0.5), 30, 240],
    [hours(12), 30, 240],
    [hours(12) + 1, 60, 1800],
    [hours(48), 60, 1800],
    [hours(48) + 1, 600, 86400],
    [hours(7 * 24), 600, 86400],
    [hours(14 * 24), 3600, 86400],
  ])(
    "reads %i seconds at %i s (app) and %i s (requests)",
    (span, app, request) => {
      expect(projectMetricsResolutions(span)).toEqual({ app, request });
    },
  );
});
