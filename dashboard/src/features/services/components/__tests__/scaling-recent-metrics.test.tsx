import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { ScalingRecentMetrics } from "../scaling-recent-metrics";
import {
  useMetrics,
  type UseMetricsResult,
} from "@/features/metrics/hooks/use-metrics";
import type { MetricId } from "@/features/metrics/types";
import { formatTimeWindow } from "@/common/lib/format";
import {
  CHART_PLOT_RIGHT,
  dragAcrossChart,
  measureChart,
} from "@/test/chart-drag";

vi.mock("@/features/metrics/hooks/use-metrics", () => ({
  useMetrics: vi.fn(),
}));

// The past 48 hours at a fixed clock; a zoom's custom window passes through,
// as the real hook passes one.
vi.mock("@/features/metrics/hooks/use-live-range", () => ({
  useLiveRange: ({
    startTime = "2026-08-21T00:00:00.000Z",
    endTime = "2026-08-23T00:00:00.000Z",
    resolutionSeconds,
  }: {
    startTime?: string;
    endTime?: string;
    resolutionSeconds: number;
  }) => ({ startTime, endTime, resolutionSeconds }),
}));

const mockUseMetrics = vi.mocked(useMetrics);

/** Every read's window while the card is not zoomed. */
const PAST_48_HOURS = {
  startTime: "2026-08-21T00:00:00.000Z",
  endTime: "2026-08-23T00:00:00.000Z",
  resolutionSeconds: 24 * 60,
  pollIntervalMs: 0,
};

function emptyResult(): UseMetricsResult {
  return {
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
  };
}

function errorResult(): UseMetricsResult {
  return { ...emptyResult(), error: new Error("boom") };
}

function renderPanel(
  impl: (metric: MetricId, percentage: boolean) => UseMetricsResult,
  { runsInstances = true } = {},
) {
  mockUseMetrics.mockImplementation(
    (_resource: string, metric: MetricId, opts?: { percentage?: boolean }) =>
      impl(metric, opts?.percentage === true),
  );
  const rootRoute = createRootRoute();
  const scalingRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => (
      <ScalingRecentMetrics serviceId="app" runsInstances={runsInstances} />
    ),
  });
  const metricsRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId/metrics",
    component: () => <div>metrics page</div>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([scalingRoute, metricsRoute]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  mockUseMetrics.mockReset();
});

// w9/049 (m86 residual): the Scaling page's Recent Metrics sections route their
// result through the shared MetricSection, so a FAILED query must render the
// distinct error card — never the "No data captured…" empty state (the
// error-vs-empty conflation that hid the w5/m71 wrong-identifier bug).
describe("ScalingRecentMetrics error-vs-empty", () => {
  it("renders the error card, not the empty state, when every query fails", async () => {
    renderPanel(() => errorResult());

    // Memory, CPU, and Total Instances sections each render MetricError.
    await screen.findAllByRole("alert");
    expect(screen.getAllByRole("alert")).toHaveLength(3);
    expect(
      screen.getAllByText("Couldn't load this metric").length,
    ).toBeGreaterThan(0);
    expect(
      screen.queryByText("No data captured in the past 48 hours"),
    ).not.toBeInTheDocument();
  });

  it("renders the error card only for the failed section, keeping the others' empty state", async () => {
    renderPanel((metric) =>
      metric === "instance_count" ? errorResult() : emptyResult(),
    );

    await screen.findByRole("alert");
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    // The healthy memory/cpu sections still read as genuinely empty.
    expect(
      screen.getAllByText("No data captured in the past 48 hours").length,
    ).toBeGreaterThan(0);
  });

  it("keeps the honest empty state (no error card) when the window is genuinely empty", async () => {
    renderPanel(() => emptyResult());

    await screen.findAllByText("No data captured in the past 48 hours");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(
      screen.getAllByText("No data captured in the past 48 hours").length,
    ).toBeGreaterThan(0);
  });
});

