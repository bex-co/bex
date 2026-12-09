import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { ProjectMetricsView } from "../project-metrics-view";
import { seriesHue } from "../chart-layout";
import {
  useProjectChart,
  type ProjectChartInput,
  type ProjectChartResult,
  type ProjectChartScope,
} from "@/features/metrics/hooks/use-project-metrics";
import {
  useProjectMetricsResources,
  type UseProjectMetricsResourcesResult,
} from "@/features/metrics/hooks/use-project-metrics-resources";
import type {
  ProjectMetricsScope,
  ProjectResource,
  ProjectResourceType,
} from "@/features/metrics/lib/project-metrics";
import type { ChartSeries } from "@/features/metrics/types";

// A project's Service Metrics page (w2/m853, w2/m854), drawn as Render's: its
// toolbar (range, Environment, Resource type, Region), its four sections,
// each shown for a resource of its kind in the region and read through
// `metrics(query:)` as Render's page reads it, with Render's series names,
// Application Metrics' Aggregation, Total Requests' Group by, the Response
// Times plan gate, and Render's empty states and refusals.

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
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    params,
    children,
    ...props
  }: {
    to: string;
    params: Record<string, string>;
    children: ReactNode;
  }) => (
    <a
      {...props}
      href={to.replace(/\$(\w+)/g, (_, key: string) => params[key])}
    >
      {children}
    </a>
  ),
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

