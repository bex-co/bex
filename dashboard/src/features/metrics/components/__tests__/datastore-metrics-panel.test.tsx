import {
  describe,
  it,
  expect,
  vi,
  beforeAll,
  beforeEach,
  afterEach,
} from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import i18n from "@/i18n/init";
import { PlainLink } from "@/test/mocks/router-link";
import { memoryStorage } from "@/test/mocks/storage";
import { a11yViolations } from "@/test/axe";
import { DatastoreMetricsPanel } from "../datastore-metrics-panel";
import { LEAD_HUE, READ_HUE, WRITE_HUE, seriesHue } from "../chart-layout";
import { formatDateTimeWithZone } from "@/common/lib/format/format-instant";
import { DatastoreMetricsSkeleton } from "@/features/metrics/components/datastore-metrics-skeleton";
import { useDatastoreMetrics } from "@/features/metrics/hooks/use-datastore-metrics";
import { useMetricsRetentionBound } from "@/features/metrics/hooks/use-metrics-retention";
import { useMetrics } from "@/features/metrics/hooks/use-metrics";
import { useMonthToDateBandwidth } from "@/features/metrics/hooks/use-month-to-date-bandwidth";
import {
  useDatabaseEvents,
  type DatabaseEventView,
} from "@/features/metrics/hooks/use-database-events";
import {
  RANGE_PRESETS,
  clusterZoomWindow,
  zoomRange,
  type CustomRange,
  type RangeBound,
  type RangeSelection,
} from "@/features/metrics/lib/range";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";
import {
  CHART_PLOT_RIGHT,
  dragAcrossChart,
  measureChart,
} from "@/test/chart-drag";
import {
  ACTIVITY_REASON,
  billingCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: PlainLink,
}));

vi.mock("@/features/metrics/hooks/use-datastore-metrics", () => ({
  useDatastoreMetrics: vi.fn(),
}));
// The Network Metrics card's reads (w6/m868) are Apollo too; their hooks
// have their own tests, so the panel's tests stub them.
vi.mock("@/features/metrics/hooks/use-metrics", () => ({
  useMetrics: vi.fn(() => ({
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
  })),
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: vi.fn(() => ({
    figures: null,
    degradedSources: [],
    loading: false,
    error: undefined,
  })),
}));
// A Postgres's events (w37/m969) are Apollo too; their hook has its own
// test, so the panel's tests set the events it answers.
vi.mock("@/features/metrics/hooks/use-database-events", () => ({
  useDatabaseEvents: vi.fn(() => eventsRead([])),
}));

/** useDatabaseEvents' answer once every page is in. */
function eventsRead(
  events: DatabaseEventView[],
  read: Partial<ReturnType<typeof useDatabaseEvents>> = {},
): ReturnType<typeof useDatabaseEvents> {
  return { events, loading: false, settled: true, ...read };
}
// The plan's window is bex-api's `metricsRetention` (Apollo); its own hook
// test covers the read, so the panel's tests set the bound it hands over.
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: vi.fn(),
}));

const mockUseDatastoreMetrics = vi.mocked(useDatastoreMetrics);
const mockUseDatabaseEvents = vi.mocked(useDatabaseEvents);
const mockUseMetricsRetentionBound = vi.mocked(useMetricsRetentionBound);

// Radix Select leans on APIs jsdom doesn't implement.
beforeAll(() => {
  Element.prototype.hasPointerCapture ??= () => false;
  Element.prototype.releasePointerCapture ??= () => {};
  Element.prototype.scrollIntoView ??= () => {};
});

const HOUR_MS = 60 * 60 * 1000;

const REPLICAS = [
  { id: "pg-ro-east", name: "east" },
  { id: "pg-ro-west", name: "west" },
];

/** A read replica's id, `<database id>-ro-<name>`, whose page it is. */
const WEST_ID = "dpg-d1abcdefghijklmnopq0-ro-west";

/** Render's three Memory lines for two instances, each in its name's hue. */
const MEMORY_HUES = [
  "Working set",
  "Resident set size (RSS)",
  "Page cache",
].flatMap((name) => Array(2).fill(seriesHue(name)));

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

function seriesResult(unit: string, values: number[], instance?: string) {
  const labels: Record<string, string> = instance ? { INSTANCE: instance } : {};
  return {
    series: [
      {
        unit,
        labels,
        points: values.map((value, i) => ({
          timestamp: new Date(1_751_800_000_000 + i * 60_000).toISOString(),
          value,
        })),
      },
    ],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
  };
}

/** One series per (instance, direction), as bex-api answers a two-series graph. */
function directionResult(
  unit: string,
  instances: string[],
): ReturnType<typeof useDatastoreMetrics> {
  return {
    ...emptyResult(),
    series: instances.flatMap((instance) =>
      // Write first: the panel orders read before write itself.
      ["write", "read"].map((direction) => ({
        unit,
        labels: { INSTANCE: instance, direction },
        points: [
          { timestamp: new Date(1_751_800_000_000).toISOString(), value: 4 },
        ],
      })),
    ),
  };
}

/** Every instance's series of a metric, read and write too for a two-series graph. */
function perInstance(
  metric: string,
  instances: string[],
): ReturnType<typeof useDatastoreMetrics> {
  if (metric.endsWith("_limit") || metric === "disk_capacity") {
    return emptyResult();
  }
  const directions = [
    "disk_activity",
    "disk_operations",
    "network_activity",
  ].includes(metric)
    ? ["read", "write"]
    : [undefined];
  return {
    ...emptyResult(),
    series: instances.flatMap((instance) =>
      directions.map((direction) => ({
        unit: "count",
        labels: {
          INSTANCE: instance,
          ...(direction ? { direction } : {}),
        } as Record<string, string>,
        points: [4, 5].map((value, i) => ({
          timestamp: new Date(1_751_800_000_000 + i * 60_000).toISOString(),
          value,
        })),
      })),
    ),
  };
}

/** A chart's section, from its title down to its chart and legend. */
function section(title: string): HTMLElement {
  return screen.getByText(title, { selector: "div.text-sm" }).closest(".mb-2")!
    .parentElement!;
}

/** The colored names under a section's chart, when it has a legend. */
function legend(title: string): string[] {
  return Array.from(section(title).querySelectorAll(".mt-1 > span")).map(
    (el) => el.textContent ?? "",
  );
}

/** The hue of each line a section's line chart draws. */
function strokes(title: string): (string | null)[] {
  return Array.from(section(title).querySelectorAll("svg path[stroke]"))
    .map((path) => path.getAttribute("stroke"))
    .filter((stroke) => stroke !== "none");
}

/** The hue of each bar segment of a section's first time bucket. */
function firstBarFills(title: string): (string | null)[] {
  const bucket = section(title).querySelector("svg g:has(> path[fill])")!;
  return Array.from(bucket.querySelectorAll("path[fill]")).map((path) =>
    path.getAttribute("fill"),
  );
}

function headings(container: HTMLElement) {
  return Array.from(container.querySelectorAll("div.text-sm.font-medium")).map(
    (el) => el.textContent,
  );
}

function errorResult() {
  return { ...emptyResult(), error: new Error("boom") };
}

// w9/m621: Render's role table gives the Billing role no "View service
// metrics"; bex-api refuses a datastore's metrics to it (can_view_activity).
// A Viewer reads them as an Admin does.
describe("DatastoreMetricsPanel per role (w9/m621)", () => {
  beforeEach(() => {
    mockUseDatastoreMetrics.mockReset();
    mockUseDatastoreMetrics.mockReturnValue(seriesResult("bytes", [1, 2]));
    mockUseMetricsRetentionBound.mockReset();
  });

  it.each(["database", "keyvalue"] as const)(
    "a Billing member sees why in a %s's panel, and no metric is read",
    (kind) => {
      vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
      render(<DatastoreMetricsPanel kind={kind} resource="dpg-abc" />);

      expect(screen.getByText(ACTIVITY_REASON)).toBeInTheDocument();
      expect(screen.queryByText("Disk")).not.toBeInTheDocument();
      expect(mockUseDatastoreMetrics).not.toHaveBeenCalled();
      expect(mockUseMetricsRetentionBound).not.toHaveBeenCalled();
    },
  );

  it("a Viewer reads the charts", () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    render(<DatastoreMetricsPanel kind="database" resource="dpg-abc" />);

    expect(screen.getByText("Disk")).toBeInTheDocument();
    expect(screen.queryByText(ACTIVITY_REASON)).not.toBeInTheDocument();
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      "dpg-abc",
      "disk",
      expect.anything(),
    );
  });
});