const points = (...values: number[]) =>
  values.map((value, i) => ({
    timestamp: `2026-08-22T0${i}:00:00Z`,
    value,
  }));
const withSeries = (...values: number[]): UseMetricsResult => ({
  ...emptyResult(),
  series: [
    {
      labels: { INSTANCE: "web-0" },
      unit: "percentage",
      points: points(...values),
    },
  ] as never,
});

// w4/192: a sleeping or suspended service has no current pod, so the current
// limit reads are empty — but the server-side percentages keep each pod's own
// limit history. The card must chart those, not call the service limitless,
// and say "no limit" only for a running service that has none (w5/m125).
describe("ScalingRecentMetrics utilization empty states", () => {
  it("charts the server-side percentages when the current limit is empty", async () => {
    renderPanel(
      (metric, percentage) => {
        if (metric === "memory_limit" || metric === "cpu_limit")
          return emptyResult();
        if (metric === "memory" || metric === "cpu") {
          return percentage
            ? withSeries(0.5, 0.7)
            : withSeries(2_000_000, 3_000_000);
        }
        return emptyResult();
      },
      { runsInstances: false },
    );

    // Memory and CPU each draw their averaged line.
    expect(await screen.findAllByRole("img")).toHaveLength(2);
    expect(
      screen.queryByText("No limit configured — percentage is undefined"),
    ).toBeNull();
    // Only Total Instances, which has no points here, is empty.
    expect(
      screen.getAllByText("No data captured in the past 48 hours"),
    ).toHaveLength(1);
  });

  it("never calls a sleeping service limitless when its percentages did not survive", async () => {
    renderPanel(
      (metric, percentage) =>
        (metric === "memory" || metric === "cpu") && !percentage
          ? withSeries(2_000_000)
          : emptyResult(),
      { runsInstances: false },
    );
    expect(
      await screen.findAllByText(
        "Percentages unavailable — no trustworthy limit for this window",
      ),
    ).toHaveLength(2);
    expect(
      screen.queryByText("No limit configured — percentage is undefined"),
    ).toBeNull();
  });

  it("says no limit only for a running service with usage but neither percentages nor a limit", async () => {
    renderPanel((metric, percentage) =>
      (metric === "memory" || metric === "cpu") && !percentage
        ? withSeries(2_000_000)
        : emptyResult(),
    );
    expect(
      await screen.findAllByText(
        "No limit configured — percentage is undefined",
      ),
    ).toHaveLength(2);
  });

  it("says percentages are unavailable when a running service has a limit but none survived", async () => {
    renderPanel((metric, percentage) => {
      if (metric === "memory_limit") return withSeries(536_870_912);
      if (metric === "cpu_limit") return withSeries(0.5);
      return (metric === "memory" || metric === "cpu") && !percentage
        ? withSeries(2_000_000)
        : emptyResult();
    });
    expect(
      await screen.findAllByText(
        "Percentages unavailable — no trustworthy limit for this window",
      ),
    ).toHaveLength(2);
  });
});

