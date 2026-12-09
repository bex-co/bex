import { describe, it, expect, vi, beforeAll, beforeEach } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { NetworkMetricsCard } from "../network-metrics-card";
import { useMetrics } from "@/features/metrics/hooks/use-metrics";
import { useMonthToDateBandwidth } from "@/features/metrics/hooks/use-month-to-date-bandwidth";
import { formatMegabytes } from "@/features/metrics/lib/format";
import { percentileHue, seriesHue } from "../chart-layout";

// Radix Select uses the Pointer Capture API jsdom doesn't implement — same
// polyfill the log-filter-bar and create-wizard select tests carry.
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
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: vi.fn(),
}));
// Status-code discovery goes through Apollo; stub it at the hook boundary so
// the render needs no ApolloProvider (the repo's panel-test pattern).
const discovery = vi.hoisted(() => ({
  codes: ["404"],
  options: [] as unknown[],
}));
vi.mock("@/features/metrics/hooks/use-metrics-filter-values", () => ({
  useMetricsFilterValues: (
    _resource: string,
    _field: string,
    options?: unknown,
  ) => {
    discovery.options.push(options);
    return discovery.codes;
  },
}));
// Host discovery reuses the logs label-values read (also Apollo) — stub it the
// same way so the Host dropdown has options without an ApolloProvider (w5/m58).
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useLogLabelValues: () => ["web.onbex.co", "www.example.com"],
}));

const mockUseMetrics = vi.mocked(useMetrics);
const mockUseMonthToDateBandwidth = vi.mocked(useMonthToDateBandwidth);

// The page-level resolved live window, passed down by the route.
const WINDOW = {
  startTime: "2026-07-06T09:00:00Z",
  endTime: "2026-07-06T10:00:00Z",
  resolutionSeconds: 30,
  pollIntervalMs: 0,
};

// This month's figures by traffic type, in MB: they add up to the total.
const MONTH_FIGURES = {
  total: 512,
  http: 384,
  websocket: 64,
  nat: 64,
  privatelink: 0,
};
const ZERO_FIGURES = {
  total: 0,
  http: 0,
  websocket: 0,
  nat: 0,
  privatelink: 0,
};

/** An ENRICHED_BANDWIDTH series of one traffic type. */
function trafficSeries(source: string, value: number, extra = {}) {
  return {
    unit: "bytes",
    labels: {
      RESOURCE: "srv-cms",
      TRAFFIC_SOURCE: source,
      TRAFFIC_DIRECTION: "egress",
      ...extra,
    },
    points: [
      { timestamp: "2026-07-06T09:00:00Z", value },
      { timestamp: "2026-07-06T09:01:00Z", value },
    ],
  };
}

