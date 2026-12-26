import { afterEach, describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { SvgLineChart, EmptyChart, ChartLegend } from "../svg-line-chart";
import type { ChartInstanceActions } from "../chart-instance-menu";
import type { ChartEventMarker } from "@/features/metrics/lib/chart-events";
import { measureChart } from "@/test/chart-drag";

// Counts the time axis's renders: it draws with the chart's other still
// layers, so a render of it is a render of them.
const axisRenders = vi.hoisted(() => ({ count: 0 }));
vi.mock("../chart-time-axis", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../chart-time-axis")>();
  return {
    ...actual,
    ChartTimeAxis: (props: ComponentProps<typeof actual.ChartTimeAxis>) => {
      axisRenders.count++;
      return <actual.ChartTimeAxis {...props} />;
    },
  };
});

const POINTS = [
  { timestamp: "2026-07-06T09:00:00Z", value: 1 },
  { timestamp: "2026-07-06T09:00:30Z", value: 2 },
  { timestamp: "2026-07-06T09:01:00Z", value: 1.5 },
];

describe("SvgLineChart", () => {
  it("renders a line for each point and labels the chart with the count", () => {
    render(
      <SvgLineChart
        unit="cpu"
        series={[{ points: POINTS, color: "var(--chart-1)" }]}
      />,
    );
    expect(
      screen.getByRole("img", { name: /3 data points/ }),
    ).toBeInTheDocument();
  });

  it("counts each distinct sample time once across multiple series", () => {
    render(
      <SvgLineChart
        unit="cpu"
        series={[
          { points: POINTS, color: "var(--chart-1)", label: "a" },
          { points: POINTS.slice(1), color: "var(--chart-2)", label: "b" },
        ]}
      />,
    );
    // 3 distinct times, even though series b contributes only 2 of them.
    expect(
      screen.getByRole("img", { name: /3 data points/ }),
    ).toBeInTheDocument();
  });

  it("renders the empty state instead of a chart when there are no points", () => {
    render(<SvgLineChart unit="cpu" series={[]} />);
    expect(screen.getByText("No data in range")).toBeInTheDocument();
    expect(screen.queryByRole("img")).not.toBeInTheDocument();
  });
});

// w4/296: the captured lightly-used CPU Percentage samples.
describe("SvgLineChart small positive values", () => {
  const SMALL = [
    { timestamp: "2026-10-14T06:40:00Z", value: 0.07821397872822744 },
    { timestamp: "2026-10-14T06:40:30Z", value: 0.2505198684260272 },
  ];

  it("labels distinct axis ticks and a positive ArrowRight tooltip", () => {
    const { container } = render(
      <SvgLineChart
        unit="percentage"
        series={[{ points: SMALL, color: "var(--chart-1)" }]}
      />,
    );
    const ticks = Array.from(container.querySelectorAll("svg text")).map(
      (t) => t.textContent,
    );
    // One precision for the whole axis (w3-routine/244), none of it zero.
    expect(ticks).toEqual(["0.0%", "0.1%", "0.3%"]);

    fireEvent.keyDown(screen.getByRole("img"), { key: "ArrowRight" });
    expect(screen.getByText("0.0782%")).toBeInTheDocument();
  });
});

