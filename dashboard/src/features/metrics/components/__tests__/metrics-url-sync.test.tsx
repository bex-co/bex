import {
  describe,
  it,
  expect,
  vi,
  beforeAll,
  beforeEach,
  afterEach,
} from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
} from "@tanstack/react-router";
import { Route as MetricsRoute } from "@/routes/services.$serviceId.metrics";
import { Route as StaticMetricsRoute } from "@/routes/static.$serviceId.metrics";
import { useMetrics } from "@/features/metrics/hooks/use-metrics";
import { useMetricsFilterValues } from "@/features/metrics/hooks/use-metrics-filter-values";
import { useMonthToDateBandwidth } from "@/features/metrics/hooks/use-month-to-date-bandwidth";
import { useLogLabelValues } from "@/features/logs/hooks/use-log-label-values";
import { useServiceInstances } from "@/features/services/hooks/use-service-instances";
import { useServiceWindowEvents } from "@/features/events/hooks/use-service-window-events";
import { SERVICE_METRICS_EVENT_TYPE_IDS } from "@/features/metrics/lib/service-event-types";
import { useMetricsRetentionBound } from "@/features/metrics/hooks/use-metrics-retention";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { viewerCapabilities } from "@/test/mocks/capabilities";
import type { ServiceView } from "@/features/services/types";
import {
  CHART_PLOT_RIGHT,
  dragAcrossChart,
  measureChart,
} from "@/test/chart-drag";

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});

vi.mock("@/features/metrics/hooks/use-metrics", () => ({
  useMetrics: vi.fn(),
}));
vi.mock("@/features/metrics/hooks/use-metrics-filter-values", () => ({
  useMetricsFilterValues: vi.fn(() => []),
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: vi.fn(() => ({
    figures: null,
    degradedSources: [],
    loading: false,
    error: undefined,
  })),
}));
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useLogLabelValues: vi.fn(() => ["web.onbex.co"]),
}));
vi.mock("@/features/services/hooks/use-service-instances", () => ({
  useServiceInstances: vi.fn(() => ({
    instances: [],
    listed: [],
    answered: true,
    refetch: vi.fn(),
  })),
}));
vi.mock("@/features/events/hooks/use-service-window-events", () => ({
  useServiceWindowEvents: vi.fn(() => ({ events: [] })),
}));
vi.mock("@/features/metrics/hooks/use-selected-deploy", () => ({
  useSelectedDeploy: vi.fn(() => ({ state: "idle" })),
}));
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: vi.fn(() => ({
    instanceTypes: [],
    loading: false,
    error: undefined,
    byID: () => undefined,
    retry: vi.fn(),
    retrying: false,
  })),
}));
vi.mock("@/features/metrics/hooks/use-metrics-path-suggestions", () => ({
  useMetricsPathSuggestions: vi.fn(() => []),
}));
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: vi.fn(() => undefined),
}));

const serverState = vi.hoisted(() => ({
  service: null as ServiceView | null,
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => []),
}));
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => serverState,
}));

const mockUseMetrics = vi.mocked(useMetrics);
const mockFilterValues = vi.mocked(useMetricsFilterValues);
const mockLogLabelValues = vi.mocked(useLogLabelValues);

const SUFFIX_A = "eimng9h5knv8qai2t7b3";
const SUFFIX_B = "0123456789abcdefghij";
const INST_A = `srv-1-${SUFFIX_A}`;
const INST_B = `srv-1-${SUFFIX_B}`;

function emptyResult(loading = false) {
  return {
    series: [],
    loading,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
  };
}

function latestMetricCall(
  metric: string,
  predicate?: (opts: unknown) => boolean,
) {
  return mockUseMetrics.mock.calls
    .filter(([, m, opts]) => m === metric && (!predicate || predicate(opts)))
    .at(-1)?.[2];
}

/** Opens a Network filter's menu by its label, whatever it holds. */
async function openFilter(label: string) {
  await userEvent.click(
    screen.getByRole("button", { name: new RegExp(`^${label}: `) }),
  );
}

async function pickSelectOption(comboboxName: string, optionName: string) {
  await userEvent.click(screen.getByRole("combobox", { name: comboboxName }));
  await userEvent.click(
    await screen.findByRole("option", { name: optionName }),
  );
}

async function mountMetricsRoute(
  initialHref: string,
  kind: "service" | "static" = "service",
  viewerEmail?: string,
) {
  const root = createRootRoute({
    beforeLoad: () => ({
      session: viewerEmail
        ? { identity: { traits: { email: viewerEmail } } }
        : null,
    }),
    component: Outlet,
  });
  const parent = createRoute({
    getParentRoute: () => root,
    path: kind === "service" ? "/services/$serviceId" : "/static/$serviceId",
    component: Outlet,
  }) as unknown as AnyRoute;
  const source = (kind === "service"
    ? MetricsRoute
    : StaticMetricsRoute) as unknown as AnyRoute;
  const metrics = createRoute({
    getParentRoute: () => parent,
    path: "/metrics",
    validateSearch: source.options.validateSearch as never,
    component: source.options.component as never,
  }) as unknown as AnyRoute;
  // Target routes linked from card headers (Limit / Manage scaling).
  const compute = createRoute({
    getParentRoute: () => parent,
    path: "/compute",
    component: () => <p>compute</p>,
  }) as unknown as AnyRoute;

  const router = createRouter({
    routeTree: root.addChildren([parent.addChildren([metrics, compute])]),
    history: createMemoryHistory({ initialEntries: [initialHref] }),
  });
  await router.load();
  render(<RouterProvider router={router} />);
  return router;
}