// w6/232: Recent Metrics on the Compute page overlays configured CPU/memory
// autoscaling targets onto the 48h utilization charts, matching the Metrics
// tab's dashed reference line and Target label.
describe("ScalingRecentMetrics autoscaling target overlays (w6/232)", () => {
  function sectionFor(title: string): HTMLElement {
    const heading = screen.getByText(title);
    return heading.parentElement!.parentElement!;
  }

  function dashedReferenceLines(container: HTMLElement) {
    return container.querySelectorAll('svg line[stroke-dasharray="4 3"]');
  }

  it("queries cpu_target and memory_target over the shared 48h window", async () => {
    renderPanel(() => emptyResult());

    await screen.findByText("Average Memory Utilization");

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "app",
      "memory_target",
      PAST_48_HOURS,
    );
    expect(mockUseMetrics).toHaveBeenCalledWith(
      "app",
      "cpu_target",
      PAST_48_HOURS,
    );
  });

  it("renders dashed target reference lines and Target labels when both criteria are enabled", async () => {
    renderPanel((metric, percentage) => {
      if (metric === "memory" && percentage) return withSeries(45, 55);
      if (metric === "memory") return withSeries(200_000_000, 250_000_000);
      if (metric === "memory_limit") return withSeries(536_870_912);
      if (metric === "memory_target") return withSeries(80);
      if (metric === "cpu" && percentage) return withSeries(35, 50);
      if (metric === "cpu") return withSeries(0.2, 0.3);
      if (metric === "cpu_limit") return withSeries(0.5);
      if (metric === "cpu_target") return withSeries(75);
      return emptyResult();
    });

    expect(await screen.findByText("Target 80.0%")).toBeInTheDocument();
    expect(screen.getByText("Target 75.0%")).toBeInTheDocument();

    const memorySection = sectionFor("Average Memory Utilization");
    expect(within(memorySection).getByText("Target 80.0%")).toBeInTheDocument();
    expect(
      within(memorySection).getByText("Across all instances"),
    ).toBeInTheDocument();
    expect(dashedReferenceLines(memorySection)).toHaveLength(1);

    const cpuSection = sectionFor("Average CPU Utilization");
    expect(within(cpuSection).getByText("Target 75.0%")).toBeInTheDocument();
    expect(
      within(cpuSection).getByText("Across all instances"),
    ).toBeInTheDocument();
    expect(dashedReferenceLines(cpuSection)).toHaveLength(1);
  });

  it("renders a target line and label only for the enabled criterion when the other is disabled", async () => {
    renderPanel((metric, percentage) => {
      if (metric === "memory" && percentage) return withSeries(45, 55);
      if (metric === "memory") return withSeries(200_000_000, 250_000_000);
      if (metric === "memory_limit") return withSeries(536_870_912);
      if (metric === "cpu" && percentage) return withSeries(40, 50);
      if (metric === "cpu") return withSeries(0.2, 0.3);
      if (metric === "cpu_limit") return withSeries(0.5);
      if (metric === "cpu_target") return withSeries(70);
      return emptyResult(); // memory_target omitted when memory criterion is disabled
    });

    expect(await screen.findByText("Target 70.0%")).toBeInTheDocument();

    const cpuSection = sectionFor("Average CPU Utilization");
    expect(within(cpuSection).getByText("Target 70.0%")).toBeInTheDocument();
    expect(dashedReferenceLines(cpuSection)).toHaveLength(1);

    const memorySection = sectionFor("Average Memory Utilization");
    expect(within(memorySection).queryByText(/^Target/)).toBeNull();
    expect(dashedReferenceLines(memorySection)).toHaveLength(0);
  });

  it("renders no target line or target label when autoscaling is off", async () => {
    renderPanel((metric, percentage) => {
      if (metric === "memory" && percentage) return withSeries(45, 55);
      if (metric === "memory") return withSeries(200_000_000, 250_000_000);
      if (metric === "memory_limit") return withSeries(536_870_912);
      if (metric === "cpu" && percentage) return withSeries(40, 50);
      if (metric === "cpu") return withSeries(0.2, 0.3);
      if (metric === "cpu_limit") return withSeries(0.5);
      return emptyResult(); // cpu_target and memory_target both omitted
    });

    expect(await screen.findAllByRole("img")).toHaveLength(2);
    expect(screen.queryByText(/^Target/)).toBeNull();
    expect(
      dashedReferenceLines(sectionFor("Average Memory Utilization")),
    ).toHaveLength(0);
    expect(
      dashedReferenceLines(sectionFor("Average CPU Utilization")),
    ).toHaveLength(0);
  });

  it("still renders target lines over 48h history when instances are not running", async () => {
    renderPanel(
      (metric, percentage) => {
        if (metric === "cpu" && percentage) return withSeries(40, 60);
        if (metric === "cpu") return withSeries(0.2, 0.3);
        if (metric === "cpu_target") return withSeries(70);
        return emptyResult();
      },
      { runsInstances: false },
    );

    expect(await screen.findByText("Target 70.0%")).toBeInTheDocument();
    const cpuSection = sectionFor("Average CPU Utilization");
    expect(dashedReferenceLines(cpuSection)).toHaveLength(1);
  });
});

