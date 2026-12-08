import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { ProjectMetricsView } from "../project-metrics-view";
import {
  useProjectChart,
  type ProjectChartInput,
} from "@/features/metrics/hooks/use-project-metrics";
import {
  useProjectMetricsResources,
  type UseProjectMetricsResourcesResult,
} from "@/features/metrics/hooks/use-project-metrics-resources";
import type { UseMetricsResult } from "@/features/metrics/hooks/use-metrics";
import { parseRangePreset } from "@/features/metrics/lib/range";
import type {
  ProjectMetricsScope,
  ProjectResource,
  ProjectResourceType,
} from "@/features/metrics/lib/project-metrics";
import type { ChartSeries } from "@/features/metrics/types";

// A project's Service Metrics page (w2/m853), drawn as Render's: its four
// sections, each shown for a resource of its kind in the region and read
// through `metrics(query:)` as Render's page reads it, with Render's series
// names, Total Requests' Group by and the Response Times plan gate.

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
});

vi.mock("@/features/metrics/hooks/use-project-metrics", () => ({
  useProjectChart: vi.fn(),
}));
vi.mock("@/features/metrics/hooks/use-project-metrics-resources", () => ({
  useProjectMetricsResources: vi.fn(),
}));
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: () => undefined,
}));
const workspace = vi.hoisted(() => ({ plan: "pro" }));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({ currentWorkspace: { id: "tea-1", ...workspace } }),
}));

const mockUseProjectChart = vi.mocked(useProjectChart);
const mockResources = vi.mocked(useProjectMetricsResources);

const SCOPE: ProjectMetricsScope = {
  project: "prj-1",
  filterDocument: { filters: [], version: 1 },
  region: "oregon",
};

const resource = (
  id: string,
  name: string,
  type: string,
  over: Partial<ProjectResource> = {},
): ProjectResource => ({
  id,
  name,
  type,
  environmentId: "evm-prod",
  region: "oregon",
  ...over,
});

const WEB = resource("srv-web", "web", "web_service");
const CRON = resource("crn-nightly", "nightly", "cron_job");
const PG = resource("dpg-main", "main-db", "postgres");
const KV = resource("red-cache", "cache", "key_value");
const SITE = resource("srv-docs", "docs", "static_site");

function project(
  resources: ProjectResource[],
  over: Partial<UseProjectMetricsResourcesResult> = {},
): UseProjectMetricsResourcesResult {
  return {
    resources,
    environmentNames: new Map([
      ["evm-prod", "Production"],
      ["evm-staging", "Staging"],
    ]),
    loading: false,
    failed: false,
    ...over,
  };
}

function result(over: Partial<UseMetricsResult> = {}): UseMetricsResult {
  return {
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
    ...over,
  };
}

const line = (labels: Record<string, string>): ChartSeries => ({
  unit: "cpu",
  labels,
  points: [
    { timestamp: "2026-12-08T10:00:00Z", value: 0.1 },
    { timestamp: "2026-12-08T10:01:00Z", value: 0.2 },
  ],
});

/** A read the page made: what it asked for and whether it was sent. */
interface Read {
  types: readonly ProjectResourceType[];
  input: ProjectChartInput;
  skip: boolean;
}

/** Each chart's newest read, in the order the page makes them. */
function reads(): Read[] {
  const calls = mockUseProjectChart.mock.calls;
  const perRender = 13;
  return calls.slice(-perRender).map(([, types, input, , opts]) => ({
    types,
    input,
    skip: (opts?.skip ?? false) || types.length === 0,
  }));
}

const sent = () => reads().filter((r) => !r.skip);

let answer: (
  types: readonly ProjectResourceType[],
  name: string,
) => UseMetricsResult | undefined;
beforeEach(() => {
  workspace.plan = "pro";
  mockUseProjectChart.mockReset();
  mockResources.mockReset();
  mockResources.mockReturnValue(project([WEB, CRON, PG, KV]));
  answer = () => undefined;
  mockUseProjectChart.mockImplementation(
    (_scope, types, input) => answer(types, input.name) ?? result(),
  );
});