/** A chart's read: answered unless it is still loading. */
function result(over: Partial<ProjectChartResult> = {}): ProjectChartResult {
  return {
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
    answered: !over.loading,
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
  scope: ProjectChartScope;
  types: readonly ProjectResourceType[];
  input: ProjectChartInput;
  skip: boolean;
}

/** Each chart's newest read, in the order the page makes them. */
function reads(): Read[] {
  const calls = mockUseProjectChart.mock.calls;
  const perRender = 13;
  return calls.slice(-perRender).map(([scope, input, , opts]) => ({
    scope,
    types: scope.resourceTypes,
    input,
    skip: (opts?.skip ?? false) || scope.resourceTypes.length === 0,
  }));
}

const sent = () => reads().filter((r) => !r.skip);
const sentFor = (name: string) => sent().filter((r) => r.input.name === name);

/** A chart that drew a line: the page shows its sections. */
const charted = () => result({ series: [line({ RESOURCE: "srv-web" })] });

let answer: (
  types: readonly ProjectResourceType[],
  name: string,
) => ProjectChartResult | undefined;
beforeEach(() => {
  workspace.plan = "pro";
  mockUseProjectChart.mockReset();
  mockResources.mockReset();
  mockResources.mockReturnValue(project([WEB, CRON, PG, KV]));
  answer = () => undefined;
  mockUseProjectChart.mockImplementation(
    (scope, input) => answer(scope.resourceTypes, input.name) ?? charted(),
  );
});

function renderView(
  scope: ProjectMetricsScope = SCOPE,
  props: { regionsFailed?: boolean } = {},
) {
  return render(<ProjectMetricsView scope={scope} {...props} />);
}

/** A view whose document stores `over` beside no filters. */
const stored = (over: Record<string, unknown>): ProjectMetricsScope => ({
  ...SCOPE,
  filterDocument: { version: 1, filters: [], ...over },
});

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

/** One chart under a section heading: its title, header and body. */
function chart(section: string, title: string): HTMLElement {
  const card = screen
    .getByRole("heading", { name: section })
    .closest('[data-slot="card"]') as HTMLElement;
  const heading = [...card.querySelectorAll(".text-sm.font-medium")].find(
    (el) => el.textContent === title,
  );
  return heading!.parentElement!.parentElement!;
}

/** The stroke of each line a chart draws, in order. */
const strokes = (frame: HTMLElement) =>
  [...frame.querySelectorAll("path[stroke]")]
    .map((path) => path.getAttribute("stroke"))
    .filter((stroke) => stroke !== "none");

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
    // Every chart reads the project and region, and sends the document the
    // page's controls make, as Render's page does.
    for (const { scope } of sent()) {
      expect(scope).toMatchObject({
        project: "prj-1",
        region: "oregon",
        environmentId: undefined,
        filterDocument: {
          version: 1,
          timeRange: { relative: "12h" },
          filters: [],
          display: { aggregationMethod: "NONE", requestGroupBy: "RESOURCE" },
        },
      });
    }
  });

  it("reads a week at Render's coarser steps", () => {
    renderView(stored({ timeRange: { relative: "7d" } }));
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

  it("names series as Render's page does, in the tooltip and no legend: environment on a shared name, instance after a dot", () => {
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
    // w2/089: Render's line charts draw no legend.
    expect(screen.queryByText("api (Production) · abcde")).toBeNull();
    const cpu = within(chart("Application Metrics", "CPU")).getByRole("img");
    fireEvent.keyDown(cpu, { key: "ArrowRight" });
    expect(screen.getByText("api (Production) · abcde")).toBeVisible();
    expect(screen.getByText("api (Staging) · fghij")).toBeVisible();
  });

  // w2/089: a hue by place gave api web's hue on a chart web was missing from.
  it("draws a resource in one hue on every chart, the one its id picks", () => {
    const API = resource("srv-api", "api", "web_service");
    mockResources.mockReturnValue(project([WEB, API]));
    answer = (types, name) =>
      !types.includes("server")
        ? undefined
        : name === "MEMORY"
          ? result({
              series: [
                line({ RESOURCE: "srv-web" }),
                line({ RESOURCE: "srv-api" }),
              ],
            })
          : name === "CPU"
            ? result({ series: [line({ RESOURCE: "srv-api" })] })
            : undefined;
    renderView();
    const [memoryWeb, memoryApi] = strokes(
      chart("Application Metrics", "Memory"),
    );
    expect(memoryWeb).toBe(seriesHue("srv-web"));
    expect(memoryApi).toBe(seriesHue("srv-api"));
    expect(strokes(chart("Application Metrics", "CPU"))).toEqual([memoryApi]);
  });

  it("keeps a legend under Total Requests' stacked bars, as Render's bar chart has", () => {
    const API = resource("srv-api", "api", "web_service");
    mockResources.mockReturnValue(project([WEB, API]));
    answer = (_types, name) =>
      name === "HTTP_REQUESTS"
        ? result({
            series: [
              line({ RESOURCE: "srv-web" }),
              line({ RESOURCE: "srv-api" }),
            ],
          })
        : undefined;
    renderView();
    const requests = within(chart("Network Metrics", "Total Requests"));
    expect(requests.getByText("web")).toBeVisible();
    expect(requests.getByText("api")).toBeVisible();
  });

  // w2/100: Render's bar chart draws its legend for a single series too.
  it("legends Total Requests' bars when one resource served them, and still draws no legend under a line chart", () => {
    // Every chart answers web's series alone.
    renderView();
    const requests = within(chart("Network Metrics", "Total Requests"));
    expect(requests.getByText("web")).toBeVisible();
    expect(
      within(chart("Application Metrics", "CPU")).queryByText("web"),
    ).toBeNull();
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

  it("says in Render's words that the project is past the resources one read covers, instead of any chart", () => {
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
    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(
      "Metrics aren't available for this project",
    );
    expect(alert).toHaveTextContent(
      "This project has too many resources for metrics to cover in one view yet.",
    );
    expect(
      within(alert).getByRole("link", { name: "Back to project" }),
    ).toHaveAttribute("href", "/project/prj-1");
    expect(screen.queryByText("Application Metrics")).not.toBeInTheDocument();
  });

  it("says a project with nothing in the region has nothing to chart, with no toolbar, and reads nothing", () => {
    mockResources.mockReturnValue(project([]));
    renderView();
    expect(screen.getByText("Nothing to chart yet")).toBeInTheDocument();
    expect(
      screen.getByText(
        "This project doesn't have any services, cron jobs, or data stores yet. Metrics will appear here once you add one.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Back to project" }),
    ).toHaveAttribute("href", "/project/prj-1");
    expect(
      screen.queryByRole("button", { name: /Resource type/ }),
    ).not.toBeInTheDocument();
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

// w2/m854: Render's toolbar, Aggregation, a view's stored choices, and its
// empty states and refusals.
describe("ProjectMetricsView's choices", () => {
  const refused = (code: string) =>
    result({
      error: new CombinedGraphQLErrors({
        errors: [{ message: "refused", extensions: { code } }],
      } as never),
    });

  it("offers Environment only with two environments or more, and reads only the one picked", async () => {
    const user = userEvent.setup();
    mockResources.mockReturnValue(
      project([WEB, CRON], {
        environmentNames: new Map([["evm-prod", "Production"]]),
      }),
    );
    const { unmount } = renderView();
    expect(
      screen.queryByRole("combobox", { name: "Environment" }),
    ).not.toBeInTheDocument();
    unmount();

    mockResources.mockReturnValue(project([WEB, CRON, PG, KV]));
    renderView();
    const environment = screen.getByRole("combobox", { name: "Environment" });
    expect(environment).toHaveTextContent("All");
    await user.click(environment);
    expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual([
      "All",
      "Production",
      "Staging",
    ]);
    await user.click(screen.getByRole("option", { name: "Staging" }));
    // Every chart reads the one environment, in its filters and its
    // document; the sections stay, as Render's page counts them by region.
    expect(sent()).toHaveLength(13);
    for (const { scope } of sent()) {
      expect(scope.environmentId).toBe("evm-staging");
      expect(scope.filterDocument?.["filters"]).toEqual([
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-staging"] },
      ]);
    }
    expect(sectionTitles()).toHaveLength(4);
  });

  it("opens on the view's environment, and on All for one the project no longer has", () => {
    renderView(
      stored({
        filters: [
          { field: "ENVIRONMENT", operator: "IS", values: ["evm-staging"] },
        ],
      }),
    );
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("Staging");
    expect(sent()[0].scope.environmentId).toBe("evm-staging");
  });

  it("reads an environment the project no longer has as All", () => {
    renderView(
      stored({
        filters: [
          { field: "ENVIRONMENT", operator: "IS", values: ["evm-gone"] },
        ],
      }),
    );
    expect(
      screen.getByRole("combobox", { name: "Environment" }),
    ).toHaveTextContent("All");
    expect(sent()[0].scope.environmentId).toBeUndefined();
    expect(sent()[0].scope.filterDocument?.["filters"]).toEqual([]);
  });

  /** The Resource type menu's options as they read, and which are picked. */
  const typeOptions = () =>
    within(screen.getByRole("listbox", { name: "Resource type" }))
      .getAllByRole("option")
      .map((o) => [o.textContent, o.getAttribute("aria-checked") === "true"]);

  it("narrows to the Resource types picked: Postgres hides every other section", async () => {
    const user = userEvent.setup();
    renderView();
    const types = screen.getByRole("button", { name: "Resource type: All" });
    await user.click(types);
    expect(typeOptions()).toEqual([
      ["Services", false],
      ["Cron jobs", false],
      ["Postgres", false],
      ["Key Value", false],
    ]);
    await user.click(screen.getByRole("option", { name: "Postgres" }));
    await user.keyboard("{Escape}");
    expect(sectionTitles()).toEqual(["Postgres Metrics"]);
    expect(new Set(sent().map((r) => r.types.join()))).toEqual(
      new Set(["postgres"]),
    );
    // The document names the types picked, as Render's does.
    expect(sent()[0].scope.filterDocument?.["filters"]).toEqual([
      { field: "RESOURCE_TYPE", operator: "IS", values: ["postgres"] },
    ]);
    const picked = screen.getByRole("button", {
      name: "Resource type: Postgres",
    });

    // Two picked read as their count; Clear filters picks none again.
    await user.click(picked);
    await user.click(screen.getByRole("option", { name: "Cron jobs" }));
    await user.keyboard("{Escape}");
    expect(sectionTitles()).toEqual([
      "Application Metrics",
      "Postgres Metrics",
    ]);
    expect(sent().find((r) => r.input.name === "MEMORY")?.types).toEqual([
      "cron_job",
    ]);
    await user.click(screen.getByRole("button", { name: "Resource type: 2" }));
    await user.click(screen.getByRole("option", { name: "Clear filters" }));
    // Clear filters closes the menu, as Render's does.
    expect(screen.queryByRole("listbox", { name: "Resource type" })).toBeNull();
    expect(sectionTitles()).toHaveLength(4);
  });

  it("gives the Resource type menu Render's Filter box, the types picked listed first (w2/090)", async () => {
    const user = userEvent.setup();
    renderView();
    await user.click(
      screen.getByRole("button", { name: "Resource type: All" }),
    );
    const filter = screen.getByPlaceholderText("Filter");
    expect(filter).toHaveFocus();
    await user.type(filter, "ser");
    expect(typeOptions()).toEqual([["Services", false]]);
    await user.click(screen.getByRole("option", { name: "Services" }));
    // A type picked heads the list, under Clear filters, whatever the
    // filter; the rest are the others it matches, or No results.
    expect(typeOptions()).toEqual([
      ["Clear filters", false],
      ["Services", true],
    ]);
    expect(screen.getByText("No results")).toBeInTheDocument();
    await user.clear(filter);
    await user.type(filter, "KEY");
    expect(typeOptions()).toEqual([
      ["Clear filters", false],
      ["Services", true],
      ["Key Value", false],
    ]);
    await user.click(screen.getByRole("option", { name: "Key Value" }));
    await user.clear(filter);
    expect(typeOptions()).toEqual([
      ["Clear filters", false],
      ["Services", true],
      ["Key Value", true],
      ["Cron jobs", false],
      ["Postgres", false],
    ]);
    expect(screen.queryByText("No results")).toBeNull();
    // Unpicked, a type returns to its place among the others.
    await user.click(screen.getByRole("option", { name: "Services" }));
    expect(typeOptions()).toEqual([
      ["Clear filters", false],
      ["Key Value", true],
      ["Services", false],
      ["Cron jobs", false],
      ["Postgres", false],
    ]);
    await user.keyboard("{Escape}");
    expect(
      screen.getByRole("button", { name: "Resource type: Key Value" }),
    ).toBeInTheDocument();
  });

  it("reads Application Metrics at the Aggregation picked: one series per resource under Max", async () => {
    const user = userEvent.setup();
    renderView();
    const aggregation = screen.getByRole("combobox", { name: "Aggregation" });
    expect(aggregation).toHaveTextContent("None");
    await user.click(aggregation);
    expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual([
      "None",
      "Min",
      "Average",
      "Max",
    ]);
    await user.click(screen.getByRole("option", { name: "Max" }));
    for (const name of ["MEMORY", "CPU", "DISK_USAGE"]) {
      const [application] = sentFor(name);
      expect(application.input).toMatchObject({
        aggregationMethod: "MAX",
        aggregateBy: ["RESOURCE"],
      });
    }
    // Postgres and Key Value keep each instance, as Render's do, and the
    // document keeps the display defaults.
    const datastores = sentFor("MEMORY").slice(1);
    expect(datastores.map((r) => r.input.aggregationMethod)).toEqual([
      "NONE",
      "NONE",
    ]);
    expect(sent()[0].scope.filterDocument?.["display"]).toEqual({
      aggregationMethod: "NONE",
      requestGroupBy: "RESOURCE",
    });
  });

  it("opens a view saved with Status code, Max and Last 7 days drawn that way", () => {
    renderView(
      stored({
        timeRange: { relative: "7d" },
        display: { aggregationMethod: "MAX", requestGroupBy: "STATUS_CODE" },
      }),
    );
    expect(
      screen.getByRole("combobox", { name: "Aggregation" }),
    ).toHaveTextContent("Max");
    expect(
      screen.getByRole("combobox", { name: "Group by" }),
    ).toHaveTextContent("Status code");
    expect(screen.getByText("Last 7 days")).toBeInTheDocument();
    expect(sentFor("HTTP_REQUESTS")[0].input.aggregateBy).toEqual([
      "STATUS_CODE",
    ]);
    expect(sentFor("CPU")[0].input).toMatchObject({
      aggregationMethod: "MAX",
      aggregateBy: ["RESOURCE"],
      resolution: 600,
    });
    expect(sent()[0].scope.filterDocument?.["timeRange"]).toEqual({
      relative: "7d",
    });
  });

  it("says no resources match when the types picked keep no section, and Reset filters reads everything again", async () => {
    const user = userEvent.setup();
    mockResources.mockReturnValue(project([WEB, CRON]));
    renderView(
      stored({
        timeRange: { relative: "7d" },
        filters: [
          { field: "RESOURCE_TYPE", operator: "IS", values: ["redis"] },
        ],
      }),
    );
    expect(
      screen.getByText("No resources match the filters"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "This project doesn't have any resources of the selected types. Reset the filters to chart everything in the project.",
      ),
    ).toBeInTheDocument();
    expect(sent()).toEqual([]);
    // The toolbar stays, so the filters can be changed from here.
    expect(
      screen.getByRole("button", { name: "Resource type: Key Value" }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Reset filters" }));
    expect(sectionTitles()).toEqual(["Application Metrics", "Network Metrics"]);
    // Reset returns to the page's defaults, Last 12 hours too.
    expect(sentFor("MEMORY")[0].input.resolution).toBe(30);
    expect(
      screen.getByRole("button", { name: "Resource type: All" }),
    ).toBeInTheDocument();
  });

  it("says no metrics yet once every chart answered with nothing, and keeps saying it while the window's tick reads again", async () => {
    const user = userEvent.setup();
    answer = () => result();
    const scope = stored({ display: { aggregationMethod: "MAX" } });
    const { rerender } = renderView(scope);
    expect(screen.getByText("No metrics yet")).toBeInTheDocument();
    expect(
      screen.getByText(
        /None of this project's resources have reported metrics/,
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 2 })).toBeNull();

    // The same choices read again: no flash of loading charts.
    answer = (_types, name) =>
      name === "CPU" ? result({ loading: true }) : result();
    rerender(<ProjectMetricsView scope={scope} />);
    expect(screen.getByText("No metrics yet")).toBeInTheDocument();

    // Reset filters is a new choice: its charts draw while they read.
    await user.click(screen.getByRole("button", { name: "Reset filters" }));
    expect(sentFor("CPU")[0].input.aggregationMethod).toBe("NONE");
    expect(screen.queryByText("No metrics yet")).not.toBeInTheDocument();
    expect(sectionTitles()).toHaveLength(4);

    // And settles on No metrics yet again once every chart answered.
    answer = () => result();
    rerender(<ProjectMetricsView scope={scope} />);
    expect(screen.getByText("No metrics yet")).toBeInTheDocument();
  });

  it("does not say no metrics yet while it opens: the resources, then the charts, still reading", () => {
    mockResources.mockReturnValue(project([], { loading: true }));
    answer = () => result();
    const { rerender } = renderView();
    mockResources.mockReturnValue(project([WEB, CRON, PG, KV]));
    // The render the reads are first sent in: not loading yet, not answered.
    answer = () => result({ answered: false });
    rerender(<ProjectMetricsView scope={SCOPE} />);
    expect(screen.queryByText("No metrics yet")).not.toBeInTheDocument();
    answer = () => result({ loading: true });
    rerender(<ProjectMetricsView scope={SCOPE} />);
    expect(screen.queryByText("No metrics yet")).not.toBeInTheDocument();
    expect(sectionTitles()).toHaveLength(4);
    answer = () => result();
    rerender(<ProjectMetricsView scope={SCOPE} />);
    expect(screen.getByText("No metrics yet")).toBeInTheDocument();
  });

  it("keeps a refusal up while the window's tick reads again", () => {
    answer = (_types, name) =>
      name === "CPU" ? refused("too_many_resources") : undefined;
    const { rerender } = renderView();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This project has too many resources",
    );
    answer = () => result({ loading: true });
    rerender(<ProjectMetricsView scope={SCOPE} />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This project has too many resources",
    );
    // Answered with points: the charts again.
    answer = () => undefined;
    rerender(<ProjectMetricsView scope={SCOPE} />);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(sectionTitles()).toHaveLength(4);
  });

  it("does not call a failed chart empty", () => {
    answer = (_types, name) =>
      name === "CPU" ? result({ error: new Error("boom") }) : result();
    renderView();
    expect(screen.queryByText("No metrics yet")).not.toBeInTheDocument();
    expect(sectionTitles()).toHaveLength(4);
  });

  /** Where the refusal meets the page. */
  type Where = { region?: string; regionsFailed?: boolean };
  it.each<[string, string, Where, string, string]>([
    [
      "a region picked",
      "multiple_regions",
      { region: "oregon" },
      "Metrics aren't available for this region",
      "Some of this region's resources are hosted separately from the rest",
    ],
    [
      "no region, and the regions unread",
      "multiple_regions",
      { region: undefined, regionsFailed: true },
      "Metrics aren't available for this project",
      "This project's resources span more than one region, and its regions couldn't be loaded.",
    ],
    [
      "no region",
      "multiple_regions",
      { region: undefined },
      "Metrics aren't available for this project",
      "This project's resources are hosted separately from each other",
    ],
    [
      "a region the read does not support",
      "unsupported_region",
      { region: "oregon" },
      "Metrics aren't available for this region",
      "Some of this region's resources are hosted separately from the rest",
    ],
  ])(
    "gives Render's reason for a region refusal with %s",
    (_, code, where, title, body) => {
      answer = (_types, name) => (name === "CPU" ? refused(code) : undefined);
      renderView(
        { ...SCOPE, region: where.region },
        { regionsFailed: where.regionsFailed },
      );
      const alert = screen.getByRole("alert");
      expect(alert).toHaveTextContent(title);
      expect(alert).toHaveTextContent(body);
      expect(
        within(alert).getByRole("link", { name: "Back to project" }),
      ).toBeInTheDocument();
    },
  );
});