// w6/m1100: Render's DatabaseMetrics and Key Value metrics (its dashboard
// bundle, read 2026-12-14) open with the dismissible metrics stream banner
// and end with its words, as a service's page does; one dismissal hides the
// banner on every Metrics page.
describe("DatastoreMetricsPanel metrics stream banner and footer (w6/m1100)", () => {
  const PROMPT = "Want to stream your metrics to another observability tool?";
  beforeEach(() => {
    vi.stubGlobal("localStorage", memoryStorage());
    mockUseDatastoreMetrics.mockReset();
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    mockUseMetricsRetentionBound.mockReset();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each([
    ["database", "dpg-abc"],
    ["keyvalue", "red-abc"],
  ] as const)("shows both above and under a %s's metrics", (kind, resource) => {
    render(<DatastoreMetricsPanel kind={kind} resource={resource} />);
    const [top, bottom] = screen.getAllByText(PROMPT);
    expect(top.closest('[role="status"]')).not.toBeNull();
    expect(bottom.closest('[role="status"]')).toBeNull();
    for (const link of screen.getAllByRole("link", {
      name: "Visit Integrations",
    })) {
      expect(link).toHaveAttribute("href", "/observability#metrics-stream");
    }
    const network = screen.getByText("Outbound Bandwidth");
    expect(
      top.compareDocumentPosition(network) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      network.compareDocumentPosition(bottom) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("keeps the banner dismissed from a Postgres's page to a Key Value's", async () => {
    const { unmount } = render(
      <DatastoreMetricsPanel kind="database" resource="dpg-abc" />,
    );
    await userEvent.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(screen.getAllByText(PROMPT)).toHaveLength(1);
    unmount();

    render(<DatastoreMetricsPanel kind="keyvalue" resource="red-abc" />);
    expect(screen.getAllByText(PROMPT)).toHaveLength(1);
    expect(screen.queryByRole("button", { name: "Dismiss" })).toBeNull();
  });
});

describe("DatastoreMetricsPanel", () => {
  beforeEach(() => {
    mockUseDatastoreMetrics.mockReset();
    mockUseMetricsRetentionBound.mockReset();
  });

  // w9/m86 / w5/045: a failed metrics query must render a distinct error card,
  // not the empty "No data in range" chart that hid the wrong-identifier bug.
  it("surfaces a distinct error card when a datastore metric query fails", () => {
    mockUseDatastoreMetrics.mockReturnValue(errorResult());
    render(<DatastoreMetricsPanel kind="database" resource="dpg-abc" />);
    expect(screen.getAllByRole("alert").length).toBeGreaterThan(0);
    expect(
      screen.getAllByText("Couldn't load this metric").length,
    ).toBeGreaterThan(0);
  });

  it("fetches disk usage for both database and keyvalue kinds, connections/lag only for database", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());

    render(<DatastoreMetricsPanel kind="keyvalue" resource="sessions-cache" />);

    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "keyvalue",
      "sessions-cache",
      "disk",
      expect.not.objectContaining({ skip: true }),
    );
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "keyvalue",
      "sessions-cache",
      "disk_capacity",
      expect.not.objectContaining({ skip: true }),
    );
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "keyvalue",
      "sessions-cache",
      "db_connections",
      expect.objectContaining({ skip: true }),
    );
    // No Postgres replication-lag chart section for a keyvalue, and one
    // Active Connections chart, its own connected clients (db_connections is
    // skipped above), titled as Render titles both (w6/m459).
    expect(screen.getAllByText("Active Connections")).toHaveLength(1);
    expect(screen.queryByText("Replication Lag")).not.toBeInTheDocument();
    // But Memory (its used memory, w5/011), its memory_limit (Render's Key
    // Value Memory chart shows the plan limit, w5/m855) and the keyvalue-only
    // connections sections DO render, and their queries are not skipped.
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "keyvalue",
      "sessions-cache",
      "memory",
      expect.not.objectContaining({ skip: true }),
    );
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "keyvalue",
      "sessions-cache",
      "memory_limit",
      expect.not.objectContaining({ skip: true }),
    );
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "keyvalue",
      "sessions-cache",
      "kv_connections",
      expect.objectContaining({ skip: false }),
    );
    expect(screen.getByText("Memory")).toBeInTheDocument();
    expect(screen.getByText("Active Connections")).toBeInTheDocument();
  });

  it("skips the keyvalue connections metric for a database resource", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());

    render(<DatastoreMetricsPanel kind="database" resource="pg" />);

    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      "pg",
      "kv_connections",
      expect.objectContaining({ skip: true }),
    );
    // A database's Memory is its container's (w1/m180), not the Key Value
    // used-memory series, and the Key Value connections section stays out:
    // one Active Connections chart, its own.
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      "pg",
      "memory",
      expect.not.objectContaining({ skip: true }),
    );
    expect(screen.getByText("Memory")).toBeInTheDocument();
    expect(screen.getAllByText("Active Connections")).toHaveLength(1);
  });

  it("charts CPU and memory against their limits for a datastore", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) => {
      if (metric === "cpu") return seriesResult("cpu", [0.1, 0.2]);
      if (metric === "cpu_limit") return seriesResult("cpu", [0.5]);
      if (metric === "memory") return seriesResult("bytes", [100, 200]);
      if (metric === "memory_limit") return seriesResult("bytes", [536870912]);
      return emptyResult();
    });

    render(<DatastoreMetricsPanel kind="database" resource="pg" />);

    expect(screen.getByText("CPU")).toBeInTheDocument();
    expect(screen.getByText(/^Limit 0\.5/)).toBeInTheDocument();
    expect(screen.getByText(/^Limit 512/)).toBeInTheDocument();
  });

  it("renders disk usage with a capacity reference label", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) => {
      if (metric === "disk") return seriesResult("bytes", [1024, 2048]);
      if (metric === "disk_capacity") return seriesResult("bytes", [10240]);
      return emptyResult();
    });

    render(<DatastoreMetricsPanel kind="database" resource="pg" />);

    expect(screen.getByText("Disk")).toBeInTheDocument();
    expect(screen.getByText("Capacity 10 KiB")).toBeInTheDocument();
  });

  // w4/m91: the Capacity label reflects the datastore's logical/billed disk size
  // (bex-api now sources disk_capacity from StorageGB, not the physical PVC). A
  // near-full 1 GB Postgres shows "Capacity 1 GB" against ~810 MiB used, so its
  // fullness reads truthfully instead of ~8% of a fixed 10 GiB PVC floor.
  it("shows the logical/billed capacity, so a near-full 1 GB datastore reads near-full", () => {
    const gib = 1024 * 1024 * 1024;
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) => {
      if (metric === "disk") return seriesResult("bytes", [0.79 * gib]);
      if (metric === "disk_capacity") return seriesResult("bytes", [gib]);
      return emptyResult();
    });

    render(<DatastoreMetricsPanel kind="database" resource="dpg-abc" />);

    expect(screen.getByText("Capacity 1 GB")).toBeInTheDocument();
  });

  // Beside the Postgres autoscaling box at phone width the capacity label takes
  // a row of its own, so its slot is held while it loads.
  it("holds the capacity label's slot while it loads, and drops it when there is none", () => {
    let capacity: ReturnType<typeof useDatastoreMetrics> = {
      ...emptyResult(),
      loading: true,
    };
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      metric === "disk_capacity" ? capacity : emptyResult(),
    );
    const panel = () => (
      <DatastoreMetricsPanel kind="database" resource="dpg-abc" />
    );

    const { rerender } = render(panel());
    expect(screen.getByTestId("disk-capacity-pending")).toBeInTheDocument();
    expect(screen.queryByText(/^Capacity /)).not.toBeInTheDocument();

    capacity = seriesResult("bytes", [1024 * 1024 * 1024]);
    rerender(panel());
    expect(
      screen.queryByTestId("disk-capacity-pending"),
    ).not.toBeInTheDocument();
    expect(screen.getByText("Capacity 1 GB")).toBeInTheDocument();

    capacity = emptyResult();
    rerender(panel());
    expect(
      screen.queryByTestId("disk-capacity-pending"),
    ).not.toBeInTheDocument();
    expect(screen.queryByText(/^Capacity /)).not.toBeInTheDocument();
  });

  it("renders the active-connections chart for a database resource", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) => {
      if (metric === "db_connections")
        return seriesResult("count", [3, 5], "pg-1");
      return emptyResult();
    });

    render(<DatastoreMetricsPanel kind="database" resource="pg" />);

    expect(screen.getByText("Active Connections")).toBeInTheDocument();
  });

  // w6/m871: Render shows Replication Lag "only if your database has at
  // least one read replica"; an HA standby alone has no line.
  it("draws no Replication Lag chart and asks no lag for a database without a read replica", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());

    render(<DatastoreMetricsPanel kind="database" resource="pg" />);

    expect(screen.queryByText("Replication Lag")).not.toBeInTheDocument();
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      "pg",
      "replication_lag",
      expect.objectContaining({ skip: true }),
    );
  });

  it("charts replay and apply lag for each replica on the primary's page, and a replica's own on its page", () => {
    const lag = (replica: string, value: number) => ({
      unit: "seconds",
      labels: { INSTANCE: `pg-${replica}-1`, replica },
      points: [1_751_800_000_000, 1_751_800_060_000].map((ms) => ({
        timestamp: new Date(ms).toISOString(),
        value,
      })),
    });
    mockUseDatastoreMetrics.mockImplementation((_kind, resource, metric) => {
      if (metric !== "replication_lag" && metric !== "replication_apply_lag") {
        return emptyResult();
      }
      const replay = metric === "replication_lag";
      const west = lag("west", replay ? 0.8 : 0.1);
      return {
        ...emptyResult(),
        series:
          resource === "pg" ? [lag("east", replay ? 0.2 : 0.05), west] : [west],
      };
    });

    const { rerender } = render(
      <DatastoreMetricsPanel
        kind="database"
        resource="pg"
        readReplicas={REPLICAS}
      />,
    );

    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      "pg",
      "replication_lag",
      expect.objectContaining({ skip: false }),
    );
    expect(strokes("Replication Lag")).toEqual([
      seriesHue("east"),
      seriesHue("west"),
      seriesHue("apply-east"),
      seriesHue("apply-west"),
    ]);
    // Named in the tooltip, as Render's line charts name a series (w2/096).
    fireEvent.keyDown(within(section("Replication Lag")).getByRole("img"), {
      key: "ArrowRight",
    });
    for (const name of [
      "east replay lag",
      "west replay lag",
      "east apply lag",
      "west apply lag",
    ]) {
      expect(within(section("Replication Lag")).getByText(name)).toBeVisible();
    }

    // A replica's own page, which lists no replicas of its own, draws its
    // lag, as Render's replica Metrics does (w6/m1158).
    rerender(<DatastoreMetricsPanel kind="database" resource={WEST_ID} />);
    expect(strokes("Replication Lag")).toEqual([
      seriesHue("west"),
      seriesHue("apply-west"),
    ]);
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      WEST_ID,
      "replication_apply_lag",
      expect.objectContaining({ skip: false }),
    );
  });

  it("renders the unavailable state when Prometheus isn't wired for a database with a read replica", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      metric === "replication_lag"
        ? { ...emptyResult(), unavailable: true }
        : emptyResult(),
    );

    render(
      <DatastoreMetricsPanel
        kind="database"
        resource="pg"
        readReplicas={REPLICAS}
      />,
    );

    expect(
      within(section("Replication Lag")).getByText(
        "Metrics source not configured",
      ),
    ).toBeInTheDocument();
  });

  // w6/m871: each read replica's own metrics, read by its id, as Render
  // gives each replica its own Metrics page, its Bandwidth included (w6/261).
  // A read replica's metrics are on its own page, as on Render, which has no
  // replica selector (w6/m1158).
  it("reads a read replica's own page and its bandwidth by its id", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    render(<DatastoreMetricsPanel kind="database" resource={WEST_ID} />);

    for (const metric of ["cpu", "memory", "disk", "replication_lag"]) {
      expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
        "database",
        WEST_ID,
        metric,
        expect.not.objectContaining({ skip: true }),
      );
    }
    // Logical replication slots are the primary's.
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      WEST_ID,
      "database_replication_slot_lag",
      expect.objectContaining({ skip: true }),
    );
    // Its egress is metered under its own id, so its Network Metrics card
    // reads the replica's bandwidth and month's usage.
    expect(screen.getByText("Outbound Bandwidth")).toBeInTheDocument();
    expect(vi.mocked(useMetrics).mock.calls.at(-1)!.slice(0, 2)).toEqual([
      WEST_ID,
      "bandwidth",
    ]);
    expect(useMonthToDateBandwidth).toHaveBeenLastCalledWith(WEST_ID);
  });

  it("offers no replica selector, on a Postgres with replicas or a Key Value", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    const { rerender } = render(
      <DatastoreMetricsPanel
        kind="database"
        resource="pg"
        readReplicas={REPLICAS}
      />,
    );
    expect(
      screen.queryByRole("combobox", { name: /primary|replica/i }),
    ).not.toBeInTheDocument();
    expect(mockUseDatastoreMetrics).not.toHaveBeenCalledWith(
      "database",
      "pg-ro-west",
      expect.anything(),
      expect.anything(),
    );
    rerender(
      <DatastoreMetricsPanel
        kind="keyvalue"
        resource="red"
        readReplicas={REPLICAS}
      />,
    );
    expect(
      screen.queryByRole("combobox", { name: /primary|replica/i }),
    ).not.toBeInTheDocument();
  });

  // w6/m871: Render's Memory chart on both datastore pages.
  it.each(["database", "keyvalue"] as const)(
    "plots a %s's Working set, RSS and Page cache on its Memory chart",
    (kind) => {
      mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
        ["memory", "memory_rss", "memory_cache"].includes(metric)
          ? seriesResult("bytes", [100, 200], "pg-1")
          : emptyResult(),
      );

      render(<DatastoreMetricsPanel kind={kind} resource="pg" />);

      expect(strokes("Memory")).toEqual([
        seriesHue("Working set"),
        seriesHue("Resident set size (RSS)"),
        seriesHue("Page cache"),
      ]);
      fireEvent.keyDown(within(section("Memory")).getByRole("img"), {
        key: "ArrowRight",
      });
      for (const name of [
        "Working set",
        "Resident set size (RSS)",
        "Page cache",
      ]) {
        expect(within(section("Memory")).getByText(name)).toBeVisible();
      }
    },
  );

  // w6/m871: Render's Percentage/Total switch, Percentage first.
  it("switches CPU, the Memory lines and Disk Usage between Percentage and Total", async () => {
    const gib = 1024 * 1024 * 1024;
    mockUseDatastoreMetrics.mockImplementation(
      (_kind, _resource, metric, opts) => {
        if (metric === "disk") return seriesResult("bytes", [gib / 4]);
        if (metric === "disk_capacity") return seriesResult("bytes", [gib]);
        if (["cpu", "memory", "memory_rss", "memory_cache"].includes(metric)) {
          return opts?.percentage
            ? seriesResult("percentage", [25])
            : seriesResult(metric === "cpu" ? "cpu" : "bytes", [gib / 4]);
        }
        return emptyResult();
      },
    );
    const onPercentageChange = vi.fn();
    const panel = (percentage: boolean) => (
      <DatastoreMetricsPanel
        kind="database"
        resource="pg"
        percentage={percentage}
        onPercentageChange={onPercentageChange}
      />
    );
    const { rerender } = render(panel(true));

    expect(screen.getByRole("tab", { name: "Percentage" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    for (const metric of ["cpu", "memory", "memory_rss", "memory_cache"]) {
      expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
        "database",
        "pg",
        metric,
        expect.objectContaining({ percentage: true }),
      );
    }
    // Limits and every other graph stay absolute reads.
    for (const metric of ["cpu_limit", "memory_limit", "disk"]) {
      expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
        "database",
        "pg",
        metric,
        expect.not.objectContaining({ percentage: true }),
      );
    }
    // Each axis reads in percent, up to the 100% limit line.
    for (const title of ["CPU", "Memory", "Disk"]) {
      expect(
        within(section(title)).getAllByText(/^\d+%$/).length,
        title,
      ).toBeGreaterThan(0);
    }

    await userEvent.click(screen.getByRole("tab", { name: "Total" }));
    expect(onPercentageChange).toHaveBeenCalledWith(false);

    mockUseDatastoreMetrics.mockClear();
    rerender(panel(false));
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      "pg",
      "memory",
      expect.objectContaining({ percentage: false }),
    );
    expect(within(section("Disk")).queryAllByText(/^\d+%$/)).toEqual([]);
  });

  // w7/m430: Render's database Metrics page — disk storage, then database
  // activity, in Render's order.
  it("charts Render's five database-activity and disk graphs for a Postgres", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());

    const { container } = render(
      <DatastoreMetricsPanel kind="database" resource="pg" />,
    );

    expect(headings(container)).toEqual([
      "Disk",
      "Disk Activity",
      "Disk Operations",
      "CPU",
      "Memory",
      "Network Activity",
      "Active Connections",
      "Replication Slot Lag",
      "Replication Slot Retained WAL",
      "Transaction Exhaustion",
      "Transaction Volume",
      "Lock-Delayed Queries",
      "Database Size",
      "Outbound Bandwidth",
    ]);
    for (const metric of [
      "network_activity",
      "transaction_volume",
      "lock_delayed_queries",
      "lock_delayed_seconds",
      "disk_operations",
    ]) {
      expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
        "database",
        "pg",
        metric,
        expect.objectContaining({ skip: false }),
      );
    }
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "database",
      "pg",
      "disk_activity",
      expect.not.objectContaining({ skip: true }),
    );
  });

  it("reserves both slot charts and renders their empty state after loading", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    const ready = render(
      <DatastoreMetricsPanel kind="database" resource="pg" />,
    );
    const slotTitles = [
      "Replication Slot Lag",
      "Replication Slot Retained WAL",
    ];
    for (const title of slotTitles) {
      expect(
        within(section(title)).getByText("No logical replication slots."),
      ).toBeVisible();
    }
    ready.unmount();
    mockUseDatastoreMetrics.mockReturnValue({
      ...emptyResult(),
      loading: true,
    });
    render(<DatastoreMetricsPanel kind="database" resource="pg" />);
    for (const title of slotTitles) {
      expect(
        within(section(title)).getByRole("status", { name: "Loading…" }),
      ).toBeVisible();
      expect(
        within(section(title)).queryByText("No logical replication slots."),
      ).toBeNull();
    }
  });

  it("draws the sampled forced vacuum limit above low exhaustion values", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) => {
      if (metric === "database_transaction_exhaustion")
        return seriesResult("unitless", [0, 1]);
      if (metric === "database_transaction_exhaustion_limit")
        return seriesResult("unitless", [10, 12]);
      return emptyResult();
    });
    render(<DatastoreMetricsPanel kind="database" resource="pg" />);
    const chart = section("Transaction Exhaustion");
    expect(within(chart).getByText("Forced vacuum 12%")).toBeVisible();
    expect(
      within(chart).getByText("12%", { selector: "text" }),
    ).toBeInTheDocument();
    const threshold = chart.querySelector("svg path[stroke-dasharray='4 3']");
    expect(threshold?.getAttribute("d")).toMatch(/M[^ ]+ L/);
  });

  it("draws every database and its index series in the size chart", () => {
    const size = (database: string, bytes: number) => ({
      ...seriesResult("bytes", [bytes, bytes + 1024]).series[0],
      labels: { DATABASE_NAME: database },
    });
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) => {
      if (metric === "database_size") {
        return {
          ...emptyResult(),
          series: [size("app", 8192), size("analytics", 12288)],
        };
      }
      if (metric === "database_indexes_size") {
        return {
          ...emptyResult(),
          series: [size("app", 1024), size("analytics", 2048)],
        };
      }
      return emptyResult();
    });
    render(<DatastoreMetricsPanel kind="database" resource="pg" />);
    expect(strokes("Database Size")).toEqual([
      seriesHue("app"),
      seriesHue("analytics"),
      seriesHue("app:indexes"),
      seriesHue("analytics:indexes"),
    ]);
  });

  it("finds charts by Render's keywords and toggles the matching chart", async () => {
    const user = userEvent.setup();
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    const { container } = render(
      <DatastoreMetricsPanel kind="database" resource="pg" />,
    );
    await user.click(screen.getByRole("button", { name: "Charts" }));
    const search = screen.getByRole("combobox", { name: "Search charts" });
    for (const keyword of ["logical replication", "CDC", "WAL"]) {
      await user.clear(search);
      await user.type(search, keyword);
      expect(
        screen.getAllByRole("option").map((option) => option.textContent),
      ).toEqual(["Replication Slot Lag", "Replication Slot Retained WAL"]);
    }
    for (const keyword of ["wraparound", "XID"]) {
      await user.clear(search);
      await user.type(search, keyword);
      expect(
        screen.getAllByRole("option").map((option) => option.textContent),
      ).toEqual(["Transaction Exhaustion"]);
    }
    const exhaustion = screen.getByRole("option", {
      name: "Transaction Exhaustion",
    });
    expect(exhaustion).toHaveAttribute("aria-checked", "true");
    await user.click(exhaustion);
    expect(exhaustion).toHaveAttribute("aria-checked", "false");
    expect(
      within(container).queryByText("Transaction Exhaustion", {
        selector: "div.text-sm",
      }),
    ).toBeNull();
  });

  it("gives a Key Value Disk Activity and none of Postgres's activity graphs", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());

    const { container } = render(
      <DatastoreMetricsPanel kind="keyvalue" resource="red-x" />,
    );

    expect(headings(container)).toEqual([
      "Disk",
      "Disk Activity",
      "CPU",
      "Memory",
      "Active Connections",
      "Outbound Bandwidth",
    ]);
    for (const metric of [
      "network_activity",
      "transaction_volume",
      "lock_delayed_queries",
      "lock_delayed_seconds",
      "disk_operations",
    ]) {
      expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
        "keyvalue",
        "red-x",
        metric,
        expect.objectContaining({ skip: true }),
      );
    }
  });

  // w6/m868: Render's Postgres and Key Value Metrics pages carry a Network
  // Metrics card with Outbound Bandwidth by traffic type and its month's
  // usage, read over the panel's range; a service's disk has none.
  it.each(["database", "keyvalue"] as const)(
    "gives a %s Render's Network Metrics card, read over the panel's range",
    async (kind) => {
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      vi.mocked(useMetrics).mockClear();
      vi.mocked(useMonthToDateBandwidth).mockReturnValue({
        figures: { total: 3, http: 0, websocket: 0, nat: 3, privatelink: 0 },
        degradedSources: [],
        loading: false,
        error: undefined,
      });

      render(<DatastoreMetricsPanel kind={kind} resource="dpg-x" />);

      const card = screen
        .getByText("Network Metrics")
        .closest<HTMLElement>('[data-slot="card"]')!;
      expect(within(card).getByText("Outbound Bandwidth")).toBeInTheDocument();
      expect(
        within(card).getByText(/fixed at one data point per hour/),
      ).toBeInTheDocument();
      const usage = within(card).getByRole("region", {
        name: "Usage this month",
      });
      expect(
        within(usage).getByText("Service-Initiated").nextElementSibling,
      ).toHaveTextContent("3 MiB");
      expect(useMonthToDateBandwidth).toHaveBeenCalledWith("dpg-x");
      const diskWindow = mockUseDatastoreMetrics.mock.calls.find(
        ([, , metric]) => metric === "cpu",
      )![3]!;
      const bandwidth = vi.mocked(useMetrics).mock.calls.at(-1)!;
      expect(bandwidth[0]).toBe("dpg-x");
      expect(bandwidth[1]).toBe("bandwidth");
      expect(bandwidth[2]).toMatchObject({
        byTrafficType: true,
        resolutionSeconds: 3600,
        startTime: diskWindow.startTime,
        endTime: diskWindow.endTime,
      });
    },
  );

  // w2/103: Render's database page names the series by what they measure
  // (`getSeriesLabel`), in the legend and the tooltip, and its legend lists
  // the top of the stack first.
  it("names the two-series graphs' series as Render does, per instance once there are several", async () => {
    let instances = ["pg-1"];
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      ["disk_activity", "disk_operations", "network_activity"].includes(metric)
        ? directionResult("count", instances)
        : emptyResult(),
    );
    const panel = () => <DatastoreMetricsPanel kind="database" resource="pg" />;
    const { rerender } = render(panel());
    /** The names a section's tooltip shows for its first sample. */
    const tooltipNames = (title: string) => {
      const chart = within(section(title));
      const [bar] = chart.queryAllByRole("graphics-symbol");
      if (bar) fireEvent.focus(bar);
      else fireEvent.keyDown(chart.getByRole("img"), { key: "ArrowRight" });
      return Array.from(
        section(title).querySelectorAll(".bg-popover .truncate"),
        (name) => name.textContent,
      );
    };

    // One instance: read stacks under write, so the legend lists write
    // first; the tooltip names the same two.
    expect(legend("Disk Operations")).toEqual([
      "Write operations",
      "Read operations",
    ]);
    expect(tooltipNames("Disk Operations")).toEqual([
      "Read operations",
      "Write operations",
    ]);
    for (const title of ["Disk Activity", "Network Activity"]) {
      expect(tooltipNames(title), title).toEqual([
        "Read throughput",
        "Write throughput",
      ]);
    }

    try {
      await act(() => i18n.changeLanguage("zh"));
      expect(legend("磁盘操作")).toEqual(["写入操作", "读取操作"]);
      expect(tooltipNames("磁盘活动")).toEqual(["读取吞吐量", "写入吞吐量"]);
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }

    instances = ["pg-2", "pg-1"];
    rerender(panel());
    expect(legend("Disk Operations")).toEqual([
      "pg-2 · Write operations",
      "pg-2 · Read operations",
      "pg-1 · Write operations",
      "pg-1 · Read operations",
    ]);
    expect(tooltipNames("Network Activity")).toEqual([
      "pg-1 · Read throughput",
      "pg-1 · Write throughput",
      "pg-2 · Read throughput",
      "pg-2 · Write throughput",
    ]);
  });

  // w2/100: Render's bar chart draws its legend for one series too, named as
  // its database page names it; its line charts draw none. Lock-Delayed
  // Queries stacks the seconds waited on the count (w2/104).
  it("legends a one-instance database's Transaction Volume and Lock-Delayed Queries with Render's names, and several instances by instance", async () => {
    let instances = ["pg-1"];
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      perInstance(metric, instances),
    );
    const panel = () => <DatastoreMetricsPanel kind="database" resource="pg" />;
    const { rerender } = render(panel());
    expect(legend("Transaction Volume")).toEqual(["Transaction Volume"]);
    expect(legend("Lock-Delayed Queries")).toEqual([
      "Total time delayed (s)",
      "Queries delayed",
    ]);
    for (const title of ["Disk", "Active Connections", "Memory"]) {
      expect(legend(title), title).toEqual([]);
    }

    try {
      await act(() => i18n.changeLanguage("zh"));
      expect(legend("事务量")).toEqual(["事务量"]);
      expect(legend("锁延迟查询")).toEqual(["总延迟时间（秒）", "延迟的查询"]);
    } finally {
      await act(() => i18n.changeLanguage("en"));
    }

    instances = ["pg-1", "pg-2"];
    rerender(panel());
    // pg-2 stacks on pg-1, so the legend lists it first (w2/103).
    expect(legend("Transaction Volume")).toEqual(["pg-2", "pg-1"]);
    expect(legend("Lock-Delayed Queries")).toEqual([
      "pg-2 · Total time delayed (s)",
      "pg-1 · Total time delayed (s)",
      "pg-2 · Queries delayed",
      "pg-1 · Queries delayed",
    ]);
  });

  // w2/104: Render's Lock-Delayed Queries reads DATABASE_SLOW_LOCK_COUNT and
  // DATABASE_SLOW_LOCK_TOTAL_SECONDS together and stacks them, the count at
  // the bottom, each value printed as a plain number.
  it("stacks the seconds the delayed queries waited on their count, both as plain numbers", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      metric === "lock_delayed_queries"
        ? seriesResult("count", [2], "pg-1")
        : metric === "lock_delayed_seconds"
          ? seriesResult("seconds", [3.5], "pg-1")
          : emptyResult(),
    );
    render(<DatastoreMetricsPanel kind="database" resource="pg" />);

    const chart = within(section("Lock-Delayed Queries"));
    const [bar] = chart.getAllByRole("graphics-symbol");
    expect(bar).toHaveAccessibleName(/^5.5 /);
    fireEvent.focus(bar);
    const rows = Array.from(
      section("Lock-Delayed Queries").querySelectorAll(".bg-popover > div"),
      (row) => row.textContent,
    );
    // Each series' name and value, then the time.
    expect(rows.slice(0, 2)).toEqual([
      "Queries delayed2",
      "Total time delayed (s)3.5",
    ]);
    expect(firstBarFills("Lock-Delayed Queries")).toEqual([
      seriesHue("Queries delayed"),
      seriesHue("Total time delayed (s)"),
    ]);
  });

  // w2/096: Render's database and Key Value pages draw their line charts
  // (`Gr`) with no legend, naming each series in the tooltip, and their
  // per-bucket counts as stacked bars (`ri`) with one.
  it.each([
    [
      "database",
      [
        "Disk",
        "Disk Activity",
        "CPU",
        "Memory",
        "Active Connections",
        "Network Activity",
        "Replication Lag",
      ],
      ["Disk Operations", "Transaction Volume", "Lock-Delayed Queries"],
    ],
    [
      "keyvalue",
      ["Disk", "Disk Activity", "CPU", "Memory", "Active Connections"],
      [],
    ],
  ] as const)(
    "draws a %s's line charts with no legend and its bar charts with one",
    (kind, lines, bars) => {
      mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
        perInstance(metric, ["pg-1", "pg-2"]),
      );
      render(
        <DatastoreMetricsPanel
          kind={kind}
          resource="pg"
          readReplicas={REPLICAS}
        />,
      );

      for (const title of lines) {
        const chart = within(section(title)).getByRole("img");
        expect(chart, title).toHaveAccessibleName(/^Line chart/);
        expect(legend(title), title).toEqual([]);
      }
      for (const title of bars) {
        const chart = within(section(title)).getByRole("img");
        expect(chart, title).toHaveAccessibleName(/^Bar chart/);
        expect(legend(title), title).not.toEqual([]);
      }
      // The tooltip names each line instead.
      fireEvent.keyDown(within(section("Disk")).getByRole("img"), {
        key: "ArrowRight",
      });
      expect(within(section("Disk")).getByText("pg-2")).toBeVisible();
    },
  );

  it("gives a database's charts Render's hues: read and write, its single-series hue, and its hash of each key", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      perInstance(metric, ["pg-1", "pg-2"]),
    );
    render(
      <DatastoreMetricsPanel
        kind="database"
        resource="pg"
        readReplicas={REPLICAS}
      />,
    );

    const readWrite = [READ_HUE, WRITE_HUE, READ_HUE, WRITE_HUE];
    expect(strokes("Disk Activity")).toEqual(readWrite);
    expect(strokes("Network Activity")).toEqual(readWrite);
    expect(firstBarFills("Disk Operations")).toEqual(readWrite);
    expect(strokes("Active Connections")).toEqual([LEAD_HUE, LEAD_HUE]);
    // Each lag line by its replica; these carry none, so by place.
    expect(strokes("Replication Lag")).toEqual([
      seriesHue("series-0"),
      seriesHue("series-1"),
      seriesHue("apply-0"),
      seriesHue("apply-1"),
    ]);
    expect(firstBarFills("Transaction Volume")).toEqual([LEAD_HUE, LEAD_HUE]);
    // No fixed hue: Render keys CPU and Disk by place, Memory and
    // Lock-Delayed Queries by the name it gives the series.
    const byPlace = [seriesHue("series-0"), seriesHue("series-1")];
    expect(strokes("CPU")).toEqual(byPlace);
    expect(strokes("Disk")).toEqual(byPlace);
    expect(strokes("Memory")).toEqual(MEMORY_HUES);
    expect(firstBarFills("Lock-Delayed Queries")).toEqual([
      ...Array(2).fill(seriesHue("Queries delayed")),
      ...Array(2).fill(seriesHue("Total time delayed (s)")),
    ]);
  });

  it("gives a Key Value's charts the hues its keys hash to, as Render's page passes none", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      perInstance(metric, ["red-1", "red-2"]),
    );
    const byInstance = [seriesHue("red-1"), seriesHue("red-2")];
    const { unmount } = render(
      <DatastoreMetricsPanel kind="keyvalue" resource="red" />,
    );
    expect(strokes("Active Connections")).toEqual(byInstance);
    const [read, write] = [
      seriesHue("Read throughput"),
      seriesHue("Write throughput"),
    ];
    expect(strokes("Disk Activity")).toEqual([read, write, read, write]);
    expect(strokes("Memory")).toEqual(MEMORY_HUES);
    unmount();
  });

  it.each(["lock_delayed_queries", "lock_delayed_seconds"])(
    "says Lock-Delayed Queries needs the log store when %s does, not that the read failed",
    (unavailable) => {
      mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
        metric === unavailable
          ? { ...emptyResult(), storeUnavailable: true }
          : metric.startsWith("lock_delayed")
            ? seriesResult("count", [1])
            : emptyResult(),
      );

      render(<DatastoreMetricsPanel kind="database" resource="pg" />);

      expect(
        screen.getByText("Lock-delayed queries need the log store"),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(/Host and Path filters/),
      ).not.toBeInTheDocument();
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    },
  );

  it("shows an empty window as no data, for counts and bytes alike", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());

    render(<DatastoreMetricsPanel kind="database" resource="pg" />);

    // Every chart section without data says so; none is an error.
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(
      screen.getAllByText("No data in range").length,
    ).toBeGreaterThanOrEqual(9);
  });

  // w7/072: the panel has the service Metrics page's range picker, and every
  // read (graphs, limits, capacity) covers the range it shows. It used to send
  // no range at all, so every chart was bex-api's default last hour.
  describe("time range", () => {
    /** Each metric's read window from its latest call: span, step and poll. */
    function readWindows() {
      const latest = new Map<string, unknown>();
      for (const [, , metric, opts] of mockUseDatastoreMetrics.mock.calls) {
        latest.set(metric, {
          span: Date.parse(opts!.endTime!) - Date.parse(opts!.startTime!),
          step: opts!.resolutionSeconds,
          poll: opts!.pollIntervalMs,
        });
      }
      return latest;
    }

    it("reads every metric over Render's 12-hour default, refreshed by the window's own tick", () => {
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      render(<DatastoreMetricsPanel kind="database" resource="dpg-abc" />);

      expect(
        screen.getByRole("combobox", { name: "Time range" }),
      ).toHaveTextContent("Last 12 hours");
      const windows = readWindows();
      // Every metric a Postgres page reads, Memory's three lines (w6/m871)
      // and Lock-Delayed Queries' two (w2/104) included.
      expect(windows.size).toBe(24);
      for (const [metric, window] of windows) {
        expect([metric, window]).toEqual([
          metric,
          { span: 12 * HOUR_MS, step: 300, poll: 0 },
        ]);
      }
    });

    it.each<RangeSelection>([
      RANGE_PRESETS[0],
      {
        id: "custom",
        startTime: "2026-12-09T10:00:00Z",
        endTime: "2026-12-09T10:05:00Z",
        resolutionSeconds: 5,
      },
    ])("uses the Postgres gauge floor for a $id window", (range) => {
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      render(
        <DatastoreMetricsPanel kind="database" resource="pg" range={range} />,
      );
      const windows = readWindows();
      for (const metric of [
        "database_replication_slot_lag",
        "database_replication_slot_retained_wal",
        "database_transaction_exhaustion",
        "database_transaction_exhaustion_limit",
        "database_size",
        "database_indexes_size",
      ]) {
        expect(windows.get(metric)).toEqual(
          expect.objectContaining({ step: 30 }),
        );
      }
      expect(windows.get("db_connections")).toEqual(
        expect.objectContaining({ step: range.resolutionSeconds }),
      );
    });

    it("moves every read, limits and capacity included, to the range picked", async () => {
      const user = userEvent.setup();
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      render(<DatastoreMetricsPanel kind="keyvalue" resource="red-abc" />);

      await user.click(screen.getByRole("combobox", { name: "Time range" }));
      await user.click(screen.getByRole("option", { name: "Last 7 days" }));

      expect(
        screen.getByRole("combobox", { name: "Time range" }),
      ).toHaveTextContent("Last 7 days");
      for (const [metric, window] of readWindows()) {
        expect([metric, window]).toEqual([
          metric,
          { span: 7 * 24 * HOUR_MS, step: 5040, poll: 0 },
        ]);
      }
    });

    // w4/703: a host route threads the URL-persisted range in, so the panel
    // shows and reads the range it is given and hands a pick back to it.
    it("follows a host-controlled range and hands each pick back to the host", async () => {
      const user = userEvent.setup();
      const onRangeChange = vi.fn();
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      render(
        <DatastoreMetricsPanel
          kind="keyvalue"
          resource="red-abc"
          range={RANGE_PRESETS[2]}
          onRangeChange={onRangeChange}
        />,
      );

      expect(
        screen.getByRole("combobox", { name: "Time range" }),
      ).toHaveTextContent("Last 4 hours");
      for (const [metric, window] of readWindows()) {
        expect([metric, window]).toEqual([
          metric,
          { span: 4 * HOUR_MS, step: 120, poll: 0 },
        ]);
      }

      await user.click(screen.getByRole("combobox", { name: "Time range" }));
      await user.click(screen.getByRole("option", { name: "Last 7 days" }));

      expect(onRangeChange).toHaveBeenCalledWith(
        expect.objectContaining({ id: "7d" }),
      );
      // The host owns the range: until it passes the new one, the panel stays.
      expect(
        screen.getByRole("combobox", { name: "Time range" }),
      ).toHaveTextContent("Last 4 hours");
    });

    it("bounds the picker by the plan's metrics window and names the plans that keep more", async () => {
      const user = userEvent.setup();
      const bound: RangeBound = {
        maxSpanSeconds: 7 * 24 * 60 * 60,
        hint: "Metrics are kept for 7 days on the Hobby plan.",
      };
      mockUseMetricsRetentionBound.mockReturnValue(bound);
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      render(<DatastoreMetricsPanel kind="database" resource="dpg-x" />);

      // The window is the resource's own workspace plan's, read by its id.
      expect(mockUseMetricsRetentionBound).toHaveBeenCalledWith("dpg-x");
      await user.click(screen.getByRole("combobox", { name: "Time range" }));
      expect(
        screen.getByRole("option", { name: "Last 7 days" }),
      ).not.toHaveAttribute("aria-disabled");
      for (const name of ["Last 14 days", "Last 30 days"]) {
        expect(screen.getByRole("option", { name })).toHaveAttribute(
          "aria-disabled",
          "true",
        );
      }
      expect(screen.getByText(bound.hint!)).toBeInTheDocument();
    });

    // w4/818: Render's DatabaseMetrics and Key Value Metrics keep their
    // range picker's Open in logs (`canOpenInLogs`, default true), opening
    // `./logs` on the window the Custom picker holds, in a new tab.
    it.each([
      ["database", "dpg-abc", "/databases/dpg-abc/logs"],
      ["keyvalue", "red-abc", "/keyvalue/red-abc/logs"],
    ] as const)(
      "offers a %s's Logs on the custom window, in a new tab",
      async (kind, resource, logsPath) => {
        const user = userEvent.setup();
        mockUseDatastoreMetrics.mockReturnValue(emptyResult());
        render(<DatastoreMetricsPanel kind={kind} resource={resource} />);

        await user.click(screen.getByRole("combobox", { name: "Time range" }));
        await user.click(screen.getByRole("option", { name: /Custom/ }));
        fireEvent.change(screen.getByLabelText("Start"), {
          target: { value: "2026-07-01T00:00" },
        });
        fireEvent.change(screen.getByLabelText("End"), {
          target: { value: "2026-07-01T06:00" },
        });
        const link = screen.getByRole("link", { name: "Open in logs" });
        const href = new URL(link.getAttribute("href")!, "https://x");
        expect(href.pathname).toBe(logsPath);
        expect(Object.fromEntries(href.searchParams)).toEqual({
          range: "custom",
          rangeStart: new Date("2026-07-01T00:00").toISOString(),
          rangeEnd: new Date("2026-07-01T06:00").toISOString(),
        });
        expect(link).toHaveAttribute("target", "_blank");
      },
    );
  });

  it("reserves the database bar legends before data arrives so later charts stay put", () => {
    const titles = [
      "Disk Operations",
      "Transaction Volume",
      "Lock-Delayed Queries",
    ];
    const checkRows = () => {
      for (const title of titles) {
        expect(section(title).lastElementChild, title).toHaveClass("min-h-5");
      }
      expect(section("Database Size").lastElementChild).not.toHaveClass(
        "min-h-5",
      );
    };
    const pending = render(<DatastoreMetricsSkeleton kind="database" />);
    checkRows();
    pending.unmount();
    mockUseDatastoreMetrics.mockReturnValue({
      ...emptyResult(),
      loading: true,
    });
    const panel = () => <DatastoreMetricsPanel kind="database" resource="pg" />;
    const { rerender } = render(panel());
    checkRows();
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) =>
      perInstance(metric, ["pg-1"]),
    );
    rerender(panel());
    checkRows();
    expect(legend("Transaction Volume")).toEqual(["Transaction Volume"]);
  });

  // The route skeleton previews this panel: the same sections in the same
  // order, so nothing moves when the panel replaces it.
  it.each(["database", "keyvalue"] as const)(
    "matches its %s skeleton section for section and omits duplicate CardTitle when title is omitted",
    (kind) => {
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      const ready = render(<DatastoreMetricsPanel kind={kind} resource="r" />);
      const pending = render(<DatastoreMetricsSkeleton kind={kind} />);
      expect(headings(pending.container)).toEqual(headings(ready.container));
      // The panel's card has no title; only the Network Metrics card under
      // it has one, in both (w6/m868).
      const titles = (root: HTMLElement) =>
        Array.from(
          root.querySelectorAll('[data-slot="card-title"]'),
          (el) => el.textContent,
        );
      expect(titles(ready.container)).toEqual(["Network Metrics"]);
      expect(titles(pending.container)).toEqual(["Network Metrics"]);
      expect(
        ready.container.querySelector('[data-slot="card-header"]')?.children
          .length,
      ).toBe(1);
      expect(
        pending.container.querySelector('[data-slot="card-header"]')?.children
          .length,
      ).toBe(1);

      // Both open with the range row, and the skeleton's slot is the small
      // trigger's height (h-8 is its sm size) and grows with the same label.
      const rangeRow = (root: HTMLElement) =>
        root.querySelector("[data-slot=card-content]")!.firstElementChild!;
      expect(rangeRow(pending.container).className).toBe(
        rangeRow(ready.container).className,
      );
      const trigger = rangeRow(ready.container).querySelector(
        "[role=combobox]",
      );
      expect(trigger).toHaveClass("w-auto", "min-w-40");
      expect(trigger).toHaveAttribute("data-size", "sm");
      const slot = rangeRow(pending.container).firstElementChild!;
      expect(slot).toHaveClass("h-8", "w-auto", "min-w-40");
      expect(slot.textContent).toBe(trigger!.textContent);
    },
  );
});