// w3-routine/237: an hourly chart (Outbound Bandwidth) holds one sample on
// Last hour and in a service's first hours. It spans the selected range,
// and a series of one sample, which no line strokes, draws as a dot.
describe("SvgLineChart over a selected range, with lone samples", () => {
  const HOUR = 3_600_000;
  const T0 = Date.parse("2026-12-09T16:00:00Z");
  const at = (ms: number) => new Date(ms).toISOString();
  const TWELVE_HOURS = [T0, T0 + 12 * HOUR] as const;

  /** The plot's left and right edges: the gridlines' ends. */
  function plotEdges(container: HTMLElement) {
    const grid = container.querySelector("svg g > line")!;
    return {
      left: Number(grid.getAttribute("x1")),
      right: Number(grid.getAttribute("x2")),
    };
  }
  const dots = (container: HTMLElement) =>
    Array.from(container.querySelectorAll("svg circle"), (c) => ({
      cx: Number(c.getAttribute("cx")),
      fill: c.getAttribute("fill"),
    }));
  const strokedPaths = (container: HTMLElement) =>
    Array.from(container.querySelectorAll("svg path")).filter(
      (p) => p.getAttribute("fill") === "none",
    );

  afterEach(() => vi.restoreAllMocks());

  it("dots a lone sample at its own time, ticks time across the range, and marks an event at its own time", () => {
    // Measured, so the time axis draws (unmeasured it waits for the browser).
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockReturnValue(
      DOMRect.fromRect({ width: 600, height: 180 }),
    );
    const markers: ChartEventMarker[] = [
      {
        id: "evt-1",
        time: T0 + 10 * HOUR,
        kind: "success",
        labelKey: "metrics.eventDeployLive",
      },
    ];
    const { container } = render(
      <SvgLineChart
        unit="bytes"
        series={[
          {
            points: [{ timestamp: at(T0 + 9 * HOUR), value: 4267 }],
            color: "var(--series-4)",
          },
        ]}
        domain={TWELVE_HOURS}
        markers={markers}
      />,
    );
    const { left, right } = plotEdges(container);
    const xAt = (hours: number) => left + (hours / 12) * (right - left);

    expect(dots(container)).toEqual([
      { cx: expect.closeTo(xAt(9), 6), fill: "var(--series-4)" },
    ]);
    expect(strokedPaths(container)).toHaveLength(0);

    const timeTicks = Array.from(
      container.querySelectorAll('svg text[text-anchor="middle"]'),
      (t) => Number(t.getAttribute("x")),
    );
    expect(timeTicks.length).toBeGreaterThanOrEqual(3);
    expect(Math.min(...timeTicks)).toBeLessThan(xAt(3));
    expect(Math.max(...timeTicks)).toBeGreaterThan(xAt(9));

    const eventLine = container.querySelector(
      'svg line[stroke-dasharray="3 3"]',
    )!;
    expect(Number(eventLine.getAttribute("x1"))).toBeCloseTo(xAt(10), 6);
  });

  it("keeps a sample stamped before the range's start on the plot, at its left edge", () => {
    // Last 30 minutes at 04:03: the 03:00 hour's sample opened before it.
    const end = Date.parse("2026-12-10T04:03:00Z");
    const { container } = render(
      <SvgLineChart
        unit="bytes"
        series={[
          {
            points: [{ timestamp: "2026-12-10T03:00:00Z", value: 1 }],
            color: "var(--series-4)",
          },
        ]}
        domain={[end - 30 * 60_000, end]}
      />,
    );
    expect(dots(container)).toEqual([
      { cx: plotEdges(container).left, fill: "var(--series-4)" },
    ]);
  });

  it("dots each of several one-sample series in its own hue", () => {
    const sample = (value: number) => [{ timestamp: at(T0 + 9 * HOUR), value }];
    const { container } = render(
      <SvgLineChart
        unit="bytes"
        series={[
          { points: sample(4267), color: "var(--series-4)" },
          { points: sample(0), color: "var(--series-8)" },
          { points: sample(0), color: "var(--series-12)" },
        ]}
        domain={TWELVE_HOURS}
      />,
    );
    expect(dots(container).map((d) => d.fill)).toEqual([
      "var(--series-4)",
      "var(--series-8)",
      "var(--series-12)",
    ]);
  });

  it("strokes a series of several samples as a line, with no dots", () => {
    const { container } = render(
      <SvgLineChart
        unit="cpu"
        series={[
          { points: POINTS, color: "var(--chart-1)" },
          { points: POINTS.slice(1), color: "var(--chart-2)" },
        ]}
      />,
    );
    expect(
      strokedPaths(container).map((p) => p.getAttribute("stroke")),
    ).toEqual(["var(--chart-1)", "var(--chart-2)"]);
    expect(dots(container)).toEqual([]);
  });

  it("spans the data alone without a range, or with one that is not a time", () => {
    for (const domain of [undefined, [NaN, NaN] as const]) {
      const { container, unmount } = render(
        <SvgLineChart
          unit="cpu"
          series={[{ points: POINTS, color: "var(--chart-1)" }]}
          domain={domain}
        />,
      );
      const { left, right } = plotEdges(container);
      const xs = Array.from(
        strokedPaths(container)[0]
          .getAttribute("d")!
          .matchAll(/[ML]([\d.]+),/g),
        (m) => Number(m[1]),
      );
      expect(xs).toEqual([left, (left + right) / 2, right]);
      unmount();
    }
  });
});