// w37/005: a drag across a Recent Metrics chart zooms the card, as Render's
// Scaling page does (`Bt("2d")` with `onSelectRange`): the range is the
// card's own, not the URL's, its note names the zoomed window, and "Reset
// zoom" shows only while zoomed and returns to the past 48 hours.
describe("ScalingRecentMetrics zoom (w37/005)", () => {
  // The samples' hour, the span a drag across the whole plot selects.
  const ZOOM = {
    startTime: "2026-08-22T00:00:00.000Z",
    endTime: "2026-08-22T01:00:00.000Z",
    resolutionSeconds: 30,
    pollIntervalMs: 0,
  };
  // The zoom as the card names it, to the minute, with the plain spaces a
  // text query reads Intl's thin ones as.
  const zoomed = formatTimeWindow(
    ZOOM.startTime,
    ZOOM.endTime,
    "en",
    "minute",
  )!.replace(/\s+/g, " ");

  const charted = (metric: MetricId, percentage: boolean) =>
    (metric === "memory" || metric === "cpu") && percentage
      ? withSeries(40, 60)
      : metric === "instance_count"
        ? withSeries(1, 2)
        : emptyResult();

  async function dragAcrossFirstChart() {
    const [svg] = await screen.findAllByRole("img", { name: /^Line chart/ });
    dragAcrossChart(measureChart(svg), CHART_PLOT_RIGHT, 0);
  }

  /** The window the card last read `metric`'s usage over. */
  const lastRead = (metric: MetricId) =>
    mockUseMetrics.mock.calls.filter(([, m]) => m === metric).at(-1)?.[2];

  it("reads the past 48 hours with no Reset zoom until a drag", async () => {
    renderPanel(charted);

    expect(
      await screen.findByText(/Showing metrics for the past 48 hours\./),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Reset zoom" })).toBeNull();
    expect(lastRead("instance_count")).toEqual(PAST_48_HOURS);
  });

  it("zooms every read to the dragged window, names it, and leaves the URL alone", async () => {
    const router = renderPanel(charted);
    await dragAcrossFirstChart();

    expect(
      await screen.findByRole("button", { name: "Reset zoom" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(`Showing metrics for ${zoomed}.`, { exact: false }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/the past 48 hours/)).toBeNull();
    for (const metric of ["memory", "cpu", "instance_count"] as const) {
      expect(lastRead(metric)).toMatchObject(ZOOM);
    }
    expect(router.state.location.href).toBe("/");
    expect(router.history.length).toBe(1);
  });

  it("says the zoomed window is empty, not the past 48 hours", async () => {
    renderPanel((metric, percentage) =>
      metric === "memory" && percentage ? withSeries(40, 60) : emptyResult(),
    );
    await dragAcrossFirstChart();

    await screen.findByRole("button", { name: "Reset zoom" });
    expect(screen.getAllByText(`No data captured ${zoomed}`)).toHaveLength(2);
    expect(screen.queryByText(/No data captured in the past/)).toBeNull();
  });

  it("returns to the past 48 hours on Reset zoom, which then hides", async () => {
    const user = userEvent.setup();
    renderPanel(charted);
    await dragAcrossFirstChart();

    await user.click(await screen.findByRole("button", { name: "Reset zoom" }));

    expect(screen.queryByRole("button", { name: "Reset zoom" })).toBeNull();
    expect(
      screen.getByText(/Showing metrics for the past 48 hours\./),
    ).toBeInTheDocument();
    expect(lastRead("instance_count")).toEqual(PAST_48_HOURS);
  });
});