// w6/m459, w6/138: Render's Active Connections chart reads the plan's
// connection limit beside its title ("Limit 250"), the whole number, for Key
// Value and Postgres alike (its DatabaseMetrics chunk, read 2026-11-18).
describe("DatastoreMetricsPanel connection limit", () => {
  const titleRow = (title: string) =>
    screen.getByText(title, { selector: ".text-sm.font-medium" })
      .parentElement as HTMLElement;

  it("reads the Key Value plan's limit beside Active Connections", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    render(
      <DatastoreMetricsPanel
        kind="keyvalue"
        resource="red-x"
        connectionLimit={1000}
      />,
    );
    expect(titleRow("Active Connections")).toHaveTextContent(
      /^Active ConnectionsLimit 1,000$/,
    );
  });

  it("reads the Postgres plan's limit beside Active Connections", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    render(
      <DatastoreMetricsPanel
        kind="database"
        resource="dpg-x"
        connectionLimit={100}
      />,
    );
    expect(titleRow("Active Connections")).toHaveTextContent(
      /^Active ConnectionsLimit 100$/,
    );
  });

  it.each(["keyvalue", "database"] as const)(
    "reads no %s limit until the plan catalog says it",
    (kind) => {
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      render(<DatastoreMetricsPanel kind={kind} resource="x" />);
      expect(titleRow("Active Connections")).toHaveTextContent(
        /^Active Connections$/,
      );
    },
  );
});

