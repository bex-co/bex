import { describe, it, expect, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { SvgBarChart } from "../svg-bar-chart";

// Counts every time and value label the chart formats.
const formatted = vi.hoisted(() => ({ times: 0, values: 0 }));
vi.mock("@/common/lib/format", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/common/lib/format")>();
  return {
    ...actual,
    formatTimeOfDay: (...args: Parameters<typeof actual.formatTimeOfDay>) => {
      formatted.times++;
      return actual.formatTimeOfDay(...args);
    },
  };
});
vi.mock("@/features/metrics/lib/format", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@/features/metrics/lib/format")>();
  return {
    ...actual,
    formatMetricShort: (
      ...args: Parameters<typeof actual.formatMetricShort>
    ) => {
      formatted.values++;
      return actual.formatMetricShort(...args);
    },
  };
});

const POINTS = [
  { timestamp: "2026-07-06T09:00:00Z", value: 1 },
  { timestamp: "2026-07-06T09:00:30Z", value: 0 }, // a zero-value bar must not crash the geometry
  { timestamp: "2026-07-06T09:01:00Z", value: 2 },
];

function single(points = POINTS) {
  return [{ points, color: "var(--chart-4)" }];
}

describe("SvgBarChart", () => {
  it("renders one bar per point, each with its value/time in an aria-label", () => {
    render(<SvgBarChart unit="count" series={single()} />);
    expect(screen.getAllByRole("graphics-symbol")).toHaveLength(3);
    expect(screen.getByLabelText(/^2 at/)).toBeInTheDocument();
  });

  it("keeps a time's bar when the window slides past the first one (w39/m2)", () => {
    const { rerender } = render(<SvgBarChart unit="count" series={single()} />);
    const last = screen.getByLabelText(/^2 at/);
    rerender(
      <SvgBarChart
        unit="count"
        series={single([
          ...POINTS.slice(1),
          { timestamp: "2026-07-06T09:01:30Z", value: 3 },
        ])}
      />,
    );
    expect(screen.getByLabelText(/^2 at/)).toBe(last);
  });

  it("renders the empty state when there are no points", () => {
    render(<SvgBarChart unit="count" series={single([])} />);
    expect(screen.getByText("No data in range")).toBeInTheDocument();
    expect(screen.queryAllByRole("graphics-symbol")).toHaveLength(0);
  });

  it("does not throw when every value is zero (would divide by zero for bar height)", () => {
    const zeros = [
      { timestamp: "2026-07-06T09:00:00Z", value: 0 },
      { timestamp: "2026-07-06T09:00:30Z", value: 0 },
    ];
    expect(() =>
      render(<SvgBarChart unit="count" series={single(zeros)} />),
    ).not.toThrow();
  });

  it("stacks multiple series per time bucket and labels the bar with the stack total", () => {
    render(
      <SvgBarChart
        unit="count"
        series={[
          { points: [POINTS[0]], color: "red", label: "200" },
          { points: [{ ...POINTS[0], value: 2 }], color: "blue", label: "500" },
        ]}
      />,
    );
    // One frame (shared timestamp), aria-label carries the 1+2=3 stack total.
    expect(screen.getAllByRole("graphics-symbol")).toHaveLength(1);
    expect(screen.getByLabelText(/^3 at/)).toBeInTheDocument();
  });

  // w36/m1150: a dense chart (144 buckets of 20 stacked series is 2,880
  // segments) lays its bars out once per data change, not once per hover.
  it("formats and draws nothing again while the pointer moves across the bars", () => {
    const T0 = Date.parse("2026-07-06T09:00:00Z");
    const series = (bump: number) =>
      ["200", "404", "500"].map((code, j) => ({
        label: code,
        color: `var(--chart-${j + 1})`,
        filterValue: code,
        points: Array.from({ length: 40 }, (_, i) => ({
          timestamp: new Date(T0 + i * 30_000).toISOString(),
          value: 1 + ((i + j + bump) % 4),
        })),
      }));
    const { container, rerender } = render(
      <SvgBarChart unit="count" series={series(0)} onFilterSeries={vi.fn()} />,
    );
    const segments = screen.getAllByRole("button");
    expect(segments).toHaveLength(120);
    formatted.times = 0;
    formatted.values = 0;

    for (const segment of segments.slice(0, 30)) {
      fireEvent.pointerEnter(segment);
      fireEvent.pointerLeave(segment);
    }
    fireEvent.pointerEnter(segments[7]);
    // The hovered bucket is opaque and its tooltip names its time, both
    // from the layout drawn before the hover.
    const frame = segments[7].parentElement!;
    expect(
      Array.from(frame.querySelectorAll("path"), (p) =>
        p.getAttribute("opacity"),
      ),
    ).toEqual(["1", "1", "1"]);
    expect(segments[9].getAttribute("opacity")).toBe("0.85");
    expect(container.querySelector(".pointer-events-none")).toHaveTextContent(
      segments[7].getAttribute("aria-label")!.replace(/^.* at /, ""),
    );
    // Only the tooltip formats: its three rows, once per hover (31 hovers).
    expect(formatted.times).toBe(0);
    expect(formatted.values).toBeLessThanOrEqual(31 * 3);

    // New data lays the bars out again.
    rerender(
      <SvgBarChart unit="count" series={series(1)} onFilterSeries={vi.fn()} />,
    );
    expect(formatted.times).toBeGreaterThanOrEqual(40);
    expect(formatted.values).toBeGreaterThanOrEqual(120);
  });
});
