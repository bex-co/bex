import { describe, it, expect, vi, beforeEach } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { DiskRecentMetrics } from "../disk-recent-metrics";
import { useDatastoreMetrics } from "@/features/metrics/hooks/use-datastore-metrics";
import { seriesHue } from "@/features/metrics/components/chart-layout";
import type { DatastoreMetricId } from "@/features/metrics/types";
import type { UseMetricsResult } from "@/features/metrics/hooks/use-metrics";
import {
  CHART_PLOT_RIGHT,
  dragAcrossChart,
  measureChart,
} from "@/test/chart-drag";

vi.mock("@/features/metrics/hooks/use-datastore-metrics", () => ({
  useDatastoreMetrics: vi.fn(),
}));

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

const mockUseDatastoreMetrics = vi.mocked(useDatastoreMetrics);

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

const T0 = Date.parse("2026-08-22T00:00:00.000Z");
const HOUR = 60 * 60 * 1000;

function diskSeries(
  values: number[],
  instance = "srv-disk-0",
): UseMetricsResult {
  return {
    ...emptyResult(),
    series: [
      {
        labels: { INSTANCE: instance },
        unit: "bytes",
        points: values.map((value, i) => ({
          timestamp: new Date(T0 + i * HOUR).toISOString(),
          value,
        })),
      },
    ],
  };
}

function renderCard(
  impl: (metric: DatastoreMetricId) => UseMetricsResult,
  { sizeGB = 10, initialUrl = "/services/srv-disk/disk" } = {},
) {
  mockUseDatastoreMetrics.mockImplementation(
    (_kind, _resource, metric: DatastoreMetricId) => impl(metric),
  );
  const rootRoute = createRootRoute();
  const diskRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId/disk",
    component: () => (
      <DiskRecentMetrics serviceId="srv-disk" sizeGB={sizeGB} />
    ),
  });
  const metricsRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId/metrics",
    component: () => <div>metrics page</div>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([diskRoute, metricsRoute]),
    history: createMemoryHistory({ initialEntries: [initialUrl] }),
    context: { client: {} as never, session: null },
  });
  const view = render(<RouterProvider router={router} />);
  return { router, ...view };
}

beforeEach(() => {
  mockUseDatastoreMetrics.mockReset();
});

// w37/018: Render's Disk page Recent Metrics card (`Ave` in `index-*.js`) is
// one Disk Usage chart over the card's own 48 hours, with Render's note, Size
// N GB, no range picker, and no Reset zoom.
describe("DiskRecentMetrics (w37/018)", () => {
  it("renders Render's card title, 48-hour note, View all metrics link, Size label, and Disk Usage alone", async () => {
    const gib = 1024 ** 3;
    const { container } = renderCard((metric) => {
      if (metric === "disk") return diskSeries([2 * gib, 4 * gib]);
      if (metric === "disk_capacity") return diskSeries([10 * gib]);
      return emptyResult();
    });

    expect(
      await screen.findByRole("heading", { level: 2, name: "Recent Metrics" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Showing metrics for the past 48 hours\./),
    ).toBeInTheDocument();
    const viewAll = screen.getByRole("link", { name: "View all metrics." });
    expect(viewAll).toHaveAttribute("href", "/services/srv-disk/metrics");

    expect(screen.getByText("Disk Usage")).toBeInTheDocument();
    expect(screen.getByText("Size").parentElement).toHaveTextContent(
      "Size 10 GB",
    );

    // No range picker, no Reset zoom, no Disk Activity or Disk Operations,
    // and none of bex's old billing prose or Capacity duplicate.
    expect(screen.queryByRole("combobox", { name: "Time range" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Reset zoom" })).toBeNull();
    expect(screen.queryByText("Disk Activity")).toBeNull();
    expect(screen.queryByText("Disk Operations")).toBeNull();
    expect(screen.queryByText(/Bytes written to the mounted volume/)).toBeNull();
    expect(screen.queryByText(/^Provisioned /)).toBeNull();
    expect(screen.queryByText(/^Capacity /)).toBeNull();

    // Queries only disk and disk_capacity over the fixed 48-hour window.
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "service",
      "srv-disk",
      "disk",
      PAST_48_HOURS,
    );
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "service",
      "srv-disk",
      "disk_capacity",
      PAST_48_HOURS,
    );
    const metrics = new Set(mockUseDatastoreMetrics.mock.calls.map((c) => c[2]));
    expect(metrics).toEqual(new Set(["disk", "disk_capacity"]));

    // Keys each Disk Usage line by its INSTANCE label, as Render does.
    const stroke = container
      .querySelector('svg path[fill="none"]')
      ?.getAttribute("stroke");
    expect(stroke).toBe(seriesHue("srv-disk-0"));
    // Draws the capacity reference line when usage is close enough to capacity.
    expect(
      container.querySelectorAll('svg line[stroke-dasharray="4 3"]'),
    ).toHaveLength(1);
  });

  it("shows Render's 48-hour empty state with a clock icon when no usage is captured", async () => {
    const { container } = renderCard(() => emptyResult());

    expect(
      await screen.findByText("No data captured in the past 48 hours"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(container.querySelector("svg.lucide-clock")).toBeInTheDocument();
  });

  it("shows the error card, not the empty state, when the disk query fails", async () => {
    renderCard((metric) =>
      metric === "disk"
        ? { ...emptyResult(), error: new Error("boom") }
        : emptyResult(),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't load this metric",
    );
    expect(
      screen.queryByText("No data captured in the past 48 hours"),
    ).toBeNull();
  });

  it("zooms only the chart's own view on a drag without touching the URL or showing Reset zoom, and resets on double-click", async () => {
    const gib = 1024 ** 3;
    const { router, container } = renderCard((metric) => {
      if (metric === "disk") {
        // Five hourly samples spanning [T0, T0 + 4h].
        return diskSeries([1 * gib, 2 * gib, 3 * gib, 4 * gib, 5 * gib]);
      }
      if (metric === "disk_capacity") return diskSeries([10 * gib]);
      return emptyResult();
    });

    const svg = await screen.findByRole("img", {
      name: "Line chart with 5 data points",
    });
    const callsBeforeDrag = mockUseDatastoreMetrics.mock.calls.length;
    const gridline = container.querySelector("svg line[x1][x2]")!;
    const left = Number(gridline.getAttribute("x1"));
    const span = CHART_PLOT_RIGHT - left;

    // Drag across the middle half [25%, 75%] => [T0 + 1h, T0 + 3h] (3 points).
    dragAcrossChart(measureChart(svg), left + span * 0.25, left + span * 0.75);

    expect(
      screen.getByRole("img", { name: "Line chart with 3 data points" }),
    ).toBeInTheDocument();
    expect(container.querySelector("svg clipPath")).toBeInTheDocument();

    // URL, history, card note, Reset zoom, and the 48-hour query stay untouched.
    expect(router.state.location.href).toBe("/services/srv-disk/disk");
    expect(router.history.length).toBe(1);
    expect(
      screen.getByText(/Showing metrics for the past 48 hours\./),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Reset zoom" })).toBeNull();
    for (const call of mockUseDatastoreMetrics.mock.calls.slice(
      callsBeforeDrag,
    )) {
      expect(call[3]).toEqual(PAST_48_HOURS);
    }

    // Double-clicking the chart resets the zoomed view back to all 5 points.
    fireEvent.doubleClick(svg);
    expect(
      screen.getByRole("img", { name: "Line chart with 5 data points" }),
    ).toBeInTheDocument();
    expect(container.querySelector("svg clipPath")).toBeNull();
  });
});