// w5/m855: an in-memory Free Key Value skips disk/disk_capacity/disk_activity
// queries, shows Render's upgrade link to /keyvalue/<id>/plan where Disk
// Activity has no data, and shows its 25 MiB memory limit. Paid and legacy
// disk-backed Free stores (inMemory=false) keep their disk charts unchanged.
describe("DatastoreMetricsPanel in-memory Free Key Value (w5/m855)", () => {
  beforeEach(() => {
    mockUseDatastoreMetrics.mockReset();
    mockUseMetricsRetentionBound.mockReset();
  });

  afterEach(async () => {
    await i18n.changeLanguage("en");
  });

  it("skips disk queries, shows Render's upgrade footer to /plan, and renders the 25 MiB memory limit", () => {
    mockUseDatastoreMetrics.mockImplementation((_kind, _resource, metric) => {
      if (metric === "memory") return seriesResult("bytes", [5 * 1024 * 1024]);
      if (metric === "memory_limit")
        return seriesResult("bytes", [25 * 1024 * 1024]);
      return emptyResult();
    });

    const { container } = render(
      <DatastoreMetricsPanel
        kind="keyvalue"
        resource="red-free123"
        inMemory
        connectionLimit={50}
      />,
    );

    // No disk metrics are requested for an in-memory Free Key Value.
    for (const metric of ["disk", "disk_capacity", "disk_activity"]) {
      expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
        "keyvalue",
        "red-free123",
        metric,
        expect.objectContaining({ skip: true }),
      );
    }
    // Memory and its 25 MiB limit are queried and displayed.
    expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
      "keyvalue",
      "red-free123",
      "memory_limit",
      expect.not.objectContaining({ skip: true }),
    );
    expect(screen.getByText("Limit 25 MiB")).toBeInTheDocument();
    expect(screen.getByText("Limit 50")).toBeInTheDocument();

    // Disk Usage is omitted; Disk Activity shows Render's empty state and upgrade footer.
    expect(headings(container)).toEqual([
      "Disk Activity",
      "CPU",
      "Memory",
      "Active Connections",
      "Outbound Bandwidth",
    ]);
    expect(
      screen.getByText("Free Key Value instances do not persist data to disk"),
    ).toBeInTheDocument();
    const note = screen.getByRole("note");
    expect(note).toHaveTextContent(
      "PaidUpgrade to a paid compute plan to unlock this feature.Upgrade",
    );
    expect(note.querySelector("[data-paid-badge]")).toHaveTextContent("Paid");
    expect(within(note).getByRole("link", { name: "Upgrade" })).toHaveAttribute(
      "href",
      "/keyvalue/red-free123/plan",
    );
  });

  // Render dims its paywall footer for PAYMENT_METHOD_REMOVED (w1/295).
  it.each([true, false])(
    "dims the upgrade footer and stops Upgrade only while the payment method is removed (%s)",
    (removed) => {
      vi.mocked(usePaymentMethodRemoved).mockReturnValue(removed);
      mockUseDatastoreMetrics.mockReturnValue(emptyResult());
      render(
        <DatastoreMetricsPanel
          kind="keyvalue"
          resource="red-free123"
          inMemory
        />,
      );
      const note = screen.getByRole("note");
      expect(note.classList.contains("opacity-50")).toBe(removed);
      expect(
        within(note).getByText("Upgrade").closest("[inert]") !== null,
      ).toBe(removed);
    },
  );

  it("keeps disk charts and queries for a disk-backed Key Value (inMemory=false)", () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());

    const { container } = render(
      <DatastoreMetricsPanel
        kind="keyvalue"
        resource="red-legacy"
        inMemory={false}
      />,
    );

    for (const metric of ["disk", "disk_capacity", "disk_activity"]) {
      expect(mockUseDatastoreMetrics).toHaveBeenCalledWith(
        "keyvalue",
        "red-legacy",
        metric,
        expect.objectContaining({ skip: false }),
      );
    }
    expect(headings(container)).toEqual([
      "Disk",
      "Disk Activity",
      "CPU",
      "Memory",
      "Active Connections",
      "Outbound Bandwidth",
    ]);
    expect(screen.queryByRole("note")).not.toBeInTheDocument();
  });

  it("passes accessibility checks and localizes the upgrade notice", async () => {
    mockUseDatastoreMetrics.mockReturnValue(emptyResult());
    const { container } = render(
      <DatastoreMetricsPanel kind="keyvalue" resource="red-free123" inMemory />,
    );
    expect(await a11yViolations(container)).toEqual([]);

    await i18n.changeLanguage("zh");
    expect(
      screen.getByText("免费 Key Value 实例不会将数据持久化到磁盘"),
    ).toBeInTheDocument();
    expect(
      screen.getByText("升级到付费计算套餐以解锁此功能。"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "升级" })).toHaveAttribute(
      "href",
      "/keyvalue/red-free123/plan",
    );
  });
});