describe("Render's Metrics URL keys round-trip through the page (w3/161)", () => {
  beforeEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    vi.mocked(useMonthToDateBandwidth).mockReturnValue({
      figures: null,
      degradedSources: [],
      loading: false,
      error: undefined,
    });
    vi.mocked(useServiceInstances).mockReturnValue({
      instances: [],
      listed: [],
      answered: true,
      refetch: vi.fn(),
    });
    vi.mocked(useServiceWindowEvents).mockReturnValue({
      events: [],
      loading: false,
      loadingMore: false,
      hasMore: false,
      error: undefined,
      loadMore: vi.fn(),
      refetch: vi.fn(),
    } as never);
    vi.mocked(useMetricsRetentionBound).mockReturnValue(undefined);
    mockUseMetrics.mockReset();
    mockUseMetrics.mockReturnValue(emptyResult());
    mockFilterValues.mockReset();
    mockFilterValues.mockImplementation((_resource, field) =>
      field === "INSTANCE" ? [INST_A, INST_B] : ["404"],
    );
    mockLogLabelValues.mockReset();
    mockLogLabelValues.mockReturnValue(["web.onbex.co"]);
    serverState.service = {
      id: "srv-1",
      name: "My App",
      slug: "my-app",
      type: "web_service",
      suspended: false,
      phase: "Running",
    } as ServiceView;
    serverState.loading = false;
  });

  it("opens both cards in the URL's full filter state and writes Render keys back on change", async () => {
    const router = await mountMetricsRoute(
      `/services/srv-1/metrics?i=my-app-${SUFFIX_A}&t=1764237600000,1764241200000&u=total&a=avg&r=status_code&l=p99&s=500,502&h=api.example.com&p=%2Fhealth,%2Fapi%2F*&ares=120&m=cpu`,
    );

    // Application card opened in Total, Avg, and filtered to srv-1-<SUFFIX_A>.
    expect(await screen.findByRole("tab", { name: "Total" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByRole("tab", { name: "Avg" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(
      screen.getByRole("button", {
        name: new RegExp(`srv-1-${SUFFIX_A.slice(0, 5)}`),
      }),
    ).toBeInTheDocument();

    expect(
      latestMetricCall(
        "cpu",
        (o) =>
          !(o as { skip?: boolean })?.skip &&
          !(o as { percentage?: boolean })?.percentage &&
          Boolean((o as { instances?: string[] })?.instances),
      ),
    ).toMatchObject({
      instances: [INST_A],
      aggregateMethod: "AVG",
      startTime: "2025-11-27T10:00:00.000Z",
      endTime: "2025-11-27T11:00:00.000Z",
      // The link's `ares` (w22/108).
      resolutionSeconds: 120,
    });
    // Percentage query is skipped while Total is active.
    expect(
      latestMetricCall("cpu", (o) =>
        Boolean((o as { percentage?: boolean })?.percentage),
      ),
    ).toMatchObject({ skip: true });

    // Network card opened with every comma value Render's link carries
    // (w6/m870): statuses 500 and 502, the deep-linked host (even absent from
    // discovery), paths /health and /api/*, groupBy status, percentile p99.
    expect(latestMetricCall("http_requests")).toMatchObject({
      statusCodes: ["500", "502"],
      hosts: ["api.example.com"],
      paths: ["/health", "/api/*"],
      groupBy: "status",
      // Render's request step for an hour's window: no `rres` (w22/108).
      resolutionSeconds: 240,
    });
    expect(latestMetricCall("http_latency")).toMatchObject({
      statusCodes: ["500", "502"],
      hosts: ["api.example.com"],
      paths: ["/health", "/api/*"],
      quantile: 0.99,
    });
    expect(
      screen.getByRole("button", { name: "Host: api.example.com" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Path: 2" })).toBeInTheDocument();
    await openFilter("Status Code");
    for (const code of ["500 Internal Server Error", "502 Bad Gateway"]) {
      expect(screen.getByRole("option", { name: code })).toHaveAttribute(
        "aria-checked",
        "true",
      );
    }
    await userEvent.keyboard("{Escape}");

    // Switching Total → Percentage drops `u` and tombstones (`t`, `m`),
    // while keeping every other active key intact, `ares` too (w22/108).
    await userEvent.click(screen.getByRole("tab", { name: "Percentage" }));
    await waitFor(() => {
      expect(router.state.location.search).toEqual({
        range: "custom",
        rangeStart: "2025-11-27T10:00:00.000Z",
        rangeEnd: "2025-11-27T11:00:00.000Z",
        i: `my-app-${SUFFIX_A}`,
        a: "avg",
        r: "status_code",
        l: "p99",
        s: "500,502",
        h: "api.example.com",
        p: "/health,/api/*",
        ares: 120,
      });
    });

    // Adding a second instance writes comma-separated `<slug>-<suffix>` tokens.
    await userEvent.click(screen.getByRole("button", { name: /^Instances/ }));
    await userEvent.click(
      await screen.findByRole("menuitemcheckbox", {
        name: new RegExp(`srv-1-${SUFFIX_B.slice(0, 5)}`),
      }),
    );
    await userEvent.keyboard("{Escape}");
    await waitFor(() => {
      expect(router.state.location.search.i).toBe(
        `my-app-${SUFFIX_A},my-app-${SUFFIX_B}`,
      );
    });

    // Show all removes `i`.
    await userEvent.click(screen.getByRole("button", { name: "Show all" }));
    await waitFor(() => {
      expect(router.state.location.search.i).toBeUndefined();
    });

    // Switching Avg → Max → Raw writes `a: "max"` then removes `a`.
    await userEvent.click(screen.getByRole("tab", { name: "Max" }));
    await waitFor(() => {
      expect(router.state.location.search.a).toBe("max");
    });
    await userEvent.click(screen.getByRole("tab", { name: "Raw" }));
    await waitFor(() => {
      expect(router.state.location.search.a).toBeUndefined();
    });

    // Status code, Host and Path write each value picked back as a comma
    // list, and Clear filters removes the key.
    await openFilter("Status Code");
    await userEvent.click(
      screen.getByRole("option", { name: "404 Not Found" }),
    );
    await waitFor(() => {
      expect(router.state.location.search.s).toBe("500,502,404");
    });
    await userEvent.click(
      screen.getByRole("option", { name: "Clear filters" }),
    );
    await waitFor(() => {
      expect(router.state.location.search.s).toBeUndefined();
    });

    await openFilter("Host");
    await userEvent.click(screen.getByRole("option", { name: "web.onbex.co" }));
    await waitFor(() => {
      expect(router.state.location.search.h).toBe(
        "api.example.com,web.onbex.co",
      );
    });
    await userEvent.click(
      screen.getByRole("option", { name: "Clear filters" }),
    );
    await waitFor(() => {
      expect(router.state.location.search.h).toBeUndefined();
    });

    await openFilter("Path");
    await userEvent.type(screen.getByPlaceholderText("/api/*"), "/API/v2");
    await userEvent.keyboard("{Enter}");
    await waitFor(() => {
      expect(router.state.location.search.p).toBe("/health,/api/*,/API/v2");
    });
    await userEvent.keyboard("{Escape}");

    // Reset clears all three at once.
    await openFilter("Status Code");
    await userEvent.click(screen.getByRole("option", { name: "5xx" }));
    await userEvent.keyboard("{Escape}");
    await userEvent.click(screen.getByRole("button", { name: "Reset" }));
    await waitFor(() => {
      expect(router.state.location.search.s).toBeUndefined();
      expect(router.state.location.search.p).toBeUndefined();
    });

    await pickSelectOption("Group by", "Host");
    await waitFor(() => {
      expect(router.state.location.search.r).toBe("host");
    });
    await pickSelectOption("Group by", "All requests");
    await waitFor(() => {
      expect(router.state.location.search.r).toBeUndefined();
    });

    await pickSelectOption("Percentile", "All");
    await waitFor(() => {
      expect(router.state.location.search.l).toBe("all");
    });
    await pickSelectOption("Percentile", "p90");
    await waitFor(() => {
      expect(router.state.location.search.l).toBeUndefined();
    });

    // Changing the time range preserves sibling filters instead of wiping them,
    // and the link's `ares` goes on pinning the app step, as on Render
    // (w22/108); the requests read at the new range's step.
    await userEvent.click(screen.getByRole("tab", { name: "Total" }));
    await waitFor(() => {
      expect(router.state.location.search.u).toBe("total");
    });
    await pickSelectOption("Time range", "Last 24 hours");
    await waitFor(() => {
      expect(router.state.location.search).toEqual({
        range: "24h",
        u: "total",
        ares: 120,
      });
    });
    expect(latestMetricCall("memory")).toMatchObject({
      resolutionSeconds: 120,
    });
    expect(latestMetricCall("http_requests")).toMatchObject({
      resolutionSeconds: 1800,
    });

    // External URL updates (e.g. Back/Forward) re-sync the Path filter.
    await router.navigate({
      to: "/services/$serviceId/metrics",
      params: { serviceId: "srv-1" },
      search: { p: "/from-history" } as never,
    });
    expect(
      await screen.findByRole("button", { name: "Path: /from-history" }),
    ).toBeInTheDocument();
  }, 60_000);

  it("ignores unhonourable values and opens both cards on defaults", async () => {
    await mountMetricsRoute(
      `/services/srv-1/metrics?i=my-app-&u=bogus&a=sum&r=1h&l=p95&s=999&p=${encodeURIComponent("/*".repeat(9))}`,
    );

    expect(
      await screen.findByRole("tab", { name: "Percentage" }),
    ).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tab", { name: "Raw" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(latestMetricCall("http_requests")).toMatchObject({
      statusCodes: [],
      hosts: [],
      paths: [],
      groupBy: undefined,
    });
    expect(latestMetricCall("http_latency")).toMatchObject({
      quantile: 0.9,
    });
  });

  // w4/766: Render's request charts are web-only and its bandwidth-only
  // picker starts at Last 12 hours, so a static site's link naming request
  // filters and a shorter range opens Outbound Bandwidth over 12 hours.
  it("opens a static site's Metrics URL on Outbound Bandwidth over Last 12 hours", async () => {
    serverState.service = {
      id: "srv-s",
      name: "Docs",
      slug: "docs",
      type: "static_site",
      suspended: false,
      phase: "Running",
    } as ServiceView;
    await mountMetricsRoute(
      "/static/srv-s/metrics?t=1h&r=host&l=all&s=404&h=docs.example.com&p=%2Fguide",
      "static",
    );

    const picker = await screen.findByRole("combobox", { name: "Time range" });
    expect(picker).toHaveTextContent("Last 12 hours");
    expect(screen.queryByRole("button", { name: /^Path: / })).toBeNull();
    expect(screen.queryByText("Total Requests")).not.toBeInTheDocument();
    expect(screen.queryByText("Response Times")).not.toBeInTheDocument();
    expect(latestMetricCall("http_requests")).toMatchObject({ skip: true });
    expect(latestMetricCall("http_latency")).toMatchObject({ skip: true });
    const bandwidth = latestMetricCall("bandwidth") as {
      startTime: string;
      endTime: string;
    };
    expect(
      Date.parse(bandwidth.endTime) - Date.parse(bandwidth.startTime),
    ).toBe(12 * 60 * 60 * 1000);

    await userEvent.click(picker);
    const offered = (await screen.findAllByRole("option")).map(
      (option) => option.textContent,
    );
    expect(offered).toEqual([
      "Last 12 hours",
      "Last 24 hours",
      "Last 2 days",
      "Last 7 days",
      "Last 14 days",
      "Last 30 days",
      "Custom…",
    ]);
  });

  it("does not flash the unavailable-instances notice while inventory is still loading", async () => {
    mockFilterValues.mockReturnValue([]);
    mockUseMetrics.mockReturnValue(emptyResult(true));

    await mountMetricsRoute(`/services/srv-1/metrics?i=my-app-${SUFFIX_A}`);

    expect(
      await screen.findByRole("button", { name: "Show all" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/unavailable in this window/),
    ).not.toBeInTheDocument();
  });
  // w37/m925: a drag across a chart and a click on an event cluster's badge
  // zoom the page as Render's do, into its custom range in the URL, replacing
  // the history entry as every Metrics range change does (Render writes its
  // filters with history.replaceState).
  describe("zoom", () => {
    const AT = (hhmmss: string) => `2026-12-10T${hhmmss}.000Z`;
    const PAGE = `/services/srv-1/metrics?range=custom&rangeStart=${AT("12:00:00")}&rangeEnd=${AT("13:00:00")}`;

    // Every chart's samples, 12:10 to 12:50 in the page's hour.
    const sampled = (labels: Record<string, string> = {}) => ({
      ...emptyResult(),
      series: [
        {
          unit: "ms",
          labels,
          points: ["12:10:00", "12:30:00", "12:50:00"].map((t, i) => ({
            timestamp: AT(t),
            value: i + 1,
          })),
        },
      ],
    });

    beforeEach(() => {
      mockUseMetrics.mockReturnValue(sampled());
    });

    function searchOf(router: Awaited<ReturnType<typeof mountMetricsRoute>>) {
      return router.state.location.search as Record<string, unknown>;
    }

    it("zooms to the span dragged across a chart, in the URL, without a history entry", async () => {
      const router = await mountMetricsRoute(PAGE);
      const charts = await screen.findAllByRole("img", {
        name: /^Line chart with 3 data points/,
      });
      const entries = router.history.length;

      dragAcrossChart(measureChart(charts[0]), CHART_PLOT_RIGHT, 0);

      await waitFor(() =>
        expect(searchOf(router)).toMatchObject({
          range: "custom",
          rangeStart: AT("12:10:00"),
          rangeEnd: AT("12:50:00"),
        }),
      );
      expect(router.history.length).toBe(entries);
      // Every chart reads the zoomed window.
      expect(latestMetricCall("http_latency")).toMatchObject({
        startTime: AT("12:10:00"),
        endTime: AT("12:50:00"),
      });
    });

    it("zooms to an event cluster's window from its count badge", async () => {
      vi.mocked(useServiceWindowEvents).mockReturnValue({
        events: [
          { id: "evt-1", type: "deploy_started", timestamp: AT("12:20:00") },
          {
            id: "evt-2",
            type: "deploy_ended",
            timestamp: AT("12:21:00"),
            details: { deployStatus: "succeeded" },
          },
        ],
        loading: false,
        loadingMore: false,
        hasMore: false,
        error: undefined,
        loadMore: vi.fn(),
        refetch: vi.fn(),
      } as never);
      const router = await mountMetricsRoute(PAGE);

      const [badge] = await screen.findAllByRole("button", {
        name: "Zoom to 2 events",
      });
      await userEvent.click(badge);

      // Two events a minute apart, padded 10 s each side as Render pads them.
      await waitFor(() =>
        expect(searchOf(router)).toMatchObject({
          range: "custom",
          rangeStart: AT("12:19:50"),
          rangeEnd: AT("12:21:10"),
        }),
      );
    });

    // w37/006: a single event's badge selects its event in the timeline, in
    // Render's `?event=<timestamp>`, written without a history entry.
    describe("a single event's badge", () => {
      const EVENTS = [
        {
          id: "evt-restart",
          type: "server_restarted",
          timestamp: AT("12:40:00"),
        },
        {
          id: "evt-live",
          type: "deploy_ended",
          timestamp: AT("12:20:00"),
          details: { deployStatus: "succeeded", deployId: "dep-1" },
        },
      ];

      beforeEach(() => {
        vi.mocked(useServiceWindowEvents).mockReturnValue({
          events: EVENTS,
          loading: false,
          loadingMore: false,
          hasMore: false,
          settled: true,
          loadedFrom: undefined,
          error: undefined,
          loadMore: vi.fn(),
          refetch: vi.fn(),
        } as never);
      });

      afterEach(() => {
        vi.restoreAllMocks();
      });

      const timeline = () =>
        screen.queryByRole("region", { name: "Event timeline" });

      it("starts open beside the charts, hides/shows via toggle, selects a badge and opens when closed", async () => {
        const router = await mountMetricsRoute(PAGE);
        const entries = router.history.length;
        expect(timeline()).toBeVisible();

        // Hide via Render's toggle button, then selecting a badge re-opens it.
        await userEvent.click(
          screen.getByRole("button", {
            name: "Hide event timeline",
            pressed: true,
          }),
        );
        expect(timeline()).toBeNull();

        const [badge] = await screen.findAllByRole("button", {
          name: "Deploy live",
        });
        await userEvent.click(badge);

        await waitFor(() =>
          expect(searchOf(router)).toMatchObject({ event: AT("12:20:00") }),
        );
        expect(router.history.length).toBe(entries);
        expect(
          await screen.findByRole("heading", { level: 3, name: "Deploy live" }),
        ).toBeVisible();
        // Every chart's badge for the event shows it selected.
        for (const pressed of screen.getAllByRole("button", {
          name: "Deploy live",
        })) {
          expect(pressed).toHaveAttribute("aria-pressed", "true");
        }
        expect(
          screen.getAllByRole("button", { name: "Server restarted" })[0],
        ).toHaveAttribute("aria-pressed", "false");

        await userEvent.click(
          screen.getAllByRole("button", { name: "Deploy live" })[0],
        );

        await waitFor(() => expect(searchOf(router).event).toBeUndefined());
        expect(timeline()).toBeVisible();
      });

      it("highlights chart badges while a timeline row is hovered and clears on leave", async () => {
        await mountMetricsRoute(PAGE);
        const panel = timeline()!;
        const hoveredBadges = () =>
          screen
            .getAllByRole("button", { name: "Deploy live" })
            .map((btn) => btn.querySelector("[data-hovered]"))
            .filter(Boolean);
        expect(hoveredBadges()).toHaveLength(0);

        await userEvent.hover(
          within(panel).getByRole("button", { name: /Deploy live/ }),
        );
        expect(hoveredBadges().length).toBeGreaterThan(0);

        await userEvent.unhover(panel);
        expect(hoveredBadges()).toHaveLength(0);
      });

      it.each([
        [800, "starts closed between 768 and 919 pixels"],
        [
          500,
          "starts closed and opens as an overlay with Collapse and Escape below 768 pixels",
        ],
      ])("%i: %s", async (width) => {
        vi.spyOn(
          HTMLElement.prototype,
          "getBoundingClientRect",
        ).mockReturnValue(new DOMRect(0, 0, width, 400));
        await mountMetricsRoute(PAGE);
        expect(timeline()).toBeNull();

        await userEvent.click(
          screen.getByRole("button", { name: "Show event timeline" }),
        );
        expect(timeline()).toBeVisible();
        const collapse = screen.queryByRole("button", {
          name: "Collapse timeline",
        });
        if (width < 768) {
          expect(collapse).toBeVisible();
          await userEvent.keyboard("{Escape}");
          expect(timeline()).toBeNull();
          await userEvent.click(
            screen.getByRole("button", { name: "Show event timeline" }),
          );
          await userEvent.click(
            screen.getByRole("button", { name: "Collapse timeline" }),
          );
          expect(timeline()).toBeNull();
        } else {
          expect(collapse).toBeNull();
        }
      });

      it("opens a closed timeline on the event a link names", async () => {
        vi.spyOn(
          HTMLElement.prototype,
          "getBoundingClientRect",
        ).mockReturnValue(new DOMRect(0, 0, 800, 400));
        await mountMetricsRoute(`${PAGE}&event=${AT("12:40:00")}`);

        expect(
          await screen.findByRole("heading", {
            level: 3,
            name: "Server restarted",
          }),
        ).toBeVisible();
        expect(
          screen.getAllByRole("button", { name: "Server restarted" })[0],
        ).toHaveAttribute("aria-pressed", "true");
      });

      it("drops a linked event the window does not hold, as Render's", async () => {
        vi.spyOn(
          HTMLElement.prototype,
          "getBoundingClientRect",
        ).mockReturnValue(new DOMRect(0, 0, 800, 400));
        const router = await mountMetricsRoute(
          `${PAGE}&event=${AT("12:30:00")}`,
        );

        await waitFor(() => expect(searchOf(router).event).toBeUndefined());
        expect(timeline()).toBeNull();
      });
    });

    it("does not zoom a cron job's chart, as Render's CronJobMetrics does not", async () => {
      serverState.service = {
        ...serverState.service,
        type: "cron_job",
      } as ServiceView;
      // Its one chart, Outbound Bandwidth, draws the egress series.
      mockUseMetrics.mockReturnValue(
        sampled({ TRAFFIC_SOURCE: "http", TRAFFIC_DIRECTION: "egress" }),
      );
      const router = await mountMetricsRoute(PAGE);
      const [chart] = await screen.findAllByRole("img", {
        name: /^Line chart with 3 data points/,
      });
      expect(
        screen.queryByRole("region", { name: "Event timeline" }),
      ).toBeNull();

      dragAcrossChart(measureChart(chart), CHART_PLOT_RIGHT, 0);

      expect(searchOf(router)).toMatchObject({
        rangeStart: AT("12:00:00"),
        rangeEnd: AT("13:00:00"),
      });
    });

    // w37/020: Render's service events picker narrows the shared useServiceWindowEvents
    // read (so chart markers and timeline show the same picked types), starts on
    // Render's four default types, syncs non-default picks into `?et=` without a
    // history entry, and offers "Reset filters" in the timeline when none is picked.
    describe("Render's service events picker (w37/020)", () => {
      const ALL_EVENTS = [
        {
          id: "evt-deploy",
          type: "deploy_ended",
          timestamp: AT("12:20:00"),
          details: { deployStatus: "succeeded", deployId: "dep-1" },
        },
        {
          id: "evt-fail",
          type: "server_failed",
          timestamp: AT("12:30:00"),
        },
        {
          id: "evt-plan",
          type: "plan_changed",
          timestamp: AT("12:40:00"),
          details: { planFrom: "starter", planTo: "standard" },
        },
      ];

      beforeEach(() => {
        // Simulate server-side `type` + `skip` filtering so chart markers and
        // timeline reflect the exact read ServiceMetricsCharts asks for.
        vi.mocked(useServiceWindowEvents).mockImplementation((_id, opts) => {
          const allowed = opts.type ? new Set(opts.type.split(",")) : null;
          const filtered = opts.skip
            ? []
            : ALL_EVENTS.filter((e) => !allowed || allowed.has(e.type));
          return {
            events: filtered,
            loading: false,
            loadingMore: false,
            hasMore: false,
            settled: true,
            loadedFrom: undefined,
            error: undefined,
            loadMore: vi.fn(),
            refetch: vi.fn(),
          } as never;
        });
      });

      const timeline = () =>
        screen.getByRole("region", { name: "Event timeline" });

      it("opens on Render's four default types, narrows both chart markers and timeline, and resets on Reset filters", async () => {
        const router = await mountMetricsRoute(PAGE);
        const entries = router.history.length;

        // Opens with Render's 4 defaults (DeployStarted, DeployEnded,
        // DiskSnapshotRestored, ServerFailed) and omits `et` at default.
        expect(
          await screen.findByRole("button", { name: "Filter events 4" }),
        ).toBeVisible();
        expect(searchOf(router).et).toBeUndefined();
        expect(useServiceWindowEvents).toHaveBeenLastCalledWith(
          "srv-1",
          expect.objectContaining({
            type: "deploy_ended,deploy_started,disk_snapshot_restored,server_failed",
            skip: false,
          }),
        );

        // Both chart markers and the timeline show Deploy live + Instance failed,
        // and NEITHER shows Compute plan changed (not among the four defaults).
        expect(
          screen.getAllByRole("button", { name: "Deploy live" }).length,
        ).toBeGreaterThan(0);
        expect(
          screen.getAllByRole("button", { name: "Instance failed" }).length,
        ).toBeGreaterThan(0);
        expect(
          screen.queryAllByRole("button", { name: "Instance type changed" }),
        ).toHaveLength(0);
        expect(
          within(timeline()).getByRole("button", { name: /Deploy live/ }),
        ).toBeVisible();
        expect(
          within(timeline()).getByRole("button", { name: /Instance failed/ }),
        ).toBeVisible();
        expect(
          within(timeline()).queryByRole("button", {
            name: /Instance type changed/,
          }),
        ).toBeNull();

        // Adding Compute Plan Changed writes `?et=` without adding a history
        // entry, widens the read, and adds the marker to both charts & timeline.
        await userEvent.click(
          screen.getByRole("button", { name: "Filter events 4" }),
        );
        const menu = await screen.findByRole("dialog", {
          name: "Filter events",
        });
        await userEvent.click(
          within(menu).getByRole("checkbox", { name: "Compute Plan Changed" }),
        );

        await waitFor(() =>
          expect(searchOf(router).et).toBe(
            "DeployStarted,DeployEnded,DiskSnapshotRestored,ServerFailed,PlanChanged",
          ),
        );
        expect(router.history.length).toBe(entries);
        expect(
          screen.getByRole("button", { name: "Filter events 5" }),
        ).toBeVisible();
        expect(
          screen.getAllByRole("button", { name: "Instance type changed" })
            .length,
        ).toBeGreaterThan(0);
        expect(
          within(timeline()).getByRole("button", {
            name: /Instance type changed/,
          }),
        ).toBeVisible();

        // Clearing all types skips the read, drops `et`, clears chart markers
        // and timeline, and shows "Reset filters" in the empty timeline.
        await userEvent.click(
          within(menu).getByRole("checkbox", { name: "All events" }),
        );
        await waitFor(() => expect(searchOf(router).et).toBeUndefined());
        expect(
          screen.getByRole("button", { name: "Filter events 0" }),
        ).toBeVisible();
        expect(useServiceWindowEvents).toHaveBeenLastCalledWith(
          "srv-1",
          expect.objectContaining({ skip: true, type: undefined }),
        );
        expect(
          screen.queryAllByRole("button", { name: "Deploy live" }),
        ).toHaveLength(0);
        expect(within(timeline()).getByText("No events")).toBeVisible();

        // Clicking "All events" while none is picked selects all 27 types and
        // writes all 27 ids to `et`.
        await userEvent.click(
          within(menu).getByRole("checkbox", { name: "All events" }),
        );
        await waitFor(() =>
          expect(searchOf(router).et).toBe(
            SERVICE_METRICS_EVENT_TYPE_IDS.join(","),
          ),
        );
        expect(
          screen.getByRole("button", { name: "Filter events 27" }),
        ).toBeVisible();

        // Clear back to none and close the menu, then use the timeline's
        // "Reset filters" link to return to Render's four defaults.
        await userEvent.click(
          within(menu).getByRole("checkbox", { name: "All events" }),
        );
        await userEvent.keyboard("{Escape}");
        await press(
          userEvent.setup(),
          within(timeline()).getByRole("button", { name: "Reset filters" }),
        );

        // The link goes: the keyboard is on the picker (w3-routine/343).
        await waitFor(() =>
          expect(
            screen.getByRole("button", { name: "Filter events 4" }),
          ).toHaveFocus(),
        );
        expect(searchOf(router).et).toBeUndefined();
        expect(useServiceWindowEvents).toHaveBeenLastCalledWith(
          "srv-1",
          expect.objectContaining({
            type: "deploy_ended,deploy_started,disk_snapshot_restored,server_failed",
            skip: false,
          }),
        );
        expect(
          within(timeline()).getByRole("button", { name: /Deploy live/ }),
        ).toBeVisible();
        expect(
          within(timeline()).queryByRole("button", {
            name: /Instance type changed/,
          }),
        ).toBeNull();
      });

      it("reads deep-linked `?et=`, skips unemitted/unknown picks, drops unselected `?event=`, and re-syncs on navigation", async () => {
        const router = await mountMetricsRoute(
          `${PAGE}&et=ServerFailed,PlanChanged&event=${AT("12:40:00")}`,
        );

        expect(
          await screen.findByRole("button", { name: "Filter events 2" }),
        ).toBeVisible();
        expect(useServiceWindowEvents).toHaveBeenLastCalledWith(
          "srv-1",
          expect.objectContaining({
            type: "plan_changed,server_failed",
            skip: false,
          }),
        );
        // The linked PlanChanged event opens selected in the timeline.
        expect(
          await screen.findByRole("heading", {
            level: 3,
            name: "Instance type changed",
          }),
        ).toBeVisible();
        expect(
          screen.queryAllByRole("button", { name: "Deploy live" }),
        ).toHaveLength(0);

        // Unchecking Compute Plan Changed drops `?event=` once settled.
        await userEvent.click(
          screen.getByRole("button", { name: "Filter events 2" }),
        );
        const menu = await screen.findByRole("dialog", {
          name: "Filter events",
        });
        await userEvent.click(
          within(menu).getByRole("checkbox", { name: "Compute Plan Changed" }),
        );
        await userEvent.keyboard("{Escape}");

        await waitFor(() => expect(searchOf(router).event).toBeUndefined());
        expect(searchOf(router).et).toBe("ServerFailed");

        // Navigating to an `et` of only unemitted Maintenance types skips the read.
        await router.navigate({
          to: "/services/$serviceId/metrics",
          params: { serviceId: "srv-1" },
          search: {
            range: "custom",
            rangeStart: AT("12:00:00"),
            rangeEnd: AT("13:00:00"),
            et: "MaintenanceStarted",
          } as never,
        });
        await waitFor(() =>
          expect(
            screen.getByRole("button", { name: "Filter events 1" }),
          ).toBeVisible(),
        );
        expect(useServiceWindowEvents).toHaveBeenLastCalledWith(
          "srv-1",
          expect.objectContaining({ skip: true }),
        );

        // Navigating to an unknown `et` picks nothing and offers Reset filters.
        await router.navigate({
          to: "/services/$serviceId/metrics",
          params: { serviceId: "srv-1" },
          search: {
            range: "custom",
            rangeStart: AT("12:00:00"),
            rangeEnd: AT("13:00:00"),
            et: "Bogus",
          } as never,
        });
        await waitFor(() =>
          expect(
            screen.getByRole("button", { name: "Filter events 0" }),
          ).toBeVisible(),
        );
        expect(
          within(timeline()).getByRole("button", { name: "Reset filters" }),
        ).toBeVisible();
      });

      it("titles a service's suspend and resume chart markers and timeline by actor and viewer (w37/032)", async () => {
        vi.mocked(useServiceWindowEvents).mockReturnValue({
          events: [
            {
              id: "evt-sus-you",
              type: "suspender_added",
              timestamp: AT("12:10:00"),
              details: {
                actor: "user",
                suspendedByUser: { email: "me@example.com" },
              },
            },
            {
              id: "evt-sus-team",
              type: "suspender_added",
              timestamp: AT("12:25:00"),
              details: {
                actor: "user",
                suspendedByUser: { email: "teammate@example.com" },
              },
            },
            {
              id: "evt-res-billing",
              type: "suspender_removed",
              timestamp: AT("12:40:00"),
              details: {
                actor: "billing",
              },
            },
            {
              id: "evt-res-you",
              type: "suspender_removed",
              timestamp: AT("12:55:00"),
              details: {
                actor: "user",
                resumedByUser: { email: "me@example.com" },
              },
            },
          ],
          loading: false,
          loadingMore: false,
          hasMore: false,
          settled: true,
          loadedFrom: undefined,
          error: undefined,
          loadMore: vi.fn(),
          refetch: vi.fn(),
        } as never);

        await mountMetricsRoute(
          `${PAGE}&et=SuspenderAdded,SuspenderRemoved`,
          "service",
          "me@example.com",
        );

        const [strip] = await screen.findAllByRole("list", {
          name: "Service events",
        });
        const susYou = within(strip).getByRole("button", {
          name: "Suspended by you",
        });
        const susTeam = within(strip).getByRole("button", {
          name: "Suspended by team member",
        });
        const resBilling = within(strip).getByRole("button", {
          name: "Resumed by bex",
        });
        const resYou = within(strip).getByRole("button", {
          name: "Resumed by you",
        });
        expect(susYou.querySelector(".lucide-pause")).not.toBeNull();
        expect(susTeam.querySelector(".lucide-pause")).not.toBeNull();
        expect(resBilling.querySelector(".lucide-circle-check")).not.toBeNull();
        expect(resYou.querySelector(".lucide-play")).not.toBeNull();

        expect(
          within(timeline()).getByRole("button", { name: /Suspended by you/ }),
        ).toBeVisible();
        expect(
          within(timeline()).getByRole("button", {
            name: /Suspended by team member/,
          }),
        ).toBeVisible();
        expect(
          within(timeline()).getByRole("button", { name: /Resumed by bex/ }),
        ).toBeVisible();
        expect(
          within(timeline()).getByRole("button", { name: /Resumed by you/ }),
        ).toBeVisible();

        // Clicking the viewer's suspend badge opens the selected view with the
        // same viewer-aware title and its Trigger detail.
        await userEvent.click(susYou);
        expect(
          await screen.findByRole("heading", {
            level: 3,
            name: "Suspended by you",
          }),
        ).toBeVisible();
        expect(
          within(timeline()).getByText(/Manually suspended by/),
        ).toBeVisible();
      });
    });
  });
});
