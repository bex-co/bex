import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import type { ReactElement } from "react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { DatastoreMetricsPanel } from "../datastore-metrics-panel";
import { ProjectMetricsView } from "../project-metrics-view";
import { ServiceMetricsPage } from "@/features/services/components/service-metrics-page";
import { RANGE_PRESETS } from "@/features/metrics/lib/range";
import type { ServiceView } from "@/features/services/types";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { viewerCapabilities } from "@/test/mocks/capabilities";

// w39/m2: a live window's tick moves every chart read's bounds, which makes a
// new query. Mounted over a real Apollo client whose answers take 400 ms, the
// Metrics pages keep their charts, markers and timeline rows through it. Each
// test draws whole pages many times over, slow on a loaded machine.
vi.setConfig({ testTimeout: 60_000 });

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));
vi.mock("@/features/metrics/hooks/use-metrics-filter-values", () => ({
  useMetricsFilterValues: () => [],
}));
vi.mock("@/features/metrics/hooks/use-metrics-path-suggestions", () => ({
  useMetricsPathSuggestions: () => [],
}));
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: () => undefined,
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: () => ({
    figures: null,
    degradedSources: [],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/metrics/hooks/use-selected-deploy", () => ({
  useSelectedDeploy: () => ({ state: "idle" }),
}));
vi.mock("@/features/metrics/hooks/use-project-metrics-resources", () => ({
  useProjectMetricsResources: () => ({
    resources: [
      { id: "srv-1", name: "web", type: "web_service", environmentId: "e-1" },
    ],
    environmentNames: new Map([["e-1", "Production"]]),
    loading: false,
    failed: false,
  }),
}));
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useLogLabelValues: () => [],
}));
vi.mock("@/features/services/hooks/use-service-instances", () => ({
  useServiceInstances: () => ({ instances: [], listed: [], answered: true }),
}));
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => ({ byID: () => undefined }),
}));
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: {
      id,
      type: "web_service",
      phase: "Running",
      suspended: false,
    } as ServiceView,
  }),
}));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({ currentWorkspace: { id: "tea-1", plan: "pro" } }),
}));

const NOW = Date.parse("2026-12-22T12:00:00Z");
const TICK = 15_000;
const LATENCY = 400;
const THIRTY_MINUTES = RANGE_PRESETS.find((preset) => preset.id === "30m")!;

interface MetricInput {
  name: string;
  start: string;
  end: string;
  resource?: string;
  filters?: { field: string; values: string[] }[];
}

let failure: Error | undefined;
/** The answers carry no series: a resource that reported nothing. */
let empty: boolean;
let requests: { operation: string; input: MetricInput }[];
let client: ApolloClient;

/** Two samples at the window's ends, on an instance named for the selection,
 *  so a chart drawn from another selection's answer shows. */
function series(input: MetricInput) {
  if (empty) return [];
  const resource =
    input.resource ??
    input.filters?.find((f) => f.field === "RESOURCE")?.values[0] ??
    "srv-1";
  return [
    {
      __typename: "MetricSeries",
      unit: "bytes",
      labels: [
        { __typename: "MetricLabel", field: "INSTANCE", value: resource },
        { __typename: "MetricLabel", field: "RESOURCE", value: resource },
        { __typename: "MetricLabel", field: "TRAFFIC_SOURCE", value: "http" },
        {
          __typename: "MetricLabel",
          field: "TRAFFIC_DIRECTION",
          value: "egress",
        },
      ],
      values: [input.start, input.end].map((time, i) => ({
        __typename: "MetricValue",
        time,
        value: i + 1,
      })),
      parameters: null,
    },
  ];
}

const EVENTS = Array.from({ length: 3 }, (_, i) => ({
  __typename: "ServiceEvent",
  id: `evt-${i}`,
  cursor: `evt-${i}`,
  type: "deploy_started",
  timestamp: new Date(NOW - (3 + i * 7) * 60_000).toISOString(),
  details: null,
}));
/** Recorded while the page is open: by the second tick it is the newest. */
const LATER_EVENT = {
  ...EVENTS[0],
  id: "evt-later",
  cursor: "evt-later",
  timestamp: new Date(NOW + 20_000).toISOString(),
};

