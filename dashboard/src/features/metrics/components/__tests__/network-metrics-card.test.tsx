import { describe, it, expect, vi, beforeAll, beforeEach } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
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
// same way so the Host dropdown has options without an ApolloProvider (w5/m58),
// and record how it was asked: only while its menu is open (w22/m1131).
const hostDiscovery = vi.hoisted(() => ({
  options: [] as ({ skip?: boolean; onDemand?: boolean } | undefined)[],
}));
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useLogLabelValues: (
    _resource: string,
    _label: string,
    options?: { skip?: boolean; onDemand?: boolean },
  ) => {
    hostDiscovery.options.push(options);
    return options?.skip ? [] : ["web.onbex.co", "www.example.com"];
  },
}));
// The Path picker's suggestions read (Apollo), stubbed at the hook boundary:
// what it was asked for, and what it answers (w6/m870).
const pathSuggestions = vi.hoisted(() => ({
  paths: ["/api/users", "/health"],
  calls: [] as { text: string; skip: boolean | undefined }[],
}));
vi.mock("@/features/metrics/hooks/use-metrics-path-suggestions", () => ({
  useMetricsPathSuggestions: (
    _resource: string,
    text: string,
    options?: { skip?: boolean },
  ) => {
    pathSuggestions.calls.push({ text, skip: options?.skip });
    return options?.skip ? [] : pathSuggestions.paths;
  },
}));

// The selected workspace's plan (w37/m924); unset is a plan the page does
// not know, which reads as Pro.
const workspace = vi.hoisted(() => ({ plan: undefined as string | undefined }));
vi.mock("@/features/workspaces/context", () => ({
  useWorkspace: () => ({
    currentWorkspace: workspace.plan
      ? { id: "tea-1", plan: workspace.plan }
      : null,
  }),
}));

// The plan hint links to the plan page (w37/m924); render the router Link as
// its anchor.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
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

/** A Network filter button's accessible name: its label, then its value. */
function filterName(label: string) {
  return new RegExp(`^${label}: `);
}

/** The options a filter's open menu lists, in order. */
function optionNames(label: string) {
  return within(screen.getByRole("listbox", { name: label }))
    .queryAllByRole("option")
    .map((option) => option.textContent);
}

/** The names in Total Requests' legend, in order. */
function requestLegend() {
  return Array.from(
    screen
      .getByText("Total Requests", { selector: "div.text-sm" })
      .closest(".mb-2")!
      .parentElement!.querySelectorAll(".mt-1 > :is(span, button)"),
    (item) => item.textContent,
  );
}

function renderCard() {
  return render(
    <NetworkMetricsCard resource="beancount-cms" window={WINDOW} />,
  );
}