function renderView(scope: ProjectMetricsScope = SCOPE, range = "12h") {
  return render(
    <ProjectMetricsView
      scope={scope}
      range={parseRangePreset(range)!}
      onRangeChange={() => {}}
    />,
  );
}

const sectionTitles = () =>
  screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);

/** The chart titles under one section heading, in order. */
function chartTitles(section: string): string[] {
  const card = screen
    .getByRole("heading", { name: section })
    .closest('[data-slot="card"]') as HTMLElement;
  return [...card.querySelectorAll(".text-sm.font-medium")].map(
    (el) => el.textContent ?? "",
  );
}

describe("ProjectMetricsView", () => {
  it("draws Render's four sections and 13 charts in order for a project with every kind", () => {
    renderView();
    expect(sectionTitles()).toEqual([
      "Application Metrics",
      "Network Metrics",
      "Postgres Metrics",
      "Key Value Metrics",
    ]);
    expect(chartTitles("Application Metrics")).toEqual([
      "Memory",
      "CPU",
      "Disk Usage",
    ]);
    expect(chartTitles("Network Metrics")).toEqual([
      "Total Requests",
      "Response Times",
      "Outbound Bandwidth",
    ]);
    expect(chartTitles("Postgres Metrics")).toEqual([
      "Active Connections",
      "Memory",
      "CPU",
      "Disk Usage",
    ]);
    expect(chartTitles("Key Value Metrics")).toEqual([
      "Active Connections",
      "Memory",
      "CPU",
    ]);
    expect(screen.queryByText("Total Instances")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Percentile" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("p90")).toBeInTheDocument();
  });

  it("reads each chart as Render's page does, datastores only in their own sections", () => {
    renderView();
    const app = { aggregationMethod: "NONE", resolution: 30 };
    expect(sent().map((r) => [r.input, r.types])).toEqual([
      [{ name: "MEMORY", ...app }, ["server", "cron_job"]],
      [{ name: "CPU", ...app }, ["server", "cron_job"]],
      [{ name: "DISK_USAGE", ...app }, ["server", "cron_job"]],
      [
        {
          name: "HTTP_REQUESTS",
          aggregationMethod: "SUM",
          aggregateBy: ["RESOURCE"],
          resolution: 240,
        },
        ["server"],
      ],
      [
        {
          name: "HTTP_LATENCY",
          aggregationMethod: "QUANTILE",
          aggregateBy: ["RESOURCE"],
          quantile: 0.9,
          resolution: 240,
        },
        ["server"],
      ],
      [{ name: "BANDWIDTH", ...app }, ["server"]],
      [{ name: "ACTIVE_CONNECTIONS", ...app }, ["postgres"]],
      [{ name: "MEMORY", ...app }, ["postgres"]],
      [{ name: "CPU", ...app }, ["postgres"]],
      [{ name: "DISK_USAGE", ...app }, ["postgres"]],
      [{ name: "ACTIVE_CONNECTIONS", ...app }, ["redis"]],
      [{ name: "MEMORY", ...app }, ["redis"]],
      [{ name: "CPU", ...app }, ["redis"]],
    ]);
    // Every chart reads the view's own scope.
    for (const [scope] of mockUseProjectChart.mock.calls) {
      expect(scope).toBe(SCOPE);
    }
  });

  it("reads a week at Render's coarser steps", () => {
    renderView(SCOPE, "7d");
    const steps = sent().map((r) => [r.input.name, r.input.resolution]);
    expect(steps).toContainEqual(["MEMORY", 600]);
    expect(steps).toContainEqual(["HTTP_REQUESTS", 86400]);
  });

  it("shows Application Metrics alone for a project with only a cron job", () => {
    mockResources.mockReturnValue(project([CRON]));
    renderView();
    expect(sectionTitles()).toEqual(["Application Metrics"]);
    expect(new Set(sent().map((r) => r.types.join()))).toEqual(
      new Set(["server,cron_job"]),
    );
  });

  it("shows Network Metrics alone for a project with only a static site, in any region", () => {
    mockResources.mockReturnValue(project([{ ...SITE, region: "frankfurt" }]));
    renderView();
    expect(sectionTitles()).toEqual(["Network Metrics"]);
  });

  it("leaves out a section whose only resource is in another region", () => {
    mockResources.mockReturnValue(
      project([WEB, { ...PG, region: "frankfurt" }]),
    );
    renderView();
    expect(sectionTitles()).toEqual(["Application Metrics", "Network Metrics"]);
    expect(sent().some((r) => r.types.includes("postgres"))).toBe(false);
  });

  it("reads only the sections the view's Resource Type keeps, in bex's spelling or Render's", () => {
    renderView({
      ...SCOPE,
      filterDocument: {
        version: 1,
        filters: [
          { field: "RESOURCE_TYPE", operator: "IS", values: ["POSTGRES"] },
        ],
      },
    });
    expect(sectionTitles()).toEqual(["Postgres Metrics"]);
    expect(new Set(sent().map((r) => r.types.join()))).toEqual(
      new Set(["postgres"]),
    );
  });

  it("names series as Render's page does: environment on a shared name, instance after a dot", () => {
    const API_PROD = resource("srv-api1", "api", "web_service");
    const API_STAGING = resource("srv-api2", "api", "web_service", {
      environmentId: "evm-staging",
    });
    mockResources.mockReturnValue(project([API_PROD, API_STAGING]));
    answer = (_types, name) =>
      name === "CPU"
        ? result({
            series: [
              line({ RESOURCE: "srv-api1", INSTANCE: "srv-api1-abcde" }),
              line({ RESOURCE: "srv-api2", INSTANCE: "srv-api2-fghij" }),
            ],
          })
        : undefined;
    renderView();
    // CPU's legend names both lines; no other chart has any.
    expect(screen.getByText("api (Production) · abcde")).toBeVisible();
    expect(screen.getByText("api (Staging) · fghij")).toBeVisible();
  });

  it("groups Total Requests by Resource or Status code, Render's two", async () => {
    const user = userEvent.setup();
    renderView();
    await user.click(screen.getByRole("combobox", { name: "Group by" }));
    expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual([
      "Resource",
      "Status code",
    ]);
    await user.click(screen.getByRole("option", { name: "Status code" }));
    const requests = sent().find((r) => r.input.name === "HTTP_REQUESTS")!;
    expect(requests.input.aggregateBy).toEqual(["STATUS_CODE"]);
  });

  it("shows Hobby the Response Times upgrade prompt without reading response times", () => {
    workspace.plan = "hobby";
    renderView();
    expect(
      screen.getByText(
        "Response latency metrics require the Pro plan or higher. This workspace is on Hobby.",
      ),
    ).toBeInTheDocument();
    const latency = reads().find((r) => r.input.name === "HTTP_LATENCY")!;
    expect(latency.skip).toBe(true);
    expect(sent().find((r) => r.input.name === "HTTP_REQUESTS")).toBeDefined();
  });

  it("says a section is past the resources one query reads, with both counts, instead of any chart", () => {
    const tooMany = new CombinedGraphQLErrors({
      errors: [
        {
          message: "bad request: query covers 51 resources",
          extensions: {
            code: "too_many_resources",
            resources: 51,
            maxResources: 50,
          },
        },
      ],
    } as never);
    answer = (_types, name) =>
      name === "CPU" ? result({ error: tooMany }) : undefined;
    renderView();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "It holds 51 resources, and a view charts at most 50.",
    );
    expect(screen.queryByText("Application Metrics")).not.toBeInTheDocument();
  });

  it("says a project with nothing in the region has nothing to chart, and reads nothing", () => {
    mockResources.mockReturnValue(project([]));
    renderView();
    expect(
      screen.getByText("Nothing to chart in this view yet"),
    ).toBeInTheDocument();
    expect(sent()).toEqual([]);
  });

  it("reads nothing until it knows the project's resources", () => {
    // The service list answered; the datastore lists have not.
    mockResources.mockReturnValue(project([WEB], { loading: true }));
    renderView();
    expect(screen.getByRole("status", { name: /loading/i })).toBeVisible();
    expect(sent()).toEqual([]);
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
  });

  it("draws Application and Network, as Render's page does, when the project's resources cannot be read", () => {
    mockResources.mockReturnValue(project([], { failed: true }));
    renderView();
    expect(sectionTitles()).toEqual(["Application Metrics", "Network Metrics"]);
  });
});