function answer(operation: string, variables: Record<string, unknown>) {
  const input = variables.query as MetricInput;
  const events = [LATER_EVENT, ...EVENTS].filter(
    (event) => Date.parse(event.timestamp) <= Date.now() - LATENCY,
  );
  switch (operation) {
    case "Metrics":
      return {
        metrics: { __typename: "MetricsResult", series: series(input) },
      };
    case "DatastoreMetrics":
      return { datastoreMetrics: series(input) };
    case "ServiceEvents":
      return { serviceEvents: events };
    case "DatabaseEvents":
      return {
        databaseEvents: {
          __typename: "DatabaseEventsPage",
          cursor: null,
          hasMore: false,
          events: events.map(({ cursor: _cursor, ...event }) => event),
        },
      };
  }
  throw new Error(`unexpected operation ${operation}`);
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(NOW);
  vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
  failure = undefined;
  empty = false;
  requests = [];
  client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
    link: new ApolloLink(
      ({ operationName, variables }) =>
        new Observable((observer) => {
          requests.push({
            operation: operationName!,
            input: variables.query as MetricInput,
          });
          const failed = failure;
          setTimeout(() => {
            if (failed) return observer.error(failed);
            observer.next({ data: answer(operationName!, variables) });
            observer.complete();
          }, LATENCY);
        }),
    ),
  });
});
afterEach(() => {
  cleanup();
  client.stop();
  vi.useRealTimers();
});

const pass = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
const mount = (page: ReactElement) =>
  render(<ApolloProvider client={client}>{page}</ApolloProvider>);
const charts = () => [
  ...document.querySelectorAll<SVGSVGElement>(
    'svg[role="img"], svg[role="group"]',
  ),
];
const skeletons = () =>
  document.querySelectorAll('[data-slot="skeleton"]').length;
/** The charts Render's refresh overlay covers. */
const overlays = () =>
  document.querySelectorAll('[data-slot="chart-refetching"]').length;