// w37/m925: a Postgres's and a Key Value's charts zoom the page on a drag, as
// Render's.
describe("DatastoreMetricsPanel zoom", () => {
  beforeEach(() => {
    mockUseDatastoreMetrics.mockReset();
    mockUseMetricsRetentionBound.mockReset();
    mockUseDatastoreMetrics.mockReturnValue(seriesResult("bytes", [1, 2, 3]));
  });

  function dragAcrossFirstChart() {
    const [svg] = screen.getAllByRole("img", { name: /^Line chart/ });
    dragAcrossChart(measureChart(svg), CHART_PLOT_RIGHT, 0);
  }

  it.each([
    ["database", "dpg-abc"],
    ["keyvalue", "red-abc"],
  ] as const)(
    "hands a drag across a %s's chart to the host as its custom range",
    (kind, resource) => {
      const onRangeChange = vi.fn();
      render(
        <DatastoreMetricsPanel
          kind={kind}
          resource={resource}
          range={RANGE_PRESETS[2]}
          onRangeChange={onRangeChange}
        />,
      );

      dragAcrossFirstChart();

      // The samples' three minutes.
      expect(onRangeChange).toHaveBeenCalledWith({
        id: "custom",
        startTime: new Date(1_751_800_000_000).toISOString(),
        endTime: new Date(1_751_800_000_000 + 2 * 60_000).toISOString(),
        resolutionSeconds: 1,
      });
    },
  );
});

// w37/m969: a Postgres's Metrics charts mark its events, as Render's do, and a
// count badge zooms the page to its cluster; a Key Value's carry none.
describe("DatastoreMetricsPanel event markers", () => {
  // The charts' three samples a minute apart, and a custom range over them.
  const T0 = 1_751_800_000_000;
  const RANGE: CustomRange = {
    id: "custom",
    startTime: new Date(T0).toISOString(),
    endTime: new Date(T0 + 2 * 60_000).toISOString(),
    resolutionSeconds: 60,
  };
  const at = (seconds: number) => new Date(T0 + seconds * 1000).toISOString();
  const dbEvent = (
    id: string,
    type: string,
    seconds: number,
    details: Partial<NonNullable<DatabaseEventView["details"]>> = {},
  ): DatabaseEventView => ({
    __typename: "ServiceEvent",
    id,
    type,
    timestamp: at(seconds),
    details: {
      __typename: "ServiceEventDetails",
      coverageEnd: null,
      enabled: null,
      leaderId: null,
      message: null,
      oom: null,
      reasonCode: null,
      planFrom: null,
      planTo: null,
      user: null,
      system: null,
      runtimeInSeconds: null,
      backupFailureReason: null,
      sourceDatabaseId: null,
      targetTime: null,
      actor: null,
      suspendedByUser: null,
      resumedByUser: null,
      ...details,
    },
  });
  // A backup and a restart two seconds apart share a count badge; a failover
  // a minute on stands alone; an outage before the range marks nothing.
  const EVENTS = [
    dbEvent("evt-backup", "postgres_backup_completed", 30),
    dbEvent("evt-restart", "postgres_restarted", 32),
    dbEvent("evt-failover", "postgres_cluster_leader_changed", 100, {
      leaderId: "dpg-abc-2",
    }),
    dbEvent("evt-before", "postgres_unavailable", -3600),
  ];

  beforeEach(() => {
    mockUseDatastoreMetrics.mockReset();
    mockUseMetricsRetentionBound.mockReset();
    mockUseDatabaseEvents.mockReset();
    mockUseDatastoreMetrics.mockReturnValue(seriesResult("bytes", [1, 2, 3]));
    mockUseDatabaseEvents.mockReturnValue(eventsRead(EVENTS));
  });

  function renderPanel(kind: "database" | "keyvalue", onRangeChange = vi.fn()) {
    render(
      <DatastoreMetricsPanel
        kind={kind}
        resource="dpg-abc"
        range={RANGE}
        onRangeChange={onRangeChange}
      />,
    );
    return onRangeChange;
  }

  it("marks every chart of a Postgres with its events in the range, in Render's words", () => {
    renderPanel("database");

    expect(mockUseDatabaseEvents).toHaveBeenLastCalledWith("dpg-abc", {
      startTime: RANGE.startTime,
      endTime: RANGE.endTime,
      windowKey: `custom:${RANGE.startTime}:${RANGE.endTime}`,
      include: undefined,
      skip: false,
    });
    const charts = screen.getAllByRole("img", {
      name: /^(Line|Bar) chart/,
    });
    const strips = screen.getAllByRole("list", { name: "Database events" });
    // Every chart, the Outbound Bandwidth one included, has its strip: a
    // count badge for the pair and the failover's own badge.
    expect(strips).toHaveLength(charts.length);
    for (const strip of strips) {
      const badges = within(strip).getAllByRole("listitem");
      expect(badges).toHaveLength(2);
      expect(
        within(badges[0]).getByRole("button", { name: "Zoom to 2 events" }),
      ).toHaveTextContent("2");
      // A single event's badge selects it in the timeline (w37/m1007).
      expect(
        within(badges[1]).getByRole("button", {
          name: "HA failover completed",
          pressed: false,
        }),
      ).toBeInTheDocument();
    }
    expect(within(strips[0]).queryByRole("link")).toBeNull();
  });

  it("names a single badge's event in its tooltip on focus, and what its click does", async () => {
    renderPanel("database");
    const [strip] = screen.getAllByRole("list", { name: "Database events" });
    const failover = within(strip).getByRole("button", {
      name: "HA failover completed",
    });

    act(() => failover.focus());

    expect(within(strip).getByText("HA failover completed")).toBeVisible();
    expect(
      within(strip).getByText("Click to view event details"),
    ).toBeVisible();
  });

  // Render pads a cluster under 5 minutes by 10 s each side, then widens a
  // window under 30 s to 30 s about its middle: 0:20–0:42 reads 0:16–0:46.
  const CLUSTER = zoomRange(...clusterZoomWindow([T0 + 30_000, T0 + 32_000]));

  it("zooms the page to a count badge's cluster on a click", async () => {
    const onRangeChange = renderPanel("database");
    const [strip] = screen.getAllByRole("list", { name: "Database events" });

    await userEvent.click(
      within(strip).getByRole("button", { name: "Zoom to 2 events" }),
    );

    expect(CLUSTER).toMatchObject({ startTime: at(16), endTime: at(46) });
    expect(onRangeChange).toHaveBeenCalledWith(CLUSTER);
  });

  it("zooms from the keyboard too, and says so in its tooltip", async () => {
    const onRangeChange = renderPanel("database");
    const [strip] = screen.getAllByRole("list", { name: "Database events" });
    const badge = within(strip).getByRole("button", {
      name: "Zoom to 2 events",
    });

    act(() => badge.focus());
    expect(within(strip).getByText("Click to view 2 events")).toBeVisible();
    expect(within(strip).getByText("Backup completed")).toBeVisible();
    expect(within(strip).getByText("Database restarted")).toBeVisible();
    await userEvent.keyboard("{Enter}");

    expect(onRangeChange).toHaveBeenCalledWith(CLUSTER);
  });

  it("marks nothing on a Key Value's charts, as Render's", () => {
    renderPanel("keyvalue");

    expect(mockUseDatabaseEvents).toHaveBeenLastCalledWith(
      "dpg-abc",
      expect.objectContaining({ skip: true }),
    );
    expect(screen.queryAllByRole("list", { name: "Database events" })).toEqual(
      [],
    );
    expect(screen.queryByRole("button", { name: /^Zoom to/ })).toBeNull();
  });
});