describe("NetworkMetricsCard", () => {
  beforeEach(() => {
    workspace.plan = undefined;
    discovery.codes = ["404"];
    discovery.options = [];
    hostDiscovery.options = [];
    pathSuggestions.paths = ["/api/users", "/health"];
    pathSuggestions.calls = [];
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
    for (const name of ["Status Code", "Host", "Path"]) {
      expect(
        screen.queryByRole("button", { name: filterName(name) }),
      ).toBeNull();
    }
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

    for (const trigger of [
      ...["Status Code", "Host", "Path"].map((name) =>
        screen.getByRole("button", { name: filterName(name) }),
      ),
      ...["Group by", "Percentile"].map((name) =>
        screen.getByRole("combobox", { name }),
      ),
    ]) {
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
    const trigger = screen.getByRole("button", { name: "Host: All" });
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
    // Only bandwidth uses fixed hourly buckets.
    // Render's ENRICHED_BANDWIDTH: one line per traffic type (w6/m868).
    expect(mockUseMetrics).toHaveBeenCalledWith("beancount-cms", "bandwidth", {
      ...WINDOW,
      byTrafficType: true,
      resolutionSeconds: 3600,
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

  // w2/101: Render's All reads p99, p90, p75 and p50 (`metrics-*.js`).
  it("reads all four quantiles at once when the Percentile 'All' option is picked (w5/m56)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByLabelText("Percentile"));
    await user.click(screen.getByRole("option", { name: "All" }));

    expect(mockUseMetrics).toHaveBeenCalledWith(
      "beancount-cms",
      "http_latency",
      expect.objectContaining({ quantiles: [0.5, 0.75, 0.9, 0.99] }),
    );
    // In All mode the single-quantile arg is not sent (the overlay path).
    expect(latestOptions("http_latency")).not.toHaveProperty("quantile");
  });

  // w2/089: named in the tooltip, as Render's line charts name a series; no
  // legend under the chart.
  it("names each overlaid latency line p50/p75/p90/p99 in 'All' mode (w5/m56)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric) => {
      if (metric === "http_latency") {
        return {
          series: [0.5, 0.75, 0.9, 0.99].map((q) => ({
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
    for (const label of ["p50", "p75", "p90", "p99"]) {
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
          points: [
            { timestamp: "2026-07-06T09:00:00Z", value: Number(q) },
            { timestamp: "2026-07-06T09:01:00Z", value: Number(q) },
          ],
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
      "var(--series-base-3)", // p75
      "var(--series-base-2)", // p90
      ...p99,
    ]);
  });

  it("uses hourly bandwidth buckets while the other charts keep the window step", () => {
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

    expect(
      screen.getByText(/fixed at one data point per hour/),
    ).toBeInTheDocument();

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
        resolutionSeconds: 3600,
      });
    }
    for (const metric of ["http_requests", "http_latency"]) {
      for (const opts of optionsFor(metric)) {
        expect(opts).toMatchObject({ ...fiveMinutes, resolutionSeconds: 3 });
      }
    }
    unmount();

    // Changing the window step still leaves bandwidth hourly.
    mockUseMetrics.mockClear();
    const twelveHours = { ...fiveMinutes, resolutionSeconds: 300 };
    render(
      <NetworkMetricsCard resource="beancount-cms" window={twelveHours} />,
    );
    for (const opts of optionsFor("bandwidth")) {
      expect(opts).toEqual({
        ...twelveHours,
        byTrafficType: true,
        resolutionSeconds: 3600,
      });
    }
  });

  it("ORs several picked status codes on requests and latency but never bandwidth (no code label on the bytes counter, w6/m870)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByRole("button", { name: "Status Code: All" }));
    await user.click(screen.getByRole("option", { name: "5xx" }));
    await user.click(screen.getByRole("option", { name: "404 Not Found" }));

    for (const metric of ["http_requests", "http_latency"]) {
      expect(latestOptions(metric)?.statusCodes, metric).toEqual([
        "5xx",
        "404",
      ]);
    }
    for (const call of mockUseMetrics.mock.calls) {
      if (call[1] === "bandwidth")
        expect(call[2]).not.toHaveProperty("statusCodes");
    }
    // Two picked read as their count, as Render's button does.
    expect(
      screen.getByRole("button", { name: "Status Code: 2" }),
    ).toBeInTheDocument();
    // Picking a value again drops it.
    await user.click(screen.getByRole("option", { name: "5xx" }));
    expect(latestOptions("http_requests")?.statusCodes).toEqual(["404"]);
  });

  it("lists the class presets and the discovered codes, named as Render names them, under Most common", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByRole("button", { name: "Status Code: All" }));

    expect(optionNames("Status Code")).toEqual([
      "2xx",
      "4xx",
      "5xx",
      "404 Not Found",
    ]);
    expect(screen.getByText("Most common")).toBeInTheDocument();
    // Its search box narrows the list, and says so when nothing matches.
    const search = screen.getByPlaceholderText("Search status codes");
    await user.type(search, "found");
    expect(optionNames("Status Code")).toEqual(["404 Not Found"]);
    await user.clear(search);
    await user.type(search, "418");
    expect(optionNames("Status Code")).toEqual([]);
    expect(screen.getByText("No results")).toBeInTheDocument();
    expect(screen.queryByText("Most common")).toBeNull();
  });

  // w4/m224: this always-mounted card owns refreshing the shared discovery,
  // and a refreshed answer that omits the chosen code must not drop it.
  it("owns the discovery refresh and keeps a chosen code a later answer omits", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());
    const view = renderCard();
    expect(discovery.options).toContainEqual({ poll: true });

    await user.click(screen.getByRole("button", { name: "Status Code: All" }));
    await user.click(screen.getByRole("option", { name: "404 Not Found" }));
    await user.keyboard("{Escape}");
    discovery.codes = [];
    view.rerender(
      <NetworkMetricsCard resource="beancount-cms" window={WINDOW} />,
    );
    expect(latestOptions("http_requests")).toMatchObject({
      statusCodes: ["404"],
    });
    await user.click(
      screen.getByRole("button", { name: "Status Code: 404 Not Found" }),
    );
    expect(
      screen.getByRole("option", { name: "404 Not Found" }),
    ).toHaveAttribute("aria-checked", "true");
  });

  it("populates the Host filter from the App's discovered request-log hosts (w5/m58)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByRole("button", { name: "Host: All" }));

    expect(optionNames("Host")).toEqual(["web.onbex.co", "www.example.com"]);
    await user.type(screen.getByPlaceholderText("Search hosts"), "www");
    expect(optionNames("Host")).toEqual(["www.example.com"]);
  });

  // w22/m1131: a host is sampled from request lines, about a second a read,
  // so the card reads them while its Host menu is open, and never polls them.
  it("reads the hosts only while the Host menu is open, on demand", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    expect(hostDiscovery.options.length).toBeGreaterThan(0);
    expect(hostDiscovery.options.every((o) => o?.skip)).toBe(true);

    await user.click(screen.getByRole("button", { name: "Host: All" }));
    expect(hostDiscovery.options.at(-1)).toEqual({
      skip: false,
      onDemand: true,
    });

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("listbox", { name: "Host" })).toBeNull();
    expect(hostDiscovery.options.at(-1)?.skip).toBe(true);
  });

  it("ORs several picked hosts on requests and latency but never bandwidth (w5/m58, w6/m870)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    await user.click(screen.getByRole("button", { name: "Host: All" }));
    await user.click(screen.getByRole("option", { name: "web.onbex.co" }));
    await user.click(screen.getByRole("option", { name: "www.example.com" }));

    for (const metric of ["http_requests", "http_latency"]) {
      expect(latestOptions(metric)?.hosts, metric).toEqual([
        "web.onbex.co",
        "www.example.com",
      ]);
    }
    for (const call of mockUseMetrics.mock.calls) {
      if (call[1] === "bandwidth") expect(call[2]).not.toHaveProperty("hosts");
    }
  });

  it("suggests the App's paths once the Path menu opens and takes a typed pattern such as /api/* (w6/m870)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    // Nothing is asked before the menu first opens.
    expect(pathSuggestions.calls.every((call) => call.skip)).toBe(true);
    await user.click(screen.getByRole("button", { name: "Path: All" }));
    expect(pathSuggestions.calls.at(-1)).toEqual({ text: "", skip: false });
    expect(optionNames("Path")).toEqual(["/api/users", "/health"]);

    // Enter on text no listed path matches picks the text itself, and the
    // suggestions are asked for what was typed.
    await user.type(screen.getByPlaceholderText("/api/*"), "/api/*");
    expect(pathSuggestions.calls.at(-1)?.text).toBe("/api/*");
    await user.keyboard("{Enter}");
    await user.click(screen.getByRole("option", { name: "/health" }));
    for (const metric of ["http_requests", "http_latency"]) {
      expect(latestOptions(metric)?.paths, metric).toEqual([
        "/api/*",
        "/health",
      ]);
    }

    // Clear filters picks none and closes the menu. Both paths stay listed as
    // recent searches, after the suggestions they are not among.
    await user.click(screen.getByRole("option", { name: "Clear filters" }));
    expect(latestOptions("http_requests")?.paths).toEqual([]);
    expect(screen.queryByRole("listbox", { name: "Path" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Path: All" }));
    expect(optionNames("Path")).toEqual(["/api/users", "/api/*", "/health"]);
  });

  it("reads Render's No recent searches with nothing to suggest", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());
    pathSuggestions.paths = [];

    renderCard();
    await user.click(screen.getByRole("button", { name: "Path: All" }));

    expect(screen.getByText("No recent searches")).toBeInTheDocument();
  });

  it("offers Reset while any filter is set, and Reset clears all three (w6/m870)", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockReturnValue(emptyResult());

    renderCard();
    expect(screen.queryByRole("button", { name: "Reset" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Status Code: All" }));
    await user.click(screen.getByRole("option", { name: "5xx" }));
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: "Host: All" }));
    await user.click(screen.getByRole("option", { name: "web.onbex.co" }));
    await user.keyboard("{Escape}");

    await press(user, screen.getByRole("button", { name: "Reset" }));
    expect(latestOptions("http_requests")).toMatchObject({
      statusCodes: [],
      hosts: [],
      paths: [],
    });
    expect(screen.queryByRole("button", { name: "Reset" })).toBeNull();
    // The button goes: the keyboard is on the first filter (w3-routine/343).
    expect(
      screen.getByRole("button", { name: "Status Code: All" }),
    ).toHaveFocus();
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

  // w2/103: Render's service page stacks status codes highest first from the
  // bottom, lists its legend top first and names a code bare there; only its
  // tooltip adds the reason phrase.
  it("groups requests by status code and legends each series with its bare GraphQL STATUS_CODE label, the reason phrase in the tooltip (w3/080, w6/m870, w2/103)", async () => {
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
    // 503 stacks under 201, so the legend lists 201 first.
    expect(requestLegend()).toEqual(["201", "503"]);
    expect(
      screen.queryByText("503 Service Unavailable"),
    ).not.toBeInTheDocument();

    const unavailable = screen.getByRole("button", {
      name: /^503 Service Unavailable:/,
    });
    const createdLegend = screen.getByRole("button", { name: "201" });
    const unavailableLegend = screen.getByRole("button", { name: "503" });
    fireEvent.pointerEnter(unavailable);
    expect(screen.getByText("503 Service Unavailable")).toBeInTheDocument();
    expect(screen.getByText("201 Created")).toBeInTheDocument();
    expect(screen.getByText("Click to filter")).toBeInTheDocument();
    expect(createdLegend).toHaveClass("opacity-60");
    expect(unavailableLegend).not.toHaveClass("opacity-60");
    fireEvent.pointerLeave(unavailable);
    expect(createdLegend).not.toHaveClass("opacity-60");

    fireEvent.focus(unavailable);
    fireEvent.keyDown(unavailable, { key: "Enter" });
    expect(latestOptions("http_requests")).toMatchObject({
      statusCodes: ["503"],
    });
    await user.click(createdLegend);
    await user.click(createdLegend);
    expect(latestOptions("http_requests")).toMatchObject({
      statusCodes: ["503", "201"],
    });
  });

  // w36/m1150: the hovered series lives with the Total Requests chart, so a
  // hover re-renders its bars and legend and nothing else in the card.
  it("re-renders neither the card's filters nor its other charts on a bar hover", async () => {
    const user = userEvent.setup();
    mockUseMetrics.mockImplementation((_resource, metric, opts) =>
      metric === "http_requests" && opts && "groupBy" in opts && opts.groupBy
        ? {
            ...emptyResult(),
            series: ["201", "503"].map((code) => ({
              unit: "count",
              labels: { STATUS_CODE: code, RESOURCE: "srv-web" },
              points: [{ timestamp: "2026-07-06T09:00:00Z", value: 2 }],
            })),
          }
        : emptyResult(),
    );
    renderCard();
    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Status code" }));
    const bar = screen.getByRole("button", {
      name: /^503 Service Unavailable:/,
    });
    const created = screen.getByRole("button", { name: "201" });
    // Every render of the card or of Outbound Bandwidth reads these hooks.
    const reads = () => [
      mockUseMetrics.mock.calls.length,
      mockUseMonthToDateBandwidth.mock.calls.length,
    ];
    const before = reads();

    fireEvent.pointerEnter(bar);
    expect(created).toHaveClass("opacity-60");
    fireEvent.pointerLeave(bar);
    expect(created).not.toHaveClass("opacity-60");
    fireEvent.focus(bar);
    expect(created).toHaveClass("opacity-60");

    expect(reads()).toEqual(before);

    // A new grouping forgets the hovered series.
    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Method" }));
    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Status code" }));
    expect(screen.getByRole("button", { name: "201" })).not.toHaveClass(
      "opacity-60",
    );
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
    const fills = (role: "img" | "group" = "img") =>
      [
        ...screen
          .getByRole(role, { name: /^Bar chart/ })
          .querySelectorAll("path[fill]"),
      ].map((path) => path.getAttribute("fill"));

    renderCard();
    expect(fills()).toEqual([seriesHue("series-0")]);

    await user.click(screen.getByLabelText("Group by"));
    await user.click(screen.getByRole("option", { name: "Status code" }));
    // Bottom up, the highest code first, as Render orders them (w2/103).
    const [unavailable, notFound, ok] = fills("group");
    expect(ok).toMatch(/^var\(--series-2xx-\d\)$/);
    expect(unavailable).toMatch(/^var\(--series-5xx-\d\)$/);
    expect(notFound).toMatch(/^var\(--series-4xx-\d\)$/);
    // The legend under the bars shows the same hues, the top of the stack
    // first, each code named bare (w2/103).
    const legend = (name: string) =>
      (screen.getByText(name).firstElementChild as HTMLElement).style
        .backgroundColor;
    expect(requestLegend()).toEqual(["200", "404", "503"]);
    expect(legend("503")).toBe(unavailable);
  });

  // w2/100: Render's bar chart draws its legend for one series too, and its
  // service page names an ungrouped series "Total requests" there and in the
  // tooltip.
  it("legends ungrouped requests as Total requests in their bars' hue, and names them so in the tooltip", () => {
    mockUseMetrics.mockImplementation((_resource, metric) =>
      metric === "http_requests"
        ? {
            ...emptyResult(),
            series: [
              {
                unit: "count",
                labels: {},
                points: [{ timestamp: "2026-07-06T09:00:00Z", value: 7 }],
              },
            ],
          }
        : emptyResult(),
    );

    renderCard();
    const name = screen.getByText("Total requests");
    expect((name.firstElementChild as HTMLElement).style.backgroundColor).toBe(
      seriesHue("series-0"),
    );

    fireEvent.focus(screen.getByRole("graphics-symbol"));
    expect(screen.getAllByText("Total requests")).toHaveLength(2);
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
    await user.click(screen.getByRole("button", { name: "a.example.com" }));
    await user.click(screen.getByRole("button", { name: /^b\.example\.com:/ }));
    expect(latestOptions("http_requests")).toMatchObject({
      hosts: ["a.example.com", "b.example.com"],
    });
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

  // w3-routine/237: an hourly read leaves Last hour one sample per type. The
  // chart spans the window, so the 09:00 sample sits at its start, as a dot
  // per type, not alone at the centre of a chart spanning no time.
  it("spans the window, dotting each traffic type's one hourly sample at its own time", () => {
    const hourly = (source: string, value: number) => ({
      ...trafficSeries(source, value),
      points: [{ timestamp: "2026-07-06T09:00:00Z", value }],
    });
    mockUseMetrics.mockImplementation((_resource, metric) =>
      metric === "bandwidth"
        ? {
            ...emptyResult(),
            series: [hourly("http", 4267), hourly("nat", 0)],
          }
        : emptyResult(),
    );

    renderCard();

    const chart = screen.getByRole("img", { name: /1 data point$/ });
    const plotLeft = chart.querySelector("g > line")!.getAttribute("x1");
    expect(
      Array.from(chart.querySelectorAll("circle"), (dot) => [
        dot.getAttribute("cx"),
        dot.getAttribute("fill"),
      ]),
    ).toEqual([
      [plotLeft, "var(--series-4)"],
      [plotLeft, "var(--series-8)"],
    ]);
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
    expect(badge.closest("[title]")?.getAttribute("title")).toContain(
      "Affected sources: Service-Initiated.",
    );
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
    expect(total.getAttribute("title")).toContain(
      "Affected sources: HTTP Responses.",
    );
  });
});

// w37/m924: Render's Metrics page disables Host, Path and Group by Host below
// the Pro plan behind "Requires a Pro plan or higher. Upgrade your plan", and
// reads a link's `h`, `p` and `r=host` without them; Status Code stays open.
describe("NetworkMetricsCard below Pro", () => {
  const upgradeWords = "Requires a Pro plan or higher.";

  beforeEach(() => {
    workspace.plan = "hobby";
    mockUseMetrics.mockReset();
    mockUseMetrics.mockReturnValue(emptyResult());
    mockUseMonthToDateBandwidth.mockReturnValue({
      figures: null,
      degradedSources: [],
      loading: false,
      error: undefined,
    });
  });

  /** The card as the route draws it, from a link carrying every filter. */
  function renderLinked() {
    const changes = {
      groupBy: vi.fn(),
      hosts: vi.fn(),
      paths: vi.fn(),
      statusCodes: vi.fn(),
    };
    render(
      <NetworkMetricsCard
        resource="beancount-cms"
        window={WINDOW}
        groupBy="host"
        onGroupByChange={changes.groupBy}
        hosts={["web.onbex.co"]}
        onHostsChange={changes.hosts}
        paths={["/api/*"]}
        onPathsChange={changes.paths}
        statusCodes={[]}
        onStatusCodesChange={changes.statusCodes}
      />,
    );
    return changes;
  }

  it("disables Host and Path behind Render's hint and reads a link without them", async () => {
    const user = userEvent.setup();
    renderLinked();

    for (const name of ["Host", "Path"]) {
      const filter = screen.getByRole("button", { name: filterName(name) });
      expect(filter).toBeDisabled();
      expect(filter).toHaveAccessibleName(`${name}: All`);
      expect(filter).toHaveAccessibleDescription(upgradeWords);
    }
    expect(
      screen.getByRole("button", { name: filterName("Status Code") }),
    ).toBeEnabled();
    // The link's host, path and host breakdown are set aside, so its charts
    // draw from the reads the plan includes.
    for (const metric of ["http_requests", "http_latency"]) {
      expect(latestOptions(metric)).toMatchObject({ hosts: [], paths: [] });
    }
    expect(latestOptions("http_requests")?.groupBy).toBeUndefined();
    expect(
      screen.getByRole("combobox", { name: "Group by" }),
    ).toHaveTextContent("All requests");
    expect(screen.queryByRole("button", { name: /Reset/ })).toBeNull();

    // Hovering the Host filter opens the hint, its link to the plan page.
    await user.hover(
      screen.getByRole("button", { name: filterName("Host") }).parentElement!,
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      `${upgradeWords} Upgrade your plan`,
    );
    expect(
      screen.getAllByRole("link", { name: "Upgrade your plan" })[0],
    ).toHaveAttribute("href", "/billing/update-plan");
  });

  it("opens the hint on a tap, as a touch screen has no hover", async () => {
    renderLinked();
    expect(screen.queryByRole("tooltip")).toBeNull();
    fireEvent.click(
      screen.getByRole("button", { name: filterName("Path") }).parentElement!,
    );
    expect(await screen.findByRole("tooltip")).toHaveTextContent(upgradeWords);
  });

  it("lists Group by Host disabled, and keeps Status code and Method", async () => {
    const user = userEvent.setup();
    const changes = renderLinked();
    await user.click(screen.getByRole("combobox", { name: "Group by" }));

    expect(
      screen
        .getAllByRole("option")
        .map((option) => [
          option.textContent,
          option.getAttribute("aria-disabled") === "true",
        ]),
    ).toEqual([
      ["All requests", false],
      ["Status code", false],
      ["Method", false],
      ["Host", true],
    ]);
    const host = screen.getByRole("option", { name: "Host" });
    expect(host).toHaveAccessibleDescription(upgradeWords);
    fireEvent.click(host);
    expect(changes.groupBy).not.toHaveBeenCalled();

    await user.click(screen.getByRole("option", { name: "Status code" }));
    expect(changes.groupBy).toHaveBeenCalledWith("status");
  });

  it("filters by status code on every plan", async () => {
    const user = userEvent.setup();
    const changes = renderLinked();
    await user.click(
      screen.getByRole("button", { name: filterName("Status Code") }),
    );
    await user.click(screen.getByRole("option", { name: /^404/ }));
    expect(changes.statusCodes).toHaveBeenCalledWith(["404"]);
  });

  it("says why when bex-api refuses the filters anyway", () => {
    mockUseMetrics.mockImplementation((_resource, metric) =>
      metric === "http_requests"
        ? {
            ...emptyResult(),
            error: new CombinedGraphQLErrors({
              errors: [
                {
                  message:
                    "bad request: request metrics by host or path require the Pro plan or higher; this workspace is on Hobby",
                  extensions: {
                    code: "PLAN_FEATURE_REQUIRED",
                    plan: "hobby",
                    feature: "requestFilters",
                  },
                },
              ],
            } as never),
          }
        : emptyResult(),
    );
    renderLinked();
    expect(
      screen.getByText(
        "Host and Path filters and the Host breakdown require the Pro plan or higher. This workspace is on Hobby.",
      ),
    ).toBeInTheDocument();
  });

  it("leaves a Pro workspace's filters and breakdown as they were", () => {
    workspace.plan = "pro";
    renderLinked();
    for (const name of ["Host", "Path"]) {
      const filter = screen.getByRole("button", { name: filterName(name) });
      expect(filter).toBeEnabled();
      expect(filter).not.toHaveAccessibleDescription(upgradeWords);
    }
    expect(latestOptions("http_requests")).toMatchObject({
      hosts: ["web.onbex.co"],
      paths: ["/api/*"],
      groupBy: "host",
    });
  });
});