/** The windows of each root field the cache holds. */
const cachedWindows = () =>
  Object.keys(
    (client.cache.extract() as { ROOT_QUERY?: object }).ROOT_QUERY ?? {},
  ).filter((field) => /^(metrics|datastoreMetrics|\w*[eE]vents)\(/.test(field));

const PAGES: Record<string, () => ReactElement> = {
  service: () => (
    <ServiceMetricsPage
      serviceId="srv-1"
      search={{ range: "30m" }}
      onSearchChange={() => {}}
    />
  ),
  datastore: () => (
    <DatastoreMetricsPanel
      kind="database"
      resource="dpg-1"
      range={THIRTY_MINUTES}
      onRangeChange={() => {}}
    />
  ),
  project: () => (
    <ProjectMetricsView
      scope={{
        project: "prj-1",
        filterDocument: {
          version: 1,
          filters: [],
          timeRange: { relative: "30m" },
        },
      }}
    />
  ),
};

describe.each(Object.entries(PAGES))("a live %s Metrics page", (name, page) => {
  const hasEvents = name !== "project";
  /** The page's own tick: a project view opens on its document's range. */
  const tick = async () => {
    const sent = requests.length;
    while (requests.length === sent) await pass(TICK);
  };

  it("keeps the same charts, markers and timeline rows across two ticks", async () => {
    mount(page());
    await pass(LATENCY + 1);
    const drawn = charts();
    expect(drawn.length).toBeGreaterThan(2);
    expect(skeletons()).toBe(0);
    const kept = [
      ...drawn,
      ...document.querySelectorAll('[role="listitem"], [data-event-id]'),
    ];
    if (hasEvents) {
      expect(document.querySelectorAll("[data-event-id]")).toHaveLength(3);
      expect(
        document.querySelectorAll('[role="listitem"]').length,
      ).toBeGreaterThanOrEqual(3);
    }
    // A pointer rests on the first chart.
    fireEvent.pointerMove(drawn[0], { clientX: 5, clientY: 5 });
    const crosshairs = drawn[0].querySelectorAll("circle").length;
    expect(crosshairs).toBeGreaterThan(0);

    for (let i = 0; i < 2; i++) {
      await tick();
      for (const wait of [1, LATENCY]) {
        expect(skeletons()).toBe(0);
        expect(charts()).toEqual(drawn);
        expect(kept.every((node) => node.isConnected)).toBe(true);
        expect(drawn[0].querySelectorAll("circle")).toHaveLength(crosshairs);
        await pass(wait);
      }
    }
    expect(kept.every((node) => node.isConnected)).toBe(true);
    if (hasEvents) {
      expect(document.querySelectorAll("[data-event-id]")).toHaveLength(4);
    }
  });

  it("dims each chart while a tick's read is on its way, and no longer", async () => {
    mount(page());
    await pass(LATENCY + 1);
    const drawn = charts().length;
    expect(overlays()).toBe(0);
    for (let i = 0; i < 2; i++) {
      await tick();
      expect(overlays()).toBe(drawn);
      await pass(LATENCY);
      expect(overlays()).toBe(0);
    }
  });

  it("keeps the charts through a failed tick under a stale notice, until one succeeds", async () => {
    mount(page());
    await pass(LATENCY + 1);
    const drawn = charts();
    const notice = "Couldn't refresh. Showing the last loaded data.";
    failure = new Error("offline");
    await tick();
    await pass(LATENCY);
    expect(charts()).toEqual(drawn);
    expect(screen.getAllByText(notice).length).toBeGreaterThanOrEqual(
      drawn.length,
    );
    expect(screen.queryAllByRole("alert")).toHaveLength(0);
    // The next tick is on its way: still stale, not yet answered.
    failure = undefined;
    await tick();
    expect(screen.getAllByText(notice).length).toBeGreaterThan(0);
    await pass(LATENCY);
    expect(screen.queryByText(notice)).toBeNull();
    expect(charts()).toEqual(drawn);
  });

  it("holds as many cached windows after 20 ticks as after the first read", async () => {
    mount(page());
    // The absolute CPU and memory reads leave once the percentage reads have
    // answered (w22/132), so the first read ends a LATENCY later.
    await pass(2 * LATENCY + 1);
    const first = cachedWindows();
    expect(first.length).toBeGreaterThan(2);
    const reads = requests.length;
    for (let i = 0; i < 20; i++) {
      await tick();
      await pass(LATENCY);
    }
    expect(cachedWindows()).toHaveLength(first.length);
    expect(cachedWindows()).not.toEqual(first);
    // Evicting sends nothing: every tick reads each chart once.
    const perTick = requests
      .slice(reads)
      .filter((r) => !r.operation.endsWith("Events")).length;
    expect(perTick / 20).toBe(first.length);
  });

  it("drops the charts when a tick is refused", async () => {
    mount(page());
    await pass(LATENCY + 1);
    failure = codedGraphQLError("FORBIDDEN");
    await tick();
    await pass(LATENCY);
    expect(charts()).toHaveLength(0);
  });
});

it.each([
  ["No metrics yet", undefined],
  ["Metrics aren't available for this project", "too_many_resources"],
])("a project page keeps saying %s through a tick", async (text, code) => {
  empty = true;
  if (code) failure = codedGraphQLError(code);
  mount(PAGES.project());
  await pass(LATENCY + 1);
  expect(screen.getByText(text)).toBeInTheDocument();
  for (let i = 0; i < 60; i++) {
    await pass(500);
    expect(screen.getByText(text)).toBeInTheDocument();
  }
  expect(new Set(requests.map((r) => r.input.end)).size).toBeGreaterThan(1);
});

describe("another selection", () => {
  const service = (
    serviceId: string,
    search: Parameters<typeof ServiceMetricsPage>[0]["search"],
  ) => (
    <ApolloProvider client={client}>
      <ServiceMetricsPage
        serviceId={serviceId}
        search={search}
        onSearchChange={() => {}}
      />
    </ApolloProvider>
  );
  const BASE = { range: "30m" } as const;

  it.each([
    ["range", { range: "1h" }],
    [
      "custom range",
      {
        range: "custom",
        rangeStart: "2026-12-22T11:00:00.000Z",
        rangeEnd: "2026-12-22T11:30:00.000Z",
      },
    ],
  ] as const)(
    "keeps every chart, dimmed, until a changed %s answers",
    async (_what, search) => {
      const { rerender } = render(service("srv-1", BASE));
      await pass(LATENCY + 1);
      const drawn = charts();
      expect(drawn.length).toBeGreaterThan(2);
      rerender(service("srv-1", search));
      await pass(1);
      expect(charts()).toEqual(drawn);
      expect(overlays()).toBe(drawn.length);
      await pass(LATENCY);
      expect(charts()).toEqual(drawn);
      expect(overlays()).toBe(0);
    },
  );

  it.each([
    ["status code filter", { s: "500" }],
    ["percentile", { l: "p50" }],
    ["grouping", { r: "status_code" }],
    ["aggregation", { a: "max" }],
  ] as const)(
    "a changed %s dims only the charts it names",
    async (_what, patch) => {
      const { rerender } = render(service("srv-1", BASE));
      await pass(LATENCY + 1);
      const before = charts().length;
      rerender(service("srv-1", { ...BASE, ...patch }));
      await pass(1);
      expect(charts()).toHaveLength(before);
      expect(overlays()).toBeGreaterThan(0);
      expect(overlays()).toBeLessThan(before);
      await pass(LATENCY);
      expect(charts()).toHaveLength(before);
      expect(overlays()).toBe(0);
    },
  );

  it("never shows another resource's charts", async () => {
    const { rerender } = render(service("srv-1", BASE));
    await pass(LATENCY + 1);
    rerender(service("srv-2", BASE));
    await pass(1);
    expect(charts()).toHaveLength(0);
    await pass(LATENCY);
    expect(charts().length).toBeGreaterThan(2);
  });

  it("never draws one unit's series on another's axis", async () => {
    const panel = (percentage: boolean) => (
      <ApolloProvider client={client}>
        <DatastoreMetricsPanel
          kind="database"
          resource="dpg-1"
          range={THIRTY_MINUTES}
          onRangeChange={() => {}}
          percentage={percentage}
          onPercentageChange={() => {}}
        />
      </ApolloProvider>
    );
    const { rerender } = render(panel(false));
    await pass(LATENCY + 1);
    const before = charts().length;
    rerender(panel(true));
    await pass(1);
    // CPU and Memory read again as shares; every other chart stays as it is.
    expect(charts()).toHaveLength(before - 2);
    await pass(LATENCY);
    expect(charts()).toHaveLength(before);
  });

  it("whose read fails keeps the old charts and says so", async () => {
    const { rerender } = render(service("srv-1", BASE));
    await pass(LATENCY + 1);
    const drawn = charts();
    failure = new Error("offline");
    rerender(service("srv-1", { range: "1h" }));
    await pass(LATENCY + 1);
    expect(charts()).toEqual(drawn);
    expect(overlays()).toBe(0);
    expect(
      screen.getAllByText("Couldn't refresh. Showing the last loaded data.")
        .length,
    ).toBeGreaterThanOrEqual(drawn.length);
  });

  it("the log store cannot answer never shows unfiltered charts", async () => {
    const { rerender } = render(service("srv-1", BASE));
    await pass(LATENCY + 1);
    const before = charts().length;
    failure = codedGraphQLError("LOG_STORE_UNAVAILABLE");
    rerender(service("srv-1", { ...BASE, h: "example.com" }));
    await pass(LATENCY + 1);
    // Total Requests and Response Times.
    expect(charts()).toHaveLength(before - 2);
  });
});