describe("EmptyChart", () => {
  it("renders the 'no data' message at the given height", () => {
    const { container } = render(<EmptyChart height={120} />);
    expect(screen.getByText("No data in range")).toBeInTheDocument();
    expect(container.firstChild).toHaveStyle({ height: "120px" });
  });

  it("renders a custom message (the no-limit percentage state)", () => {
    render(<EmptyChart message="No limit configured" />);
    expect(screen.getByText("No limit configured")).toBeInTheDocument();
  });
});

describe("ChartLegend", () => {
  // w2/100: Render's bar chart legend draws every series, one alone too: a
  // dot in its hue, and its name when it has one.
  const items = (container: HTMLElement) =>
    Array.from(container.querySelectorAll(".mt-1 > span")).map((item) => ({
      name: item.textContent,
      dot: (item.firstElementChild as HTMLElement).style.backgroundColor,
    }));

  // w2/103: Render's legend lists `[...data].reverse()`, the top of the stack
  // first, as the bar chart stacks the first series at the bottom.
  it("draws a dot in each series' hue and names each named series, the top of the stack first", () => {
    const { container } = render(
      <ChartLegend
        entries={[
          { color: "red", label: "web-a" },
          { color: "blue", label: "web-b" },
          { color: "green" },
        ]}
      />,
    );
    expect(items(container)).toEqual([
      { name: "", dot: "green" },
      { name: "web-b", dot: "blue" },
      { name: "web-a", dot: "red" },
    ]);
  });

  // w2/103: Render's service page passes the legend its own name formatter,
  // so a status code reads bare there and with its reason phrase in the
  // tooltip.
  it("names a series by its legend name when it has one", () => {
    const { container } = render(
      <ChartLegend
        entries={[
          {
            color: "red",
            label: "503 Service Unavailable",
            legendLabel: "503",
          },
        ]}
      />,
    );
    expect(items(container)).toEqual([{ name: "503", dot: "red" }]);
  });

  // w2/103: Render's legend shows 25 entries (`Kr`), then "Show N more",
  // which shows the rest and turns into "Show less".
  it("shows 25 entries, then a link that shows the rest and hides them again", async () => {
    const user = userEvent.setup();
    const entries = Array.from({ length: 28 }, (_, i) => ({
      color: `rgb(${i}, 0, 0)`,
      label: `s${i}`,
    }));
    const { container, rerender } = render(<ChartLegend entries={entries} />);
    const names = () => items(container).map((item) => item.name);
    const top25 = Array.from({ length: 25 }, (_, i) => `s${27 - i}`);
    expect(names()).toEqual(top25);

    const more = screen.getByRole("button", { name: "Show 3 more" });
    expect(more).toHaveClass("has-[>svg]:px-0");
    expect(more).toHaveAttribute("aria-expanded", "false");
    expect(more).toHaveAttribute(
      "aria-controls",
      container.querySelector(".mt-1")!.id,
    );
    await user.click(more);
    expect(names()).toEqual([...top25, "s2", "s1", "s0"]);

    const less = screen.getByRole("button", { name: "Show less" });
    expect(less).toHaveAttribute("aria-expanded", "true");
    await user.click(less);
    expect(names()).toEqual(top25);

    // Exactly 25 fit with no link.
    rerender(<ChartLegend entries={entries.slice(0, 25)} />);
    expect(items(container)).toHaveLength(25);
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("draws a single series, and nothing for a chart with none", () => {
    const { container, rerender } = render(
      <ChartLegend entries={[{ color: "red", label: "Total requests" }]} />,
    );
    expect(items(container)).toEqual([{ name: "Total requests", dot: "red" }]);

    rerender(<ChartLegend entries={[]} />);
    expect(container).toBeEmptyDOMElement();
  });
});

describe("SvgLineChart instance actions (w4/717)", () => {
  const actions = (running: string[]): ChartInstanceActions => ({
    shell: (id) => ({
      href: running.includes(id)
        ? `/services/srv-a/shell?instance=${id}`
        : null,
    }),
    logsHref: (id) => `/services/srv-a/logs?instance=${id}`,
    isFiltered: () => false,
    onToggleFilter: vi.fn(),
    onCopyId: vi.fn(),
  });

  it("shows Render's hover hint, opens the action card on keyboard navigation, and closes on Escape", async () => {
    const user = userEvent.setup();
    render(
      <SvgLineChart
        unit="cpu"
        series={[
          { points: POINTS, color: "var(--chart-1)", label: "inst-up" },
          { points: POINTS, color: "var(--chart-2)", label: "inst-gone" },
        ]}
        instanceActions={actions(["inst-up"])}
      />,
    );

    const chart = screen.getByRole("img");
    fireEvent.keyDown(chart, { key: "ArrowRight" });
    expect(screen.getByText("View actions for inst-up")).toBeInTheDocument();

    // ArrowDown moves selection to the second (stopped) instance in the frame.
    fireEvent.keyDown(chart, { key: "ArrowDown" });
    expect(screen.getByText("View actions for inst-gone")).toBeInTheDocument();

    // Enter opens the floating card with SSH disabled for the stopped instance.
    fireEvent.keyDown(chart, { key: "Enter" });
    const sshButton = screen.getByRole("button", { name: "SSH into instance" });
    expect(sshButton).toBeDisabled();
    expect(sshButton).toHaveAccessibleDescription(
      "You can only SSH into running instances. This one is not available.",
    );

    await user.keyboard("{Escape}");
    expect(
      screen.queryByRole("button", { name: "SSH into instance" }),
    ).not.toBeInTheDocument();
  });

  // Render heads the card with the instance's slug; a label that starts with
  // the service id would truncate to what every instance shares.
  it("heads the action card with the instance's slug", () => {
    const id = "srv-d9dd16roviqs738quds0-klmnopqrstuv01234567";
    render(
      <SvgLineChart
        unit="cpu"
        series={[
          { points: POINTS, color: "var(--chart-1)", label: id },
          { points: POINTS, color: "var(--chart-2)", label: `${id}x` },
        ]}
        instanceActions={{
          ...actions([id]),
          formatLabel: (instance) => `${instance.slice(0, 30)}…`,
        }}
      />,
    );
    const chart = screen.getByRole("img");
    fireEvent.keyDown(chart, { key: "ArrowRight" });
    fireEvent.keyDown(chart, { key: "Enter" });
    expect(screen.getByTitle(id)).toHaveTextContent(/^klmno$/);
  });
});

// w37/018: viewDomain zooms the chart's own x viewport without widening back
// to out-of-range samples, clips segments to the plot edges, and supports
// double-click reset (matching Render's Disk card uPlot view zoom).
describe("SvgLineChart viewDomain", () => {
  const T0 = Date.parse("2026-12-10T00:00:00Z");
  const HOUR = 60 * 60_000;
  const FIVE_HOURS = [0, 1, 2, 3, 4].map((h) => ({
    timestamp: new Date(T0 + h * HOUR).toISOString(),
    value: (h + 1) * 10,
  }));

  it("clips x to viewDomain without widening to outer samples and filters visible frames", () => {
    const { container } = render(
      <SvgLineChart
        unit="count"
        series={[{ points: FIVE_HOURS, color: "var(--chart-1)" }]}
        viewDomain={[T0 + HOUR, T0 + 3 * HOUR]}
      />,
    );

    expect(
      screen.getByRole("img", { name: "Line chart with 3 data points" }),
    ).toBeInTheDocument();
    const grid = container.querySelector("svg g > line")!;
    const left = Number(grid.getAttribute("x1"));
    const right = Number(grid.getAttribute("x2"));
    const path = container.querySelector('svg path[fill="none"]')!;
    const xs = Array.from(
      path.getAttribute("d")!.matchAll(/[ML](-?[\d.]+),/g),
      (m) => Number(m[1]),
    );
    // Samples at 1h, 2h, 3h land at left, midpoint, right; outer samples sit
    // beyond the plot edges and are clipped by the plot's clipPath.
    expect(xs[0]).toBeLessThan(left);
    expect(xs[1]).toBeCloseTo(left, 6);
    expect(xs[2]).toBeCloseTo((left + right) / 2, 6);
    expect(xs[3]).toBeCloseTo(right, 6);
    expect(xs[4]).toBeGreaterThan(right);
    expect(container.querySelector("svg clipPath rect")).toHaveAttribute(
      "x",
      String(left),
    );
  });

  it("stays mounted and resets on double-click when zoomed into a gap between samples", () => {
    const onDoubleClick = vi.fn();
    render(
      <SvgLineChart
        unit="count"
        series={[{ points: FIVE_HOURS, color: "var(--chart-1)" }]}
        viewDomain={[T0 + 0.25 * HOUR, T0 + 0.75 * HOUR]}
        onDoubleClick={onDoubleClick}
      />,
    );

    const chart = screen.getByRole("img", {
      name: "Line chart with 0 data points",
    });
    expect(screen.queryByText("No data in range")).toBeNull();
    // Hovering and arrow keys on an empty zoomed span stay safe.
    fireEvent.pointerMove(chart, { clientX: 200, clientY: 80 });
    fireEvent.keyDown(chart, { key: "ArrowRight" });
    fireEvent.keyDown(chart, { key: "ArrowLeft" });
    fireEvent.doubleClick(chart);
    expect(onDoubleClick).toHaveBeenCalledTimes(1);
  });
});

// w36/m1150: hovering a line chart redraws its crosshair, not its series.
describe("SvgLineChart hover", () => {
  const T0 = Date.parse("2026-07-06T09:00:00Z");
  const series = ["a", "b", "c"].map((label, j) => ({
    label,
    color: `var(--chart-${j + 1})`,
    points: Array.from({ length: 30 }, (_, i) => ({
      timestamp: new Date(T0 + i * 30_000).toISOString(),
      value: (i * (j + 1)) % 7,
    })),
  }));
  const crosshairX = (container: HTMLElement) =>
    container
      .querySelector('svg line[y1][stroke="var(--border)"]:last-of-type')
      ?.getAttribute("x1");

  afterEach(() => vi.restoreAllMocks());

  it("re-renders none of its still layers and reads the chart's box once per hover", () => {
    const { container } = render(<SvgLineChart unit="cpu" series={series} />);
    const svg = measureChart(screen.getByRole("img"));
    const box = vi.mocked(svg.getBoundingClientRect);
    const paths = container.querySelectorAll("svg path");
    const axis = axisRenders.count;

    const seen = new Set<string | null | undefined>();
    for (const x of [50, 150, 250, 350, 450, 550]) {
      fireEvent.pointerMove(svg, { clientX: x, clientY: 90 });
      seen.add(
        container.querySelector("svg circle[r]")?.getAttribute("cx") ?? null,
      );
    }
    expect(seen.size).toBe(6);
    expect(crosshairX(container)).toBeDefined();
    expect(axisRenders.count).toBe(axis);
    expect(box).toHaveBeenCalledTimes(1);
    // The same series path elements, untouched.
    expect(container.querySelectorAll("svg path")).toEqual(paths);

    // Leaving forgets the box: the page may scroll before the next hover.
    fireEvent.pointerLeave(svg);
    fireEvent.pointerMove(svg, { clientX: 300, clientY: 90 });
    expect(box).toHaveBeenCalledTimes(2);
    window.dispatchEvent(new Event("scroll"));
    fireEvent.pointerMove(svg, { clientX: 310, clientY: 90 });
    expect(box).toHaveBeenCalledTimes(3);
    expect(axisRenders.count).toBe(axis);
  });

  it("does not keep an unmeasured box, so a chart measured mid-hover tracks the pointer", () => {
    const { container } = render(<SvgLineChart unit="cpu" series={series} />);
    const svg = screen.getByRole("img");
    const dotX = () =>
      Number(container.querySelector("svg circle[r]")?.getAttribute("cx"));
    // With no box yet the pointer reads as the first sample's.
    fireEvent.pointerMove(svg, { clientX: 590, clientY: 90 });
    expect(dotX()).toBeLessThan(100);
    measureChart(svg);
    fireEvent.pointerMove(svg, { clientX: 590, clientY: 90 });
    expect(dotX()).toBeGreaterThan(500);
  });
});