function emptyResult() {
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

// The Status Code + Percentile controls live on the card itself now (w5/m42),
// so the render takes no filter props — tests drive the card's own dropdowns.
/** The options of the newest useMetrics call for metric: what the card shows. */
function latestOptions(metric: string) {
  return mockUseMetrics.mock.calls.filter(([, m]) => m === metric).at(-1)?.[2];
}

function renderCard() {
  return render(
    <NetworkMetricsCard resource="beancount-cms" window={WINDOW} />,
  );
}

describe("NetworkMetricsCard", () => {
  beforeEach(() => {
    discovery.codes = ["404"];
    discovery.options = [];
    mockUseMetrics.mockReset();
    mockUseMonthToDateBandwidth.mockReset();
    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: null,
      degradedSources: [],
      loading: false,
      error: undefined,
    });
  });

  // w4/613: a worker, cron job or private service gets no public requests,
  // so it is offered only Outbound Bandwidth, and its request reads are off.
  it("shows only Outbound Bandwidth, with no request controls or request reads, for a service without public requests", () => {
    mockUseMetrics.mockReturnValue(emptyResult());

    render(
      <NetworkMetricsCard
        resource="worker"
        window={WINDOW}
        servesRequests={false}
      />,
    );

    expect(screen.getByText("Outbound Bandwidth")).toBeInTheDocument();
    expect(screen.queryByText("Total Requests")).not.toBeInTheDocument();
    expect(screen.queryByText("Response Times")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Status Code" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("combobox", { name: "Host" }),
    ).not.toBeInTheDocument();
    expect(latestOptions("http_requests")).toMatchObject({ skip: true });
    expect(latestOptions("http_latency")).toMatchObject({ skip: true });
    expect(latestOptions("bandwidth")?.skip).toBeUndefined();
  });

  // w4/m728: Render subtitles the card "Aggregated across all instances" only
  // when it has request charts.
  it("subtitles the card only when it has request charts", () => {
    mockUseMetrics.mockReturnValue(emptyResult());

    const { unmount } = renderCard();
    expect(
      screen.getByText("Aggregated across all instances"),
    ).toBeInTheDocument();
    unmount();

    render(
      <NetworkMetricsCard
        resource="worker"
        window={WINDOW}
        servesRequests={false}
      />,
    );
    expect(
      screen.queryByText("Aggregated across all instances"),
    ).not.toBeInTheDocument();
  });

  // w4/614: the triggers size to their value instead of clipping it, and a
  // long host keeps its full name in the trigger's title.
  it("lets each Network filter trigger fit its selected value", () => {
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();

    for (const name of ["Status Code", "Host", "Group by", "Percentile"]) {
      const trigger = screen.getByRole("combobox", { name });
      expect(trigger.className).not.toMatch(/(^|\s)w-(36|40)(\s|$)/);
    }
  });

  // w10/m374: a selected host too long for the capped trigger ends in an
  // ellipsis (its own truncating span, since the flex select value clips text
  // without one) and keeps its full name in the title.
  it("ellipsizes a selected host and names it in full in the trigger's title", async () => {
    mockUseMetrics.mockReturnValue(emptyResult());
    const user = userEvent.setup();

    renderCard();
    const trigger = screen.getByRole("combobox", { name: "Host" });
    expect(trigger).toHaveTextContent("All");
    expect(trigger).not.toHaveAttribute("title");

    await user.click(trigger);
    await user.click(screen.getByRole("option", { name: "web.onbex.co" }));

    expect(trigger).toHaveAttribute("title", "web.onbex.co");
    const value = within(trigger).getByText("web.onbex.co");
    expect(value).toHaveClass("truncate");
  });

  it("queries the shared window for all three request metrics, and passes the default p90 quantile only to latency", () => {
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_requests",
      expect.objectContaining(WINDOW),
    );
    // Bandwidth keeps the window but never steps below the API's 60s minimum.
    // Render's ENRICHED_BANDWIDTH: one line per traffic type (w6/m868).
    expect(mockUseMetrics).toHaveBeenCalledWith("beancount-cms", "bandwidth", {
      ...WINDOW,
      byTrafficType: true,
      resolutionSeconds: 60,
    });
    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_latency",
      expect.objectContaining({ ...WINDOW, quantile: 0.9 }),
    );
  });

  it("re-queries latency with the quantile picked in the Response Times Percentile dropdown (w5/m42)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByLabelText("Percentile"));
    await user.click(screen.getByRole("option", { name: "p99" }));

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_latency",
      expect.objectContaining({ quantile: 0.99 }),
    );
  });

  it("reads all quantiles at once when the Percentile 'All' option is picked (w5/m56)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByLabelText("Percentile"));
    await user.click(screen.getByRole("option", { name: "All" }));

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_latency",
      expect.objectContaining({ quantiles: [0.5, 0.9, 0.99] }),
    );
    // In All mode the single-quantile arg is not sent (the overlay path).
    expect(latestOptions("http_latency")).not.toHaveProperty("quantile");
  });

  // w2/089: named in the tooltip, as Render's line charts name a series; no
  // legend under the chart.
  it("names each overlaid latency line p50/p90/p99 in 'All' mode (w5/m56)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_latency") {
        return {
          series: [0.5, 0.9, 0.99].map((q) => ({
            unit: "seconds",
            labels: { quantile: String(q) },
            points: [{ timestamp: "2026-07-06T09:00:00Z", value: q }],
          })),
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();
    await user.click(screen.getByLabelText("Percentile"));
    await user.click(screen.getByRole("option", { name: "All" }));

    expect(screen.queryByText("p50")).toBeNull();
    const latency = screen.getByRole("img", { name: /^Line chart/ });
    fireEvent.keyDown(latency, { key: "ArrowRight" });
    for (const label of ["p50", "p90", "p99"]) {
      expect(screen.getByText(label)).toBeVisible();
    }
  });

  // w2/096: Render's Response Times passes p99, p90, p75 and p50 the
  // palette's first four hues, so a percentile's line keeps its hue whether it
  // is read alone or with the others.
  it("draws a percentile in one hue whichever percentiles are read", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric, opts) => {
      if (metric !== "http_latency") return emptyResult();
      const quantiles =
        opts && "quantiles" in opts && opts.quantiles
          ? opts.quantiles
          : [opts && "quantile" in opts ? opts.quantile : 0.9];
      return {
        ...emptyResult(),
        series: quantiles.map((q) => ({
          unit: "seconds",
          labels: (opts && "quantiles" in opts
            ? { quantile: String(q) }
            : {}) as Record<string, string>,
          points: [{ timestamp: "2026-07-06T09:00:00Z", value: Number(q) }],
        })),
      };
    });
    const strokes = () =>
      [
        ...screen
          .getByRole("img", { name: /^Line chart/ })
          .querySelectorAll("path[stroke]"),
      ]
        .map((path) => path.getAttribute("stroke"))
        .filter((stroke) => stroke !== "none");

    renderCard();
    // Render's default, p90.
    expect(strokes()).toEqual([percentileHue(0.9)]);
    await user.click(screen.getByLabelText("Percentile"));
    await user.click(screen.getByRole("option", { name: "p99" }));
    const p99 = strokes();
    expect(p99).toEqual(["var(--series-base-1)"]);

    await user.click(screen.getByLabelText("Percentile"));
    await user.click(screen.getByRole("option", { name: "All" }));
    expect(strokes()).toEqual([
      "var(--series-base-4)", // p50
      "var(--series-base-2)", // p90
      ...p99,
    ]);
  });

  // w4/241: a five-minute custom range resolves to a 3s step; a 3s byte bucket
  // falls between 15s counter scrapes and read as a flat zero chart.
  it("requests bandwidth at no finer than 60s while the other charts keep the window's step", () => {
    mockUseMetrics.mockReturnValue(emptyResult());
    const fiveMinutes = {
      startTime: "2026-10-10T16:10:00.000Z",
      endTime: "2026-10-10T16:15:00.000Z",
      resolutionSeconds: 3,
      pollIntervalMs: 0,
    };
    const { unmount } = render(
      <NetworkMetricsCard resource="beancount-cms" window={fiveMinutes} />,
    );

    const optionsFor = (metric: string) => {
      const opts = mockUseMetrics.mock.calls
        .filter(([, m]) => m === metric)
        .map(([, , o]) => o);
      expect(opts.length).toBeGreaterThan(0);
      return opts;
    };
    for (const opts of optionsFor("bandwidth")) {
      expect(opts).toEqual({
        ...fiveMinutes,
        byTrafficType: true,
        resolutionSeconds: 60,
      });
    }
    for (const metric of ["http_requests", "http_latency"]) {
      for (const opts of optionsFor(metric)) {
        expect(opts).toMatchObject({ ...fiveMinutes, resolutionSeconds: 3 });
      }
    }
    unmount();

    // A coarser window step is kept as-is.
    mockUseMetrics.mockClear();
    const twelveHours = { ...fiveMinutes, resolutionSeconds: 300 };
    render(
      <NetworkMetricsCard resource="beancount-cms" window={twelveHours} />,
    );
    for (const opts of optionsFor("bandwidth")) {
      expect(opts).toEqual({ ...twelveHours, byTrafficType: true });
    }
  });

  it("applies its header Status Code filter to requests and latency but never bandwidth (no code label on the bytes counter)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByLabelText("Status Code"));
    await user.click(screen.getByRole("option", { name: "5xx" }));

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_requests",
      expect.objectContaining({ statusCode: "5xx" }),
    );
    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_latency",
      expect.objectContaining({ statusCode: "5xx" }),
    );
    const bandwidthCalls = mockUseMetrics.mock.calls.filter(
      ([, metric]) => metric === "bandwidth",
    );
    for (const call of bandwidthCalls) {
      expect(call[2]).not.toHaveProperty("statusCode");
    }
  });

  it("offers the discovered status codes alongside the class presets", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByLabelText("Status Code"));

    for (const code of ["All", "2xx", "4xx", "5xx", "404"]) {
      expect(screen.getByRole("option", { name: code })).toBeInTheDocument();
    }
  });

  // w4/m224: this always-mounted card owns refreshing the shared discovery,
  // and a refreshed answer that omits the chosen code must not drop it.
  it("owns the discovery refresh and keeps a chosen code a later answer omits", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());
    const view = renderCard();
    expect(discovery.options).toContainEqual({ poll: true });

    await user.click(screen.getByLabelText("Status Code"));
    await user.click(screen.getByRole("option", { name: "404" }));
    discovery.codes = [];
    view.rerender(
      <NetworkMetricsCard resource="beancount-cms" window={WINDOW} />,
    );
    const requestCalls = mockUseMetrics.mock.calls.filter(
      ([, metric]) => metric === "http_requests",
    );
    expect(requestCalls.at(-1)?.[2]).toMatchObject({ statusCode: "404" });
    await user.click(screen.getByLabelText("Status Code"));
    expect(screen.getByRole("option", { name: "404" })).toBeInTheDocument();
  });

  it("populates the Host dropdown from the App's discovered request-log hosts (w5/m58)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByLabelText("Host"));

    for (const host of ["All", "web.onbex.co", "www.example.com"]) {
      expect(screen.getByRole("option", { name: host })).toBeInTheDocument();
    }
  });

  it("applies its Host filter to requests and latency but never bandwidth (w5/m58)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByLabelText("Host"));
    await user.click(screen.getByRole("option", { name: "web.onbex.co" }));

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_requests",
      expect.objectContaining({ host: "web.onbex.co" }),
    );
    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_latency",
      expect.objectContaining({ host: "web.onbex.co" }),
    );
    const bandwidthCalls = mockUseMetrics.mock.calls.filter(
      ([, metric]) => metric === "bandwidth",
    );
    for (const call of bandwidthCalls) {
      expect(call[2]).not.toHaveProperty("host");
    }
  });

  it("applies the free-text Path filter to requests and latency on Enter, and clears it (w5/m58)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.type(screen.getByLabelText("Path"), "/api{Enter}");

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_requests",
      expect.objectContaining({ path: "/api" }),
    );
    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_latency",
      expect.objectContaining({ path: "/api" }),
    );

    // The × button clears the active filter (path back to undefined). The
    // click first blurs the input, which re-commits "/api", so judge the
    // query the card settles on, not the first render after the click.
    mockUseMetrics.mockClear();
    await user.click(screen.getByLabelText("Clear path filter"));
    for (const metric of ["http_requests", "http_latency"]) {
      expect(latestOptions(metric), metric).toBeDefined();
      expect(latestOptions(metric)?.path, metric).toBeUndefined();
    }
  });

  it("shows the store-unavailable state on the request sections when a host/path filter hits no log store (w5/m58)", () => {
    // A host/path-filtered read against a deployment with no Loki returns
    // storeUnavailable; the requests + latency sections must show the explicit
    // "needs the log store" copy, never a silently-unfiltered chart. Bandwidth
    // (never host/path-filtered) is unaffected.
    mockUseMetrics.mockImplementation((_resource, metric) =>
      metric === "bandwidth"
        ? emptyResult()
        : { ...emptyResult(), storeUnavailable: true },
    );

    renderCard();

    expect(
      screen.getAllByText(
        "Host and Path filters and the Host breakdown need the log store",
      ).length,
    ).toBeGreaterThanOrEqual(2);
  });

  it("renders a populated chart for a metric with data", () => {
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_requests") {
        return {
          series: [
            {
              unit: "count",
              labels: {},
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 1 }],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();

    expect(
      screen.getByRole("img", { name: /Bar chart with 1 data point$/ }),
    ).toBeInTheDocument();
  });

  it("titles Total Requests with the window's aggregate count (w5/m42)", () => {
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_requests") {
        return {
          series: [
            {
              unit: "count",
              labels: {},
              points: [
                { timestamp: "2026-07-06T09:00:00Z", value: 7000 },
                { timestamp: "2026-07-06T09:30:00Z", value: 266 },
              ],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();

    expect(screen.getByText("7,266 requests")).toBeInTheDocument();
  });

  it("uses the singular request key for a window with exactly one request (w6/028, w4/m108)", () => {
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_requests") {
        return {
          series: [
            {
              unit: "count",
              labels: {},
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 1 }],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();

    expect(screen.getByText("1 request")).toBeInTheDocument();
    expect(screen.queryByText("1 requests")).not.toBeInTheDocument();
  });

  it("shows a non-zero Total Requests summary for sparse traffic that formerly rounded to zero under rates (w4/m108)", () => {
    // Live bug: 12 requests → rate 0.177… → Math.round → 0 → gate hid the summary.
    // With per-bucket counts the same traffic yields "12 requests".
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_requests") {
        return {
          series: [
            {
              unit: "count",
              labels: {},
              points: [
                { timestamp: "2026-09-16T06:37:36Z", value: 0 },
                { timestamp: "2026-09-16T06:38:36Z", value: 12 },
                { timestamp: "2026-09-16T06:39:36Z", value: 0 },
              ],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();

    expect(screen.getByText("12 requests")).toBeInTheDocument();
  });

  it("omits the aggregate count when the window has no request data", () => {
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();

    // (the Group-by trigger's "All requests" label is not a count)
    expect(screen.queryByText(/\d requests/)).not.toBeInTheDocument();
  });

  it("omits the aggregate when every point is zero — idle service empty gate (w6/028)", () => {
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_requests") {
        return {
          series: [
            {
              unit: "count",
              labels: {},
              points: [
                { timestamp: "2026-07-06T09:00:00Z", value: 0 },
                { timestamp: "2026-07-06T09:30:00Z", value: 0 },
              ],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();

    expect(screen.queryByText(/\d+ requests?/)).not.toBeInTheDocument();
  });
  it("stacks grouped request series into shared time buckets", () => {
    mockUseMetrics.mockImplementation((_resource, metric, opts) => {
      if (metric === "http_requests" && opts && "groupBy" in opts) {
        return {
          series: [
            {
              unit: "count",
              labels: { STATUS_CODE: "200" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 3 }],
            },
            {
              unit: "count",
              labels: { STATUS_CODE: "500" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 1 }],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();

    // Group-by is off by default, so series labels aren't shown as a legend…
    expect(screen.queryByText("200")).not.toBeInTheDocument();
    // …but both series stack into the single shared time bucket.
    expect(
      screen.getByRole("img", { name: /Bar chart with 1 data point$/ }),
    ).toBeInTheDocument();
  });

  it("groups requests by status code and legends each series with its GraphQL STATUS_CODE label (w3/080)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric, opts) => {
      if (
        metric === "http_requests" &&
        opts &&
        "groupBy" in opts &&
        opts.groupBy === "status"
      ) {
        return {
          series: [
            {
              unit: "count",
              labels: { STATUS_CODE: "201", RESOURCE: "srv-web" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 3 }],
            },
            {
              unit: "count",
              labels: { STATUS_CODE: "503", RESOURCE: "srv-web" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 1 }],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();
    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Status code" }));

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_requests",
      expect.objectContaining({ groupBy: "status" }),
    );
    expect(screen.getByText("201")).toBeInTheDocument();
    expect(screen.getByText("503")).toBeInTheDocument();
  });

  // w2/096: Render's Total Requests colors a status code by its class.
  it("draws a 2xx bar green and a 5xx bar red, and an ungrouped bar in its place's hue", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric, opts) => {
      if (metric !== "http_requests") return emptyResult();
      const codes =
        opts && "groupBy" in opts && opts.groupBy === "status"
          ? ["200", "503", "404"]
          : [undefined];
      return {
        ...emptyResult(),
        series: codes.map((code) => ({
          unit: "count",
          labels: (code ? { STATUS_CODE: code } : {}) as Record<string, string>,
          points: [{ timestamp: "2026-07-06T09:00:00Z", value: 2 }],
        })),
      };
    });
    const fills = () =>
      [
        ...screen
          .getByRole("img", { name: /^Bar chart/ })
          .querySelectorAll("path[fill]"),
      ].map((path) => path.getAttribute("fill"));

    renderCard();
    expect(fills()).toEqual([seriesHue("series-0")]);

    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Status code" }));
    const [ok, unavailable, notFound] = fills();
    expect(ok).toMatch(/^var\(--series-2xx-\d\)$/);
    expect(unavailable).toMatch(/^var\(--series-5xx-\d\)$/);
    expect(notFound).toMatch(/^var\(--series-4xx-\d\)$/);
    // The legend under the bars shows the same hues.
    const legend = (code: string) =>
      (screen.getByText(code).firstElementChild as HTMLElement).style
        .backgroundColor;
    expect(legend("503")).toBe(unavailable);
  });

  it("groups requests by host and legends each series with its host (w5/m140)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric, opts) => {
      if (
        metric === "http_requests" &&
        opts &&
        "groupBy" in opts &&
        opts.groupBy === "host"
      ) {
        return {
          series: [
            {
              unit: "count",
              labels: { HOST: "a.example.com" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 3 }],
            },
            {
              unit: "count",
              labels: { HOST: "b.example.com" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 1 }],
            },
          ],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: [],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();
    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Host" }));

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_requests",
      expect.objectContaining({ groupBy: "host" }),
    );
    expect(screen.getByText("a.example.com")).toBeInTheDocument();
    expect(screen.getByText("b.example.com")).toBeInTheDocument();
  });

  it("legends a method breakdown by each series' METHOD label (w3/087)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric, opts) => {
      if (
        metric === "http_requests" &&
        opts &&
        "groupBy" in opts &&
        opts.groupBy === "method"
      ) {
        return {
          ...emptyResult(),
          series: [
            {
              unit: "count",
              labels: { METHOD: "GET", RESOURCE: "srv-web" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 3 }],
            },
            {
              unit: "count",
              labels: { METHOD: "POST", RESOURCE: "srv-web" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 1 }],
            },
          ],
        };
      }
      return emptyResult();
    });

    renderCard();
    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Method" }));

    expect(screen.getByText("GET")).toBeInTheDocument();
    expect(screen.getByText("POST")).toBeInTheDocument();
  });

  it("shows the request-log store's unavailable state for a host breakdown with no store", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric, opts) => {
      if (
        metric === "http_requests" &&
        opts &&
        "groupBy" in opts &&
        opts.groupBy === "host"
      ) {
        return { ...emptyResult(), storeUnavailable: true };
      }
      return emptyResult();
    });

    renderCard();
    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Host" }));

    expect(
      screen.getByText(
        "Host and Path filters and the Host breakdown need the log store",
      ),
    ).toBeInTheDocument();
  });

  it("renders the unavailable state for a metric with no backend, without affecting the others", () => {
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_requests") {
        return {
          series: [],
          loading: false,
          unavailable: true,
          storeUnavailable: false,
          throttled: false,
          error: undefined,
          degradedSources: [],
        };
      }
      return emptyResult();
    });

    renderCard();

    expect(
      screen.getByText("Metrics source not configured"),
    ).toBeInTheDocument();
    // bandwidth/latency still render their (empty) chart, not the unavailable state.
    expect(screen.getAllByText("No data in range")).toHaveLength(2);
  });

  // w6/m868: Render's "Usage this month" box lists each traffic type's figure
  // under the month's total.
  it("shows the month's total and each traffic type's figure under it once monthToDateBandwidth resolves", () => {
    mockUseMetrics.mockReturnValue(emptyResult());
    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: MONTH_FIGURES,
      degradedSources: [],
      loading: false,
      error: undefined,
    });

    renderCard();

    const usage = screen.getByRole("region", { name: "Usage this month" });
    expect(usage).toHaveTextContent(`Usage this month ${formatMegabytes(512)}`);
    const rows = within(usage)
      .getAllByRole("term")
      .map((dt) => [dt.textContent, dt.nextElementSibling?.textContent]);
    expect(rows).toEqual([
      ["HTTP Responses", formatMegabytes(384)],
      ["Websocket Responses", formatMegabytes(64)],
      ["Service-Initiated", formatMegabytes(64)],
      ["Service-Initiated (Private Link)", formatMegabytes(0)],
    ]);
  });

  // w4/090: unknown (query failed) must not look like none (absent figure).
  it("renders an error for a failed month-to-date bandwidth query — never silently omits the figure", () => {
    mockUseMetrics.mockReturnValue(emptyResult());
    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: null,
      degradedSources: [],
      loading: false,
      error: new Error("RATE_LIMITED"),
    });

    renderCard();

    // role="alert" has no accessible name from its text (ARIA); match content.
    expect(screen.getByRole("alert")).toHaveTextContent(
      /Couldn't load this month's bandwidth/,
    );
    expect(
      screen.queryByRole("region", { name: "Usage this month" }),
    ).not.toBeInTheDocument();
  });

  it("still renders a known-zero month-to-date figure, never the error state", () => {
    mockUseMetrics.mockReturnValue(emptyResult());
    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: ZERO_FIGURES,
      degradedSources: [],
      loading: false,
      error: undefined,
    });

    renderCard();

    expect(
      screen.getByRole("region", { name: "Usage this month" }),
    ).toHaveTextContent(`Usage this month ${formatMegabytes(0)}`);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  // w4/m728's production walk: a Free service's Application Metrics card sits
  // under this one, so a figure that appeared only when it landed moved that
  // card. The settling box keeps the figures' place, as the route's frame
  // does, never flashes the error, and gives way to the figures.
  it("holds the usage box's place while the first result is still settling", () => {
    mockUseMetrics.mockReturnValue(emptyResult());
    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: null,
      degradedSources: [],
      loading: true,
      error: undefined,
    });

    const { container, rerender } = renderCard();

    const settling = screen.getByRole("region", { name: "Usage this month" });
    expect(settling).toHaveAttribute("aria-busy", "true");
    expect(within(settling).getAllByRole("term")).toHaveLength(4);
    // The total and the four figures.
    expect(container.querySelectorAll('[data-slot="skeleton"]')).toHaveLength(
      5,
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: ZERO_FIGURES,
      degradedSources: [],
      loading: false,
      error: undefined,
    });
    rerender(<NetworkMetricsCard resource="beancount-cms" window={WINDOW} />);

    const usage = screen.getByRole("region", { name: "Usage this month" });
    expect(usage).not.toHaveAttribute("aria-busy");
    expect(container.querySelector('[data-slot="skeleton"]')).toBeNull();
  });

  it("leaves no usage box once the read settles with neither figures nor an error", () => {
    mockUseMetrics.mockReturnValue(emptyResult());

    const { container } = renderCard();

    expect(
      screen.queryByRole("region", { name: "Usage this month" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(container.querySelector('[data-slot="skeleton"]')).toBeNull();
  });

  // w6/m868: Render's chart draws a line per traffic type of the egress
  // series, in its order and in the hue its getSeriesColor gives each, and
  // names them in the tooltip with no legend (w2/089).
  it("draws one line per traffic type in Render's order and hues, named in the tooltip", () => {
    mockUseMetrics.mockImplementation((_resource, metric) =>
      metric === "bandwidth"
        ? {
            ...emptyResult(),
            series: [
              trafficSeries("websocket", 64),
              trafficSeries("nat", 32),
              trafficSeries("http", 1024),
              trafficSeries("privatelink", 8, { TRAFFIC_DIRECTION: "ingress" }),
            ],
          }
        : emptyResult(),
    );

    renderCard();

    const chart = screen.getByRole("img", { name: /2 data points/ });
    const strokes = [...chart.querySelectorAll("path[stroke]")]
      .map((path) => path.getAttribute("stroke"))
      .filter((stroke) => stroke !== "none");
    expect(strokes).toEqual([
      "var(--series-4)",
      "var(--series-8)",
      "var(--series-12)",
    ]);
    expect(screen.queryByText("HTTP Responses")).toBeNull();
    fireEvent.keyDown(chart, { key: "ArrowRight" });
    const tooltip = within(chart.parentElement!);
    for (const name of [
      "HTTP Responses",
      "Service-Initiated",
      "WebSocket Responses",
    ]) {
      expect(tooltip.getByText(name)).toBeVisible();
    }
    expect(
      tooltip.queryByText("Service-Initiated (Private Link)"),
    ).not.toBeInTheDocument();
  });

  // The w1/m50 three-state contract: data with a degradation annotation,
  // a real query error, and (elsewhere above) the healthy empty window —
  // never a gate failure masquerading as "No data in range".
  it("annotates the bandwidth chart when a source is degraded, still rendering data", () => {
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "bandwidth") {
        return {
          series: [trafficSeries("nat", 42, { degraded_sources: "direct" })],
          loading: false,
          unavailable: false,
          storeUnavailable: false,
          throttled: false,
          degradedSources: ["direct"],
          error: undefined,
        };
      }
      return emptyResult();
    });

    renderCard();

    const badge = screen.getByText("Partial data");
    expect(badge).toBeInTheDocument();
    expect(badge.closest("[title]")?.getAttribute("title")).toContain("direct");
    // The chart renders (no bandwidth error state, no unavailable state).
    expect(
      screen.queryByText(/Couldn't load bandwidth/),
    ).not.toBeInTheDocument();
  });

  it("renders a distinct error state for a failed bandwidth query — not 'No data in range'", () => {
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "bandwidth") {
        return {
          ...emptyResult(),
          error: new Error("boom"),
        };
      }
      return emptyResult();
    });

    renderCard();

    expect(screen.getByText(/Couldn't load bandwidth/)).toBeInTheDocument();
    // Only the two healthy empty charts (requests handles empties itself) say so.
    expect(screen.queryAllByText("No data in range").length).toBeLessThan(3);
  });

  it("marks the month-to-date figure when its window was degraded", () => {
    mockUseMetrics.mockReturnValue(emptyResult());
    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: MONTH_FIGURES,
      degradedSources: ["http"],
      loading: false,
      error: undefined,
    });

    renderCard();

    const total = within(
      screen.getByRole("region", { name: "Usage this month" }),
    ).getByText(new RegExp(formatMegabytes(512)));
    expect(total.textContent).toContain("*");
    expect(total.getAttribute("title")).toContain("http");
  });
});