// w37/m1007: a Postgres's Metrics has Render's events picker, its event
// timeline beside the charts, and a single badge selecting its event there.
describe("DatastoreMetricsPanel events picker, timeline and selection", () => {
  const T0 = 1_751_800_000_000;
  const RANGE: CustomRange = {
    id: "custom",
    startTime: new Date(T0 - 2 * 86_400_000).toISOString(),
    endTime: new Date(T0 + 2 * 60_000).toISOString(),
    resolutionSeconds: 60,
  };
  const at = (seconds: number) => new Date(T0 + seconds * 1000).toISOString();
  const dbEvent = (
    id: string,
    type: string,
    seconds: number,
    details: Partial<NonNullable<DatabaseEventView["details"]>> = {},
  ): DatabaseEventView => ({
    __typename: "ServiceEvent",
    id,
    type,
    timestamp: at(seconds),
    details: {
      __typename: "ServiceEventDetails",
      coverageEnd: null,
      enabled: null,
      leaderId: null,
      message: null,
      oom: null,
      reasonCode: null,
      planFrom: null,
      planTo: null,
      user: null,
      system: null,
      runtimeInSeconds: null,
      backupFailureReason: null,
      sourceDatabaseId: null,
      targetTime: null,
      actor: null,
      suspendedByUser: null,
      resumedByUser: null,
      ...details,
    },
  });
  const RESTART = dbEvent("evt-restart", "postgres_restarted", 30, {
    user: { __typename: "EventUser", email: "me@example.com" },
  });
  const FAILOVER = dbEvent(
    "evt-failover",
    "postgres_cluster_leader_changed",
    100,
    {
      leaderId: "dpg-abc-2",
    },
  );
  // A day before: under its own day heading.
  const BACKUP = dbEvent("evt-backup", "postgres_backup_failed", -86_400);
  const EVENTS = [FAILOVER, RESTART, BACKUP];

  beforeEach(() => {
    mockUseDatastoreMetrics.mockReset();
    mockUseMetricsRetentionBound.mockReset();
    mockUseDatabaseEvents.mockReset();
    mockUseDatastoreMetrics.mockReturnValue(seriesResult("bytes", [1, 2, 3]));
    mockUseDatabaseEvents.mockReturnValue(eventsRead(EVENTS));
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  function renderPanel(
    props: Partial<Parameters<typeof DatastoreMetricsPanel>[0]> = {},
  ) {
    const onEventTypesChange = vi.fn();
    const onEventChange = vi.fn();
    const view = render(
      <DatastoreMetricsPanel
        kind="database"
        resource="dpg-abc"
        range={RANGE}
        onRangeChange={vi.fn()}
        onEventTypesChange={onEventTypesChange}
        onEventChange={onEventChange}
        viewerEmail="me@example.com"
        {...props}
      />,
    );
    return { ...view, onEventTypesChange, onEventChange };
  }
  const lastRead = () => mockUseDatabaseEvents.mock.lastCall?.[1];
  const timeline = () =>
    screen.queryByRole("region", { name: "Event timeline" });
  const openPicker = () =>
    userEvent.click(screen.getByRole("button", { name: /^Events/ }));

  describe("events picker", () => {
    it("lists Render's groups and types in its order, every type picked as the page opens", async () => {
      renderPanel();
      expect(screen.getByRole("button", { name: /^Events/ })).toHaveTextContent(
        "32",
      );
      expect(lastRead()).toMatchObject({ include: undefined, skip: false });

      await openPicker();
      const menu = screen.getByRole("dialog", { name: "Events" });
      const boxes = within(menu).getAllByRole("checkbox");
      expect(boxes.map((b) => b.getAttribute("aria-label"))).toEqual([
        "All events",
        "Database Status",
        "Database Available",
        "Database Resumed",
        "Database Suspended",
        "Database Created",
        "Database Restarted",
        "Database Unavailable",
        "Backups",
        "Backup Started",
        "Backup Completed",
        "Backup Failed",
        "Restore Succeeded",
        "Restore Failed",
        "WAL Archive Failed",
        "PITR",
        "PITR Checkpoint Started",
        "PITR Checkpoint Completed",
        "PITR Checkpoint Failed",
        "Upgrades",
        "Upgrade Started",
        "Upgrade Succeeded",
        "Upgrade Failed",
        "High Availability",
        "HA Failover",
        "HA Status Changed",
        "Read Replica Stale",
        "Read Replicas Changed",
        "Maintenance",
        "Maintenance Started",
        "Maintenance Ended",
        "Configuration",
        "Connection Pool Changed",
        "Connection Pool Toggled",
        "Credentials Created",
        "Credentials Deleted",
        "Disk Autoscaling Changed",
        "Disk Size Changed",
        "Parameter Overrides Changed",
        "Plan Changed",
      ]);
      for (const box of boxes) expect(box).toBeChecked();
    });

    it("reads only the picked types through include, and writes them to et", async () => {
      const { onEventTypesChange } = renderPanel();
      await openPicker();

      await userEvent.click(
        screen.getByRole("checkbox", { name: "Database Restarted" }),
      );

      const { include } = lastRead() ?? {};
      expect(include).toHaveLength(27);
      expect(include).not.toContain("postgres_restarted");
      expect(onEventTypesChange).toHaveBeenLastCalledWith(
        expect.not.stringContaining("DatabaseRestarted"),
      );
      expect(
        screen.getByRole("checkbox", { name: "All events" }),
      ).toHaveAttribute("data-state", "indeterminate");
      expect(
        screen.getByRole("checkbox", { name: "Database Status" }),
      ).toHaveAttribute("data-state", "indeterminate");

      // The group's checkbox clears it while any of it is picked …
      await userEvent.click(
        screen.getByRole("checkbox", { name: "Database Status" }),
      );
      expect(lastRead()?.include).not.toContain("postgres_available");
      // … and picks it all again from none, back to every type.
      await userEvent.click(
        screen.getByRole("checkbox", { name: "Database Status" }),
      );
      expect(lastRead()).toMatchObject({ include: undefined, skip: false });
      expect(onEventTypesChange).toHaveBeenLastCalledWith(undefined);
    });

    it("reads nothing when nothing is picked, or only types bex never emits, and marks nothing", async () => {
      const { onEventTypesChange } = renderPanel();
      await openPicker();

      await userEvent.click(
        screen.getByRole("checkbox", { name: "All events" }),
      );
      expect(lastRead()).toMatchObject({ skip: true });
      // Render's URL drops et for no pick too.
      expect(onEventTypesChange).toHaveBeenLastCalledWith(undefined);
      expect(screen.getByRole("button", { name: /^Events/ })).toHaveTextContent(
        "0",
      );

      await userEvent.click(
        screen.getByRole("checkbox", { name: "Maintenance" }),
      );
      expect(lastRead()).toMatchObject({ skip: true });
      expect(onEventTypesChange).toHaveBeenLastCalledWith(
        "MaintenanceStarted,MaintenanceEnded",
      );
    });

    it("opens on the pick a link names, keeping only the types the list has", () => {
      renderPanel({ eventTypes: "DatabaseRestarted,Bogus" });
      expect(lastRead()).toMatchObject({
        include: ["postgres_restarted"],
        skip: false,
      });
      expect(screen.getByRole("button", { name: /^Events/ })).toHaveTextContent(
        "1",
      );
    });

    it("reads an et naming none of the types as nothing picked", () => {
      renderPanel({ eventTypes: "Bogus" });
      expect(lastRead()).toMatchObject({ skip: true });
    });

    it("follows a link that changes et while the page is open", () => {
      const view = renderPanel({ eventTypes: "DatabaseRestarted" });
      view.rerender(
        <DatastoreMetricsPanel
          kind="database"
          resource="dpg-abc"
          range={RANGE}
          eventTypes="DatabasePlanChanged"
          onEventTypesChange={view.onEventTypesChange}
        />,
      );
      expect(lastRead()).toMatchObject({ include: ["plan_changed"] });
    });

    it("searches the types by label and Render's keywords, and says when nothing matches", async () => {
      renderPanel();
      await openPicker();
      const search = screen.getByRole("searchbox", { name: "Search events" });

      await userEvent.type(search, "reboot");
      expect(
        screen
          .getAllByRole("checkbox")
          .map((b) => b.getAttribute("aria-label")),
      ).toEqual(["All events", "Database Status", "Database Restarted"]);

      await userEvent.clear(search);
      await userEvent.type(search, "zzz");
      expect(screen.getByText("No matching results.")).toBeVisible();
      await press(
        userEvent.setup(),
        screen.getByRole("button", { name: "Reset search" }),
      );
      expect(search).toHaveValue("");
      expect(search).toHaveFocus();
      expect(screen.getAllByRole("checkbox")).toHaveLength(40);
    });

    it("collapses a group behind its count", async () => {
      renderPanel();
      await openPicker();

      await userEvent.click(
        screen.getByRole("button", { name: "Hide Backups items" }),
      );
      const show = screen.getByRole("button", { name: "Show Backups items" });
      expect(show).toHaveAttribute("aria-expanded", "false");
      expect(
        screen.queryByRole("checkbox", { name: "Backup Started" }),
      ).toBeNull();
      expect(
        screen.getByRole("checkbox", { name: "Backups" }).closest("label"),
      ).toHaveTextContent("Backups6");
    });

    it("is a Postgres's only: a Key Value's page has no picker, timeline or selection", () => {
      renderPanel({ kind: "keyvalue" });
      expect(screen.queryByRole("button", { name: /^Events/ })).toBeNull();
      expect(
        screen.queryByRole("button", { name: /event timeline$/ }),
      ).toBeNull();
      expect(timeline()).toBeNull();
      expect(
        screen.queryAllByRole("list", { name: "Database events" }),
      ).toEqual([]);
    });
  });

  describe("event timeline", () => {
    it("lists the events newest first under a heading per day, beside the charts", () => {
      renderPanel();
      const panel = timeline();
      expect(panel).not.toBeNull();
      expect(
        within(panel!).getByRole("heading", {
          level: 3,
          name: "Event timeline",
        }),
      ).toBeVisible();
      const days = within(panel!).getAllByRole("heading", { level: 4 });
      expect(days.map((d) => d.textContent)).toEqual([
        "July 6, 2025",
        "July 5, 2025",
      ]);
      const rows = within(panel!).getAllByRole("button");
      expect(rows.map((r) => r.textContent)).toEqual([
        expect.stringContaining("HA failover completed"),
        expect.stringContaining("Database restarted"),
        expect.stringContaining("Backup failed"),
      ]);
      // A success's or a failure's status icon at its right; none for a
      // neutral event.
      expect(rows[0].querySelector("svg")).not.toBeNull();
      expect(rows[1].querySelector("svg")).toBeNull();
      expect(rows[2].querySelector("svg")).not.toBeNull();
    });

    it("orders, groups by day and times a WAL archive failure at its coverage end", () => {
      // Detected on July 6 (T0 + 100s = 2025-07-06T00:01:40Z, after RESTART),
      // while its coverage ended on July 5 (T0 - 86_400s + 60s = 2025-07-05T00:01:00Z).
      // Render places it under July 5, ahead of BACKUP, timed at coverageEnd.
      const coverageEnd = at(-86_400 + 60);
      const walFailed = dbEvent("evt-wal", "postgres_wal_archive_failed", 100, {
        coverageEnd,
      });
      mockUseDatabaseEvents.mockReturnValue(
        eventsRead([walFailed, RESTART, BACKUP]),
      );
      renderPanel();
      const panel = timeline()!;
      const days = within(panel).getAllByRole("heading", { level: 4 });
      expect(days.map((d) => d.textContent)).toEqual([
        "July 6, 2025",
        "July 5, 2025",
      ]);
      const rows = within(panel).getAllByRole("button");
      expect(rows.map((r) => r.textContent)).toEqual([
        expect.stringContaining("Database restarted"),
        expect.stringContaining("WAL archive failed"),
        expect.stringContaining("Backup failed"),
      ]);
      expect(rows[1].querySelector("time")).toHaveAttribute(
        "dateTime",
        coverageEnd,
      );
      // July 5's heading sits directly above WAL archive failed and Backup failed.
      const july5Section = days[1].parentElement!;
      expect(
        within(july5Section)
          .getAllByRole("button")
          .map((r) => r.textContent),
      ).toEqual([
        expect.stringContaining("WAL archive failed"),
        expect.stringContaining("Backup failed"),
      ]);
    });

    it("hides and shows with Render's toggle", async () => {
      renderPanel();
      const hide = screen.getByRole("button", {
        name: "Hide event timeline",
        pressed: true,
      });

      await userEvent.click(hide);
      expect(timeline()).toBeNull();
      await userEvent.click(
        screen.getByRole("button", {
          name: "Show event timeline",
          pressed: false,
        }),
      );
      expect(timeline()).not.toBeNull();
    });

    it.each([
      [800, "starts closed on a page under 920 pixels wide"],
      [500, "starts closed, as an overlay, under 768"],
    ])("%i: %s", async (width) => {
      vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
        new DOMRect(0, 0, width, 400),
      );
      renderPanel();
      expect(timeline()).toBeNull();

      await userEvent.click(
        screen.getByRole("button", { name: "Show event timeline" }),
      );
      expect(timeline()).not.toBeNull();
      const close = screen.queryByRole("button", { name: "Collapse timeline" });
      if (width < 768) {
        await userEvent.click(close!);
        expect(timeline()).toBeNull();
      } else {
        expect(close).toBeNull();
      }
    });

    it("says it has been quiet for the range, Render's words", () => {
      mockUseDatabaseEvents.mockReturnValue(eventsRead([]));
      renderPanel({ range: RANGE_PRESETS.find((p) => p.id === "12h") });
      expect(within(timeline()!).getByText("No events")).toBeVisible();
      expect(
        within(timeline()!).getByText("It’s been quiet for last 12 hours."),
      ).toBeVisible();
      expect(
        within(timeline()!).queryByRole("button", { name: "Reset filters" }),
      ).toBeNull();
    });

    it("offers Reset filters while nothing is picked, picking every type again", async () => {
      // The read is skipped, so the hook answers no events.
      mockUseDatabaseEvents.mockReturnValue(eventsRead([]));
      const { onEventTypesChange } = renderPanel({ eventTypes: "Bogus" });
      expect(lastRead()).toMatchObject({ skip: true });

      await press(
        userEvent.setup(),
        within(timeline()!).getByRole("button", { name: "Reset filters" }),
      );
      // The link goes: the keyboard is on the picker (w3-routine/343).
      expect(screen.getByRole("button", { name: /^Events \d/ })).toHaveFocus();
      expect(lastRead()).toMatchObject({ include: undefined, skip: false });
      expect(onEventTypesChange).toHaveBeenLastCalledWith(undefined);
    });

    it("shows a skeleton while the first page loads", () => {
      mockUseDatabaseEvents.mockReturnValue(
        eventsRead([], { loading: true, settled: false }),
      );
      renderPanel();
      expect(
        within(timeline()!).getByRole("status", { name: "Loading events…" }),
      ).toBeInTheDocument();
    });

    it("says which part of the window the 2,000-event cap left unread", () => {
      const loadedFrom = Date.parse(BACKUP.timestamp!);
      mockUseDatabaseEvents.mockReturnValue(eventsRead(EVENTS, { loadedFrom }));
      renderPanel();
      expect(
        within(timeline()!).getByText(/^Events before .+ aren’t loaded\.$/),
      ).toBeVisible();
    });

    it("says older events are not loaded when the loaded ones hold none of the window", () => {
      mockUseDatabaseEvents.mockReturnValue(
        eventsRead([dbEvent("evt-later", "postgres_created", 3600)], {
          loadedFrom: T0 + 3_600_000,
        }),
      );
      renderPanel();
      expect(
        within(timeline()!).getByText("Older events not loaded"),
      ).toBeVisible();
      expect(
        within(timeline()!).getByText(/^Loaded events start at .+\.$/),
      ).toBeVisible();
    });

    it("highlights the badges of the event a row is hovered over", async () => {
      renderPanel();
      const [strip] = screen.getAllByRole("list", { name: "Database events" });
      const badge = () =>
        within(strip)
          .getByRole("button", { name: "HA failover completed" })
          .querySelector("[data-hovered]");
      expect(badge()).toBeNull();

      await userEvent.hover(
        within(timeline()!).getByRole("button", { name: /HA failover/ }),
      );
      expect(badge()).not.toBeNull();
      await userEvent.unhover(timeline()!);
      expect(badge()).toBeNull();
    });

    // w36/m1150: only the badge strips read the hovered event.
    it("re-renders neither the panel nor its charts while a row is hovered", async () => {
      renderPanel();
      const strips = screen.getAllByRole("list", { name: "Database events" });
      const hoveredBadges = () =>
        strips.filter((strip) =>
          within(strip)
            .getByRole("button", { name: "HA failover completed" })
            .querySelector("[data-hovered]"),
        );
      // The panel reads its events, and every chart its series, each render.
      const reads = () => [
        mockUseDatabaseEvents.mock.calls.length,
        mockUseDatastoreMetrics.mock.calls.length,
      ];
      const before = reads();

      await userEvent.hover(
        within(timeline()!).getByRole("button", { name: /HA failover/ }),
      );
      expect(hoveredBadges()).toHaveLength(strips.length);
      await userEvent.hover(
        within(timeline()!).getByRole("button", { name: /restarted/i }),
      );
      expect(hoveredBadges()).toHaveLength(0);
      await userEvent.unhover(timeline()!);

      expect(reads()).toEqual(before);
    });
  });

  describe("selection", () => {
    it("selects a single badge's event in the URL, and a second click deselects it", async () => {
      const { onEventChange, rerender } = renderPanel();
      const [strip] = screen.getAllByRole("list", { name: "Database events" });

      await userEvent.click(
        within(strip).getByRole("button", { name: "HA failover completed" }),
      );
      expect(onEventChange).toHaveBeenLastCalledWith(FAILOVER.timestamp);

      rerender(
        <DatastoreMetricsPanel
          kind="database"
          resource="dpg-abc"
          range={RANGE}
          event={FAILOVER.timestamp!}
          onEventChange={onEventChange}
        />,
      );
      const [selectedStrip] = screen.getAllByRole("list", {
        name: "Database events",
      });
      const pressed = within(selectedStrip).getByRole("button", {
        name: "HA failover completed",
        pressed: true,
      });
      await userEvent.click(pressed);
      expect(onEventChange).toHaveBeenLastCalledWith(undefined);
    });

    it("opens a closed timeline on a badge's selection", async () => {
      renderPanel();
      await userEvent.click(
        screen.getByRole("button", { name: "Hide event timeline" }),
      );
      const [strip] = screen.getAllByRole("list", { name: "Database events" });
      await userEvent.click(
        within(strip).getByRole("button", { name: "HA failover completed" }),
      );
      expect(timeline()).not.toBeNull();
    });

    it("selects a row's event", async () => {
      const { onEventChange } = renderPanel();
      await userEvent.click(
        within(timeline()!).getByRole("button", { name: /Database restarted/ }),
      );
      expect(onEventChange).toHaveBeenLastCalledWith(RESTART.timestamp);
    });

    it("shows the selected event with Back focused, its details, and Render's keys", async () => {
      const { onEventChange } = renderPanel({ event: RESTART.timestamp! });
      const panel = timeline()!;

      const back = within(panel).getByRole("button", {
        name: "Return to overview",
      });
      expect(back).toHaveFocus();
      expect(
        within(panel).getByRole("heading", {
          level: 3,
          name: "Database restarted",
        }),
      ).toBeVisible();
      expect(within(panel).getByText("Trigger")).toBeVisible();
      expect(within(panel).getByText("Restarted by you")).toBeVisible();

      await userEvent.keyboard("{ArrowLeft}");
      expect(onEventChange).toHaveBeenLastCalledWith(BACKUP.timestamp);
      await userEvent.keyboard("n");
      expect(onEventChange).toHaveBeenLastCalledWith(FAILOVER.timestamp);
      await userEvent.keyboard("{End}");
      expect(onEventChange).toHaveBeenLastCalledWith(BACKUP.timestamp);
      await userEvent.click(
        within(panel).getByRole("button", { name: /Previous/ }),
      );
      expect(onEventChange).toHaveBeenLastCalledWith(BACKUP.timestamp);
      await userEvent.keyboard("{Escape}");
      expect(onEventChange).toHaveBeenLastCalledWith(undefined);
    });

    it("opens on a link's event once it loads, and drops one none of the events has once all are in", () => {
      vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
        new DOMRect(0, 0, 800, 400),
      );
      const { onEventChange } = renderPanel({ event: FAILOVER.timestamp! });
      // A link opens the timeline where the page would start it closed.
      expect(
        within(timeline()!).getByRole("heading", {
          level: 3,
          name: "HA failover completed",
        }),
      ).toBeVisible();
      expect(within(timeline()!).getByText("dpg-abc-2")).toBeVisible();
      expect(onEventChange).not.toHaveBeenCalled();
    });

    it("drops a selected event the read no longer has once every page is in, and not before", () => {
      mockUseDatabaseEvents.mockReturnValue(
        eventsRead(EVENTS, { settled: false }),
      );
      const missing = at(55);
      const view = renderPanel({ event: missing });
      expect(view.onEventChange).not.toHaveBeenCalled();

      mockUseDatabaseEvents.mockReturnValue(eventsRead(EVENTS));
      view.rerender(
        <DatastoreMetricsPanel
          kind="database"
          resource="dpg-abc"
          range={RANGE}
          event={missing}
          onEventChange={view.onEventChange}
        />,
      );
      expect(view.onEventChange).toHaveBeenLastCalledWith(undefined);
    });

    it("drops the selection when the picker stops reading its type", async () => {
      const { onEventChange } = renderPanel({ event: RESTART.timestamp! });
      mockUseDatabaseEvents.mockImplementation((_id, options) =>
        eventsRead(
          options.include ? EVENTS.filter((e) => e !== RESTART) : EVENTS,
        ),
      );
      await openPicker();
      await userEvent.click(
        screen.getByRole("checkbox", { name: "Database Restarted" }),
      );
      expect(onEventChange).toHaveBeenLastCalledWith(undefined);
    });
  });

  describe("a selected event's details", () => {
    function selected(event: DatabaseEventView, plan?: string) {
      mockUseDatabaseEvents.mockReturnValue(eventsRead([event]));
      renderPanel({ event: event.timestamp!, plan });
      return timeline()!;
    }

    it("names who restarted it when that is another member", () => {
      const panel = selected(
        dbEvent("evt-r", "postgres_restarted", 10, {
          user: { __typename: "EventUser", email: "ops@example.com" },
        }),
      );
      // Their avatar sits before their email, as on Render.
      expect(panel).toHaveTextContent(/Restarted by .?ops@example\.com/);
      expect(within(panel).queryByText("Restarted by you")).toBeNull();
    });

    it("names who started an upgrade", () => {
      const panel = selected(
        dbEvent("evt-u", "postgres_upgrade_started", 10, {
          user: { __typename: "EventUser", email: "me@example.com" },
        }),
      );
      expect(within(panel).getByText("Started by you")).toBeVisible();
    });

    it("shows a plan change's From and To, and Update compute plan while the database is on its new plan", () => {
      const panel = selected(
        dbEvent("evt-p", "plan_changed", 10, {
          planFrom: "basic_256mb",
          planTo: "pro_4gb",
        }),
        "pro_4gb",
      );
      expect(within(panel).getByText("basic_256mb")).toBeVisible();
      expect(within(panel).getByText("pro_4gb")).toBeVisible();
      const update = within(panel).getByRole("link", {
        name: "Update compute plan",
      });
      expect(update).toHaveAttribute("href", "/databases/dpg-abc/plan");
      expect(update).toHaveAttribute("target", "_blank");
    });

    it("offers no plan update when the database has moved on", () => {
      const panel = selected(
        dbEvent("evt-p", "plan_changed", 10, {
          planFrom: "basic_256mb",
          planTo: "pro_4gb",
        }),
        "pro_8gb",
      );
      expect(within(panel).queryByRole("link")).toBeNull();
    });

    it("explains an outage the database's memory caused, and a WAL archive failure", () => {
      let panel = selected(
        dbEvent("evt-o", "postgres_unavailable", 10, {
          oom: true,
          reasonCode: "oom_killed",
        }),
      );
      expect(
        within(panel).getByRole("heading", {
          level: 3,
          name: "Database unavailable (OOM)",
        }),
      ).toBeVisible();
      expect(
        within(panel).getByText("The database ran out of memory."),
      ).toBeVisible();
      cleanup();
      panel = selected(dbEvent("evt-w", "postgres_wal_archive_failed", 10));
      expect(within(panel).getByText("About")).toBeVisible();
      expect(panel).toHaveTextContent(
        "bex couldn't archive write-ahead log (WAL) files after this time.",
      );
    });

    it("shows no details for a type Render gives none", () => {
      const panel = selected(
        dbEvent("evt-c", "postgres_credentials_created", 10),
      );
      expect(panel.querySelector("dl")).toBeNull();
    });

    // w37/m1013: Render's Trigger rows for a suspend and a resume.
    const member = (email: string) => ({
      __typename: "EventUser" as const,
      email,
    });

    it("names the member behind a suspend or a resume by email, the viewer's own too", () => {
      let panel = selected(
        dbEvent("evt-s", "suspender_added", 10, {
          actor: "user",
          suspendedByUser: member("ops@example.com"),
        }),
      );
      expect(
        within(panel).getByRole("heading", {
          level: 3,
          name: "Suspended by team member",
        }),
      ).toBeVisible();
      expect(within(panel).getByText("Trigger")).toBeVisible();
      expect(panel).toHaveTextContent(
        /Manually suspended by .?ops@example\.com/,
      );
      cleanup();
      panel = selected(
        dbEvent("evt-r", "suspender_removed", 10, {
          actor: "user",
          resumedByUser: member("me@example.com"),
        }),
      );
      expect(
        within(panel).getByRole("heading", {
          level: 3,
          name: "Resumed by you",
        }),
      ).toBeVisible();
      expect(panel).toHaveTextContent(/Manually resumed by .?me@example\.com/);
    });

    it("gives billing's suspension and its end their Trigger, and a storage-full one none", () => {
      let panel = selected(
        dbEvent("evt-b", "suspender_added", 10, { actor: "billing" }),
      );
      expect(
        within(panel).getByRole("heading", {
          level: 3,
          name: "Suspended by bex",
        }),
      ).toBeVisible();
      expect(within(panel).getByText("Billing")).toBeVisible();
      cleanup();
      panel = selected(
        dbEvent("evt-l", "suspender_removed", 10, { actor: "billing" }),
      );
      expect(
        within(panel).getByText("Billing Suspension Resolved"),
      ).toBeVisible();
      cleanup();
      panel = selected(
        dbEvent("evt-a", "suspender_added", 10, { actor: "admin" }),
      );
      expect(
        within(panel).getByRole("heading", {
          level: 3,
          name: "Suspended by bex",
        }),
      ).toBeVisible();
      expect(panel.querySelector("dl")).toBeNull();
    });

    // w37/m1114: Render's details for HA changes, backups, PITR checkpoints
    // and restores.
    it("names who changed HA, or bex for a system trigger, and shows nothing when empty", () => {
      let panel = selected(
        dbEvent("evt-ha-me", "postgres_ha_status_changed", 10, {
          message: "High availability enabled",
          user: member("me@example.com"),
        }),
      );
      expect(within(panel).getByText("Trigger")).toBeVisible();
      expect(within(panel).getByText("Changed by you")).toBeVisible();
      cleanup();

      panel = selected(
        dbEvent("evt-ha-other", "postgres_ha_status_changed", 10, {
          message: "High availability disabled",
          user: member("ops@example.com"),
        }),
      );
      expect(panel).toHaveTextContent(/Changed by .?ops@example\.com/);
      cleanup();

      panel = selected(
        dbEvent("evt-ha-sys", "postgres_ha_status_changed", 10, {
          message: "High availability disabled",
          system: true,
        }),
      );
      expect(within(panel).getByText("Trigger")).toBeVisible();
      expect(within(panel).getByText("bex")).toBeVisible();
      cleanup();

      panel = selected(
        dbEvent("evt-ha-empty", "postgres_ha_status_changed", 10),
      );
      expect(panel.querySelector("dl")).toBeNull();
    });

    it("shows a backup's starter, duration and failure reason in Render's order, and omits zero duration or unknown reasons", () => {
      let panel = selected(
        dbEvent("evt-bs", "postgres_backup_started", 10, {
          user: member("me@example.com"),
        }),
      );
      expect(within(panel).getByText("Trigger")).toBeVisible();
      expect(within(panel).getByText("Started by you")).toBeVisible();
      expect(within(panel).queryByText("Duration")).toBeNull();
      cleanup();

      panel = selected(
        dbEvent("evt-bc", "postgres_backup_completed", 10, {
          user: member("ops@example.com"),
          runtimeInSeconds: 95,
        }),
      );
      const terms = [...panel.querySelectorAll("dt")].map(
        (el) => el.textContent,
      );
      expect(terms).toEqual(["Trigger", "Duration"]);
      expect(panel).toHaveTextContent(/Started by .?ops@example\.com/);
      expect(within(panel).getByText("1m 35s")).toBeVisible();
      cleanup();

      panel = selected(
        dbEvent("evt-bf", "postgres_backup_failed", 10, {
          user: member("me@example.com"),
          runtimeInSeconds: 7200,
          backupFailureReason: "TIMED_OUT",
        }),
      );
      expect(
        [...panel.querySelectorAll("dt")].map((el) => el.textContent),
      ).toEqual(["Trigger", "Duration", "Reason"]);
      expect(within(panel).getByText("Started by you")).toBeVisible();
      expect(within(panel).getByText("2h")).toBeVisible();
      expect(within(panel).getByText("Timed out")).toBeVisible();
      cleanup();

      panel = selected(
        dbEvent("evt-bf-retries", "postgres_backup_failed", 10, {
          runtimeInSeconds: 0,
          backupFailureReason: "RETRIES_EXHAUSTED",
        }),
      );
      expect(
        [...panel.querySelectorAll("dt")].map((el) => el.textContent),
      ).toEqual(["Reason"]);
      expect(within(panel).getByText("Failed on every retry")).toBeVisible();
      cleanup();

      panel = selected(
        dbEvent("evt-bf-unknown", "postgres_backup_failed", 10, {
          runtimeInSeconds: null,
          backupFailureReason: "UNKNOWN_CODE",
        }),
      );
      expect(panel.querySelector("dl")).toBeNull();
    });

    it("shows a PITR checkpoint's duration and failure reason without a Trigger row", () => {
      let panel = selected(
        dbEvent("evt-pc", "postgres_pitr_checkpoint_completed", 10, {
          runtimeInSeconds: 45,
          user: member("ops@example.com"),
        }),
      );
      expect(
        [...panel.querySelectorAll("dt")].map((el) => el.textContent),
      ).toEqual(["Duration"]);
      expect(within(panel).getByText("45s")).toBeVisible();
      cleanup();

      panel = selected(
        dbEvent("evt-pf", "postgres_pitr_checkpoint_failed", 10, {
          runtimeInSeconds: 185,
          backupFailureReason: "TIMED_OUT",
        }),
      );
      expect(
        [...panel.querySelectorAll("dt")].map((el) => el.textContent),
      ).toEqual(["Duration", "Reason"]);
      expect(within(panel).getByText("3m 5s")).toBeVisible();
      expect(within(panel).getByText("Timed out")).toBeVisible();
    });

    it("links a restore's source database and formats its target time, omitting missing or year-1 targets", () => {
      const targetIso = "2026-07-16T15:30:00Z";
      let panel = selected(
        dbEvent("evt-rs", "postgres_restore_succeeded", 10, {
          sourceDatabaseId: "dpg-source123",
          targetTime: targetIso,
        }),
      );
      expect(
        [...panel.querySelectorAll("dt")].map((el) => el.textContent),
      ).toEqual(["Source database", "Restored to"]);
      const sourceLink = within(panel).getByRole("link", {
        name: "dpg-source123",
      });
      expect(sourceLink).toHaveAttribute("href", "/databases/dpg-source123");
      expect(sourceLink).toHaveAttribute("target", "_blank");
      expect(
        within(panel).getByText(formatDateTimeWithZone(targetIso, "en")!),
      ).toBeVisible();
      cleanup();

      // Restoring to latest omits targetTime -> only Source database renders.
      panel = selected(
        dbEvent("evt-rs-latest", "postgres_restore_succeeded", 10, {
          sourceDatabaseId: "dpg-source123",
          targetTime: null,
        }),
      );
      expect(
        [...panel.querySelectorAll("dt")].map((el) => el.textContent),
      ).toEqual(["Source database"]);
      cleanup();

      // Year 1 sentinel (Go zero time) is omitted like Render's ye().
      panel = selected(
        dbEvent("evt-rs-zero", "postgres_restore_succeeded", 10, {
          sourceDatabaseId: "dpg-source123",
          targetTime: "0001-01-01T00:00:00Z",
        }),
      );
      expect(
        [...panel.querySelectorAll("dt")].map((el) => el.textContent),
      ).toEqual(["Source database"]);
      cleanup();

      // Missing both omits the details list; postgres_restore_failed has none.
      panel = selected(
        dbEvent("evt-rs-empty", "postgres_restore_succeeded", 10),
      );
      expect(panel.querySelector("dl")).toBeNull();
      cleanup();

      panel = selected(
        dbEvent("evt-rf", "postgres_restore_failed", 10, {
          sourceDatabaseId: "dpg-source123",
          targetTime: targetIso,
        }),
      );
      expect(panel.querySelector("dl")).toBeNull();
    });
  });

  it("marks and lists a suspend and a resume with Render's titles, and Database Suspended alone reads suspensions", async () => {
    const SUSPEND = dbEvent("evt-suspend", "suspender_added", 40, {
      actor: "user",
      suspendedByUser: { __typename: "EventUser", email: "me@example.com" },
    });
    const RESUME = dbEvent("evt-resume", "suspender_removed", 70, {
      actor: "billing",
    });
    mockUseDatabaseEvents.mockReturnValue(eventsRead([RESUME, SUSPEND]));
    renderPanel();
    const [strip] = screen.getAllByRole("list", { name: "Database events" });
    expect(
      within(strip).getByRole("button", { name: "Suspended by you" }),
    ).toBeVisible();
    expect(
      within(strip).getByRole("button", { name: "Resumed by bex" }),
    ).toBeVisible();
    expect(
      within(timeline()!).getByRole("button", { name: /Suspended by you/ }),
    ).toBeVisible();

    await openPicker();
    await userEvent.click(screen.getByRole("checkbox", { name: "All events" }));
    await userEvent.click(
      screen.getByRole("checkbox", { name: "Database Suspended" }),
    );
    expect(lastRead()?.include).toEqual(["suspender_added"]);
  });
});
