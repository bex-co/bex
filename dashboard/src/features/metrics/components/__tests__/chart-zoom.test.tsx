import { describe, it, expect, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { SvgLineChart } from "../svg-line-chart";
import { SvgBarChart } from "../svg-bar-chart";
import {
  ChartZoomContext,
  type ChartZoom,
} from "@/features/metrics/hooks/use-chart-zoom";
import {
  ChartEventSelectionContext,
  type ChartEventSelection,
} from "@/features/metrics/hooks/use-chart-event-selection";
import type { ChartInstanceActions } from "../chart-instance-menu";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";
import {
  CHART_PLOT_RIGHT as PLOT_RIGHT,
  dragAcrossChart as drag,
  measureChart as measure,
  moveOverChart as moveTo,
  pressChart as press,
  releaseChart as release,
} from "@/test/chart-drag";

// w37/m925: a Metrics chart zooms the page, as Render's: a mouse drag across
// the plot, or a click on an event cluster's count badge.

const T0 = Date.parse("2026-07-06T09:00:00Z");
const POINTS = [0, 30_000, 60_000].map((dt, i) => ({
  timestamp: new Date(T0 + dt).toISOString(),
  value: [1, 2, 1.5][i],
}));
const SERIES = [{ points: POINTS, color: "var(--chart-1)", label: "srv-1-a" }];

const ACTIONS: ChartInstanceActions = {
  shell: () => ({ href: null }),
  logsHref: (id) => `/services/srv-1/logs?instance=${id}`,
  isFiltered: () => false,
  onCopyId: () => {},
};
const SSH = { name: "SSH into instance" };

function zooming(zoom: ChartZoom, chart: ReactNode) {
  return render(<ChartZoomContext value={zoom}>{chart}</ChartZoomContext>);
}

describe("drag to zoom on a line chart", () => {
  it("zooms the page to the span dragged across, clamped to the plot", () => {
    const zoom = vi.fn();
    zooming(zoom, <SvgLineChart unit="cpu" series={SERIES} />);
    const svg = measure(screen.getByRole("img"));

    // From the plot's right edge to past its left: the whole sampled span.
    drag(svg, PLOT_RIGHT, 0);

    expect(zoom).toHaveBeenCalledTimes(1);
    expect(zoom).toHaveBeenCalledWith(T0 + 60_000, T0);
  });

  it("shades the span while the drag is in progress, and clears it on release", () => {
    zooming(vi.fn(), <SvgLineChart unit="cpu" series={SERIES} />);
    const svg = measure(screen.getByRole("img"));

    press(svg, 300);
    moveTo(svg, 400);
    const shade = screen.getByTestId("chart-zoom-selection");
    expect(shade).toHaveAttribute("x", "300");
    expect(shade).toHaveAttribute("width", "100");

    release(svg, 400);
    expect(screen.queryByTestId("chart-zoom-selection")).toBeNull();
  });

  it("keeps a click without movement: it opens the series' actions and zooms nothing", () => {
    const zoom = vi.fn();
    zooming(
      zoom,
      <SvgLineChart unit="cpu" series={SERIES} instanceActions={ACTIONS} />,
    );
    const svg = measure(screen.getByRole("img"));

    press(svg, 300);
    release(svg, 300);
    fireEvent.click(svg, { clientX: 300, clientY: 90 });

    expect(zoom).not.toHaveBeenCalled();
    expect(screen.queryByTestId("chart-zoom-selection")).toBeNull();
    expect(screen.getByRole("button", SSH)).toBeInTheDocument();
  });

  it("swallows the click that ends a drag, so it opens no series' actions", () => {
    const zoom = vi.fn();
    zooming(
      zoom,
      <SvgLineChart unit="cpu" series={SERIES} instanceActions={ACTIONS} />,
    );
    const svg = measure(screen.getByRole("img"));

    drag(svg, 200, 400);
    fireEvent.click(svg, { clientX: 400, clientY: 90 });

    expect(zoom).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", SSH)).toBeNull();
  });

  it("does not drag on a touch, a secondary button, or from the y-axis gutter", () => {
    const zoom = vi.fn();
    zooming(zoom, <SvgLineChart unit="cpu" series={SERIES} />);
    const svg = measure(screen.getByRole("img"));

    drag(svg, 200, 400, { pointerType: "touch" });
    drag(svg, 200, 400, { button: 2 });
    drag(svg, 2, 400);

    expect(zoom).not.toHaveBeenCalled();
  });

  it("ends a drag whose release it never saw instead of selecting on a bare move", () => {
    const zoom = vi.fn();
    zooming(zoom, <SvgLineChart unit="cpu" series={SERIES} />);
    const svg = measure(screen.getByRole("img"));

    press(svg, 200);
    moveTo(svg, 300, { buttons: 0 });
    expect(screen.queryByTestId("chart-zoom-selection")).toBeNull();
    release(svg, 400);

    expect(zoom).not.toHaveBeenCalled();
  });

  it("does not zoom on a page without one: a project's or a cron job's Metrics", () => {
    render(<SvgLineChart unit="cpu" series={SERIES} />);
    const svg = measure(screen.getByRole("img"));

    press(svg, 200);
    moveTo(svg, 400);
    expect(screen.queryByTestId("chart-zoom-selection")).toBeNull();
    release(svg, 400);
  });

  it("does not zoom a chart of a single sample time, which spans no time", () => {
    const zoom = vi.fn();
    zooming(
      zoom,
      <SvgLineChart
        unit="cpu"
        series={[{ points: POINTS.slice(0, 1), color: "var(--chart-1)" }]}
      />,
    );
    const svg = measure(screen.getByRole("img"));

    drag(svg, PLOT_RIGHT, 0);

    expect(zoom).not.toHaveBeenCalled();
  });
});

describe("drag to zoom on a bar chart", () => {
  it("zooms to the bars dragged across, each bar's slot half a step either side of its time", () => {
    const zoom = vi.fn();
    zooming(zoom, <SvgBarChart unit="count" series={SERIES} />);
    const svg = measure(screen.getByRole("img"));

    drag(svg, PLOT_RIGHT, 0);

    // Three bars 30 s apart: the plot reaches 15 s past each end bar.
    expect(zoom).toHaveBeenCalledWith(T0 + 75_000, T0 - 15_000);
  });

  it("keeps a click on a bar: it filters by the bar's series and zooms nothing", () => {
    const zoom = vi.fn();
    const onFilterSeries = vi.fn();
    zooming(
      zoom,
      <SvgBarChart
        unit="count"
        series={[{ ...SERIES[0], filterValue: "500" }]}
        onFilterSeries={onFilterSeries}
      />,
    );
    const svg = measure(screen.getByRole("group"));
    const bar = screen.getAllByRole("button")[1];

    press(bar, 300);
    release(bar, 300);
    fireEvent.click(bar);

    expect(onFilterSeries).toHaveBeenCalledWith("500");
    expect(zoom).not.toHaveBeenCalled();

    drag(svg, 200, 400);
    expect(zoom).toHaveBeenCalledTimes(1);
  });
});

describe("an event cluster's count badge", () => {
  // An hour across the plot: events a minute apart share one badge.
  const HOUR = [0, 30, 60].map((min, i) => ({
    timestamp: new Date(T0 + min * 60_000).toISOString(),
    value: [1, 2, 1.5][i],
  }));
  const HOUR_SERIES = [{ points: HOUR, color: "var(--chart-1)" }];
  const markers: ChartEventMarker[] = [
    {
      id: "evt-1",
      time: T0 + 20 * 60_000,
      kind: "start",
      labelKey: "metrics.eventDeployStarted",
    },
    {
      id: "evt-2",
      time: T0 + 21 * 60_000,
      kind: "success",
      labelKey: "metrics.eventDeployLive",
    },
  ];
  // Render pads a cluster spanning under 5 minutes by 10 s each side.
  const WINDOW = [T0 + 20 * 60_000 - 10_000, T0 + 21 * 60_000 + 10_000];

  it("zooms the page to the cluster's events, padded as Render pads them", async () => {
    const zoom = vi.fn();
    zooming(
      zoom,
      <SvgLineChart
        unit="cpu"
        series={HOUR_SERIES}
        markers={markers}
        markersServiceId="srv-1"
      />,
    );

    const badge = screen.getByRole("button", { name: "Zoom to 2 events" });
    expect(badge).toHaveTextContent("2");
    await userEvent.click(badge);

    expect(zoom).toHaveBeenCalledWith(...WINDOW);
  });

  it("zooms from the keyboard too, and says so in its tooltip as Render's does", async () => {
    const zoom = vi.fn();
    zooming(
      zoom,
      <SvgBarChart
        unit="count"
        series={HOUR_SERIES}
        markers={markers}
        markersServiceId="srv-1"
      />,
    );

    await userEvent.tab();
    const badge = screen.getByRole("button", { name: "Zoom to 2 events" });
    expect(badge).toHaveFocus();
    expect(screen.getByText("Click to view 2 events")).toBeInTheDocument();
    await userEvent.keyboard("{Enter}");

    expect(zoom).toHaveBeenCalledWith(...WINDOW);
  });
});

// w37/006: a single event's badge selects its event in the page's event
// timeline, as Render's: a toggle, pressed while its event is selected.
describe("a single event's badge", () => {
  const HOUR = [0, 30, 60].map((min, i) => ({
    timestamp: new Date(T0 + min * 60_000).toISOString(),
    value: [1, 2, 1.5][i],
  }));
  const HOUR_SERIES = [{ points: HOUR, color: "var(--chart-1)" }];
  const live: ChartEventMarker = {
    id: "evt-live",
    time: T0 + 20 * 60_000,
    kind: "success",
    labelKey: "metrics.eventDeployLive",
    deployId: "dep-1",
  };
  const restart: ChartEventMarker = {
    id: "evt-restart",
    time: T0 + 45 * 60_000,
    kind: "info",
    labelKey: "metrics.eventServerRestarted",
  };

  function selecting(selection: ChartEventSelection) {
    return render(
      <ChartEventSelectionContext value={selection}>
        <SvgLineChart
          unit="cpu"
          series={HOUR_SERIES}
          markers={[live, restart]}
          markersServiceId="srv-1"
        />
      </ChartEventSelectionContext>,
    );
  }

  it("selects its event on a click, and says so in its tooltip as Render's does", async () => {
    const onToggle = vi.fn();
    selecting({ selectedTime: undefined, onToggle });

    const badge = screen.getByRole("button", { name: "Deploy live" });
    expect(badge).toHaveAttribute("aria-pressed", "false");
    act(() => badge.focus());
    expect(screen.getByText("Click to view event details")).toBeVisible();
    await userEvent.click(badge);

    expect(onToggle).toHaveBeenCalledWith(live);
    // It opens the timeline in place of the deploy's page.
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("is pressed while its event is selected, and deselects it from the keyboard", async () => {
    const onToggle = vi.fn();
    selecting({ selectedTime: live.time, onToggle });

    const badge = screen.getByRole("button", { name: "Deploy live" });
    expect(badge).toHaveAttribute("aria-pressed", "true");
    expect(
      screen.getByRole("button", { name: "Server restarted" }),
    ).toHaveAttribute("aria-pressed", "false");
    await userEvent.tab();
    expect(badge).toHaveFocus();
    expect(screen.getByText("Click to deselect")).toBeVisible();
    await userEvent.keyboard("{Enter}");

    expect(onToggle).toHaveBeenCalledWith(live);
  });

  it("selects nothing on a page without a selection: it shows its event", () => {
    render(
      <SvgLineChart
        unit="cpu"
        series={HOUR_SERIES}
        markers={[live]}
        markersServiceId="srv-1"
      />,
    );

    const badge = screen.getByRole("img", { name: "Deploy live" });
    act(() => badge.focus());
    expect(screen.getAllByText("Deploy live")[0]).toBeVisible();
    expect(screen.queryByText("Click to view event details")).toBeNull();
    expect(screen.queryByRole("button", { name: "Deploy live" })).toBeNull();
  });
});
