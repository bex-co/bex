import { describe, expect, it } from "vitest";
import { RESOURCE_STROKE_COLORS } from "@/features/logs/lib/resource-labels";
import type { ChartSeries } from "@/features/metrics/types";
import {
  projectChartLines,
  projectMetricsResolutions,
  projectMetricsSections,
  projectResourceNames,
  projectSeriesName,
  sectionResourceTypes,
  viewResourceTypes,
  type ProjectResource,
} from "../project-metrics";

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

describe("viewResourceTypes", () => {
  const doc = (operator: string, values: unknown[]) => ({
    version: 1,
    filters: [
      { field: "ENVIRONMENT", operator: "IS", values: ["evm-prod"] },
      { field: "RESOURCE_TYPE", operator, values },
    ],
  });

  it("keeps every type without a Resource Type filter", () => {
    expect(viewResourceTypes({ version: 1, filters: [] })).toEqual([
      "server",
      "cron_job",
      "postgres",
      "redis",
    ]);
    expect(viewResourceTypes({})).toHaveLength(4);
  });

  it("reads Render's spelling and bex's alike", () => {
    expect(viewResourceTypes(doc("IS", ["redis", "SERVICE"]))).toEqual([
      "server",
      "redis",
    ]);
    expect(viewResourceTypes(doc("IS", ["CRON_JOB", "KEY_VALUE"]))).toEqual([
      "cron_job",
      "redis",
    ]);
  });

  it("keeps the others under is not, and none for values it does not know", () => {
    expect(viewResourceTypes(doc("IS_NOT", ["POSTGRES", "redis"]))).toEqual([
      "server",
      "cron_job",
    ]);
    expect(viewResourceTypes(doc("IS", ["WORKFLOW", 3]))).toEqual([]);
  });
});

describe("sectionResourceTypes", () => {
  const shown = ["application", "network"] as const;

  it("reads a shown section's own types the view keeps", () => {
    expect(
      sectionResourceTypes("application", shown, ["server", "cron_job"]),
    ).toEqual(["server", "cron_job"]);
    expect(sectionResourceTypes("application", shown, ["cron_job"])).toEqual([
      "cron_job",
    ]);
  });

  it("reads nothing for a section the project does not show or the view keeps none of", () => {
    expect(
      sectionResourceTypes("postgres", shown, ["server", "postgres"]),
    ).toEqual([]);
    expect(sectionResourceTypes("network", shown, ["cron_job"])).toEqual([]);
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

describe("projectChartLines", () => {
  it("draws every series in its own hue under its name", () => {
    const lines = projectChartLines(
      [series({ RESOURCE: "srv-web" }), series({ RESOURCE: "srv-api" })],
      new Map([
        ["srv-web", "web"],
        ["srv-api", "api"],
      ]),
    );
    expect(lines.map((l) => [l.label, l.color])).toEqual([
      ["web", RESOURCE_STROKE_COLORS[0]],
      ["api", RESOURCE_STROKE_COLORS[1]],
    ]);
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
