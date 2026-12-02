import { describe, it, expect, vi, beforeAll, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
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
import { useServiceEvents } from "@/features/events/hooks/use-service-events";
import { useMetricsRetentionBound } from "@/features/metrics/hooks/use-metrics-retention";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { viewerCapabilities } from "@/test/mocks/capabilities";
import type { ServiceView } from "@/features/services/types";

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
    egressBandwidthMB: null,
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
vi.mock("@/features/events/hooks/use-service-events", () => ({
  useServiceEvents: vi.fn(() => ({ events: [] })),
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

async function pickSelectOption(comboboxName: string, optionName: string) {
  await userEvent.click(screen.getByRole("combobox", { name: comboboxName }));
  await userEvent.click(
    await screen.findByRole("option", { name: optionName }),
  );
}

async function mountMetricsRoute(
  initialHref: string,
  kind: "service" | "static" = "service",
) {
  const root = createRootRoute({ component: Outlet });
  const parent = createRoute({
    getParentRoute: () => root,
    path: kind === "service" ? "/services/$serviceId" : "/static/$serviceId",
    component: Outlet,
  }) as unknown as AnyRoute;
  const source = (
    kind === "service" ? MetricsRoute : StaticMetricsRoute
  ) as unknown as AnyRoute;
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
      egressBandwidthMB: null,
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
    vi.mocked(useServiceEvents).mockReturnValue({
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
      `/services/srv-1/metrics?i=my-app-${SUFFIX_A}&t=1764237600000,1764241200000&u=total&a=avg&r=status_code&l=p99&s=5xx&h=api.example.com&p=%2Fhealth&ares=60&m=cpu`,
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
    });
    // Percentage query is skipped while Total is active.
    expect(
      latestMetricCall("cpu", (o) =>
        Boolean((o as { percentage?: boolean })?.percentage),
      ),
    ).toMatchObject({ skip: true });

    // Network card opened with status 5xx, deep-linked host (even absent from
    // discovery), path /health, groupBy status, percentile p99.
    expect(latestMetricCall("http_requests")).toMatchObject({
      statusCode: "5xx",
      host: "api.example.com",
      path: "/health",
      groupBy: "status",
    });
    expect(latestMetricCall("http_latency")).toMatchObject({
      statusCode: "5xx",
      host: "api.example.com",
      path: "/health",
      quantile: 0.99,
    });
    expect(screen.getByRole("textbox", { name: "Path" })).toHaveValue(
      "/health",
    );
    expect(screen.getByRole("combobox", { name: "Host" })).toHaveTextContent(
      "api.example.com",
    );

    // Switching Total → Percentage drops `u` and tombstones (`t`, `ares`, `m`),
    // while keeping every other active key intact.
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
        s: "5xx",
        h: "api.example.com",
        p: "/health",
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

    // Status code, Host, Group by, and Percentile all write back and clear defaults.
    await pickSelectOption("Status Code", "404");
    await waitFor(() => {
      expect(router.state.location.search.s).toBe("404");
    });
    await pickSelectOption("Status Code", "All");
    await waitFor(() => {
      expect(router.state.location.search.s).toBeUndefined();
    });

    await pickSelectOption("Host", "web.onbex.co");
    await waitFor(() => {
      expect(router.state.location.search.h).toBe("web.onbex.co");
    });
    await pickSelectOption("Host", "All");
    await waitFor(() => {
      expect(router.state.location.search.h).toBeUndefined();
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

    // Changing path updates `p`; clearing removes `p`.
    const pathInput = screen.getByRole("textbox", { name: "Path" });
    await userEvent.clear(pathInput);
    await userEvent.type(pathInput, "/API/v2{Enter}");
    await waitFor(() => {
      expect(router.state.location.search.p).toBe("/API/v2");
    });
    await userEvent.click(
      screen.getByRole("button", { name: "Clear path filter" }),
    );
    await waitFor(() => {
      expect(router.state.location.search.p).toBeUndefined();
    });

    // Changing the time range preserves sibling filters instead of wiping them.
    await userEvent.click(screen.getByRole("tab", { name: "Total" }));
    await waitFor(() => {
      expect(router.state.location.search.u).toBe("total");
    });
    await pickSelectOption("Time range", "Last 24 hours");
    await waitFor(() => {
      expect(router.state.location.search).toEqual({
        range: "24h",
        u: "total",
      });
    });

    // External URL updates (e.g. Back/Forward) re-sync the Path input.
    await router.navigate({
      to: "/services/$serviceId/metrics",
      params: { serviceId: "srv-1" },
      search: { p: "/from-history" } as never,
    });
    await waitFor(() => {
      expect(screen.getByRole("textbox", { name: "Path" })).toHaveValue(
        "/from-history",
      );
    });
  });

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
      statusCode: undefined,
      host: undefined,
      path: undefined,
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
    expect(
      screen.queryByRole("textbox", { name: "Path" }),
    ).not.toBeInTheDocument();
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
});
