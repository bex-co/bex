import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { memoryStorage } from "@/test/mocks/storage";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { formatTimeWindow } from "@/common/lib/format";
import { Route } from "../services.$serviceId.metrics";
import { ServiceMetricsPage } from "@/features/services/components/service-metrics-page";
import { ServiceMetricsSkeleton } from "@/features/services/components/service-metrics-skeleton";
import { expectSameSections } from "@/test/page-sections";
import { EVENT_TIMELINE_PENDING_CLASS } from "@/features/metrics/components/event-timeline-skeleton";
import { TIMELINE_OPEN_FROM } from "@/features/metrics/hooks/use-event-timeline-state";
import {
  CLEARED_SERVICE_METRICS_SEARCH,
  mergeServiceMetricsSearch,
  type ServiceMetricsSearch,
} from "@/features/metrics/lib/metrics-search";
import type { ServiceView } from "@/features/services/types";
import type { UseServerResult } from "@/features/services/hooks/use-server";
import { useServiceWindowEvents } from "@/features/events/hooks/use-service-window-events";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  ACTIVITY_REASON,
  billingCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

// The metrics stream banner's Visit Integrations (w6/m1100) is a router
// Link: render it as its anchor where no router is around the page.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));
// The page composes the two chart cards; their internals (Apollo queries,
// chart rendering) are covered by their own tests — stub them so this test
// stays about the w5/m48 type-gating decision: which cards a type gets, and
// the step each card reads the page's window at (w22/108).
vi.mock("@/features/metrics/components/application-metrics-card", () => ({
  ApplicationMetricsCard: ({
    runsInstances,
    shellEligible,
    diskSizeGB,
    window,
  }: {
    runsInstances: boolean;
    shellEligible?: boolean;
    diskSizeGB?: number | null;
    window: { resolutionSeconds?: number };
  }) => (
    <p data-step={window.resolutionSeconds}>
      application card{runsInstances ? "" : " (parked)"}
      {shellEligible ? " (shell)" : ""}
      {diskSizeGB != null ? ` (disk ${diskSizeGB} GB)` : ""}
    </p>
  ),
}));
// It draws one real empty chart, so the page's empty state shows through.
vi.mock("@/features/metrics/components/network-metrics-card", async () => {
  const { EmptyChart } =
    await import("@/features/metrics/components/svg-line-chart");
  return {
    NetworkMetricsCard: ({
      servesRequests,
      markers,
      window,
    }: {
      servesRequests?: boolean;
      markers?: unknown[];
      window: { resolutionSeconds?: number };
    }) => (
      <div
        data-serves-requests={String(servesRequests)}
        data-markers={markers ? "yes" : "no"}
        data-step={window.resolutionSeconds}
      >
        network card
        <EmptyChart />
      </div>
    ),
  };
});
vi.mock("@/features/metrics/components/free-application-metrics-card", () => ({
  FreeApplicationMetricsCard: ({ serviceId }: { serviceId: string }) => (
    <p>free card {serviceId}</p>
  ),
}));
vi.mock("@/features/metrics/components/metrics-filters", () => ({
  MetricsFilters: ({
    events,
    range,
    presets,
    logsPath,
  }: {
    events?: unknown;
    range: { id: string };
    presets?: { id: string }[];
    logsPath?: string;
  }) => (
    <p
      data-events={events ? "yes" : "no"}
      data-range={range.id}
      data-logs-path={logsPath ?? "none"}
      // No presets: RangeSelect's own default, the full ladder.
      data-presets={
        presets
          ? presets.map((p) => p.id).join(",")
          : "30m,1h,4h,12h,24h,2d,7d,14d,30d"
      }
    >
      filters
    </p>
  ),
}));
vi.mock("@/features/events/components/event-timeline", () => ({
  EventTimeline: () => <p>timeline</p>,
}));
vi.mock("@/features/events/hooks/use-service-window-events", () => ({
  useServiceWindowEvents: vi.fn(() => ({ events: [] })),
}));

const serverState: UseServerResult = {
  service: null,
  loading: false,
  error: undefined,
  stale: false,
  refetch: vi.fn(async () => []),
};
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => serverState,
}));

beforeEach(() => {
  serverState.service = null;
  serverState.loading = false;
  vi.mocked(useServiceWindowEvents).mockClear();
});

// w9/m621: Render's role table gives the Billing role no "View service
// metrics"; bex-api refuses every metric read to it (can_view_activity). A
// Viewer reads the page as an Admin does.
describe("ServiceMetricsPage per role (w9/m621)", () => {
  const webService = {
    id: "srv-1",
    type: "web_service",
    suspended: false,
    phase: "Running",
  } as ServiceView;

  it("a Billing member sees why: no filter, card or chart marker reads", () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    serverState.service = webService;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText(ACTIVITY_REASON)).toBeInTheDocument();
    for (const part of ["filters", "application card", "network card"]) {
      expect(screen.queryByText(part)).not.toBeInTheDocument();
    }
    expect(useServiceWindowEvents).not.toHaveBeenCalled();
  });

  it("a Viewer reads the charts and their event markers", () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    serverState.service = webService;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("filters")).toBeInTheDocument();
    expect(screen.getByText("application card")).toBeInTheDocument();
    expect(screen.getByText("network card")).toBeInTheDocument();
    expect(screen.queryByText(ACTIVITY_REASON)).not.toBeInTheDocument();
    expect(useServiceWindowEvents).toHaveBeenCalledWith(
      "srv-1",
      expect.anything(),
    );
  });
});

describe("metrics range search contract (w6/065)", () => {
  const validate = Route.options.validateSearch as (
    search: Record<string, unknown>,
  ) => ServiceMetricsSearch;

  it("round-trips a picked preset and a valid custom window through the URL", () => {
    expect(validate({ range: "30d" })).toEqual({ range: "30d" });
    expect(
      validate({
        range: "custom",
        rangeStart: "2026-07-01T00:00:00.000Z",
        rangeEnd: "2026-07-01T06:00:00.000Z",
      }),
    ).toEqual({
      range: "custom",
      rangeStart: "2026-07-01T00:00:00.000Z",
      rangeEnd: "2026-07-01T06:00:00.000Z",
    });
  });

  it("keeps Render's ares and rres as whole seconds, and drops what bex-api cannot take (w22/108)", () => {
    expect(validate({ ares: 60, rres: "1800" })).toEqual({
      ares: 60,
      rres: 1800,
    });
    for (const bad of [0, -240, 1.5, "", " ", "4m", "NaN", 2 ** 31, null]) {
      expect(validate({ ares: bad, rres: bad })).toStrictEqual(
        CLEARED_SERVICE_METRICS_SEARCH,
      );
    }
  });

  it("keeps ares and rres through a range change, as Render's URL writer does (w22/108)", () => {
    const prev = validate({ range: "12h", ares: 60, rres: 1800 });
    expect(
      mergeServiceMetricsSearch(prev, {
        range: "7d",
        rangeStart: undefined,
        rangeEnd: undefined,
      }),
    ).toEqual({ range: "7d", ares: 60, rres: 1800 });
  });

  it("rejects malformed values so the 12h default still applies", () => {
    expect(validate({})).toStrictEqual(CLEARED_SERVICE_METRICS_SEARCH);
    expect(validate({ range: "6h" })).toStrictEqual(
      CLEARED_SERVICE_METRICS_SEARCH,
    ); // retired id
    expect(validate({ range: "custom" })).toStrictEqual(
      CLEARED_SERVICE_METRICS_SEARCH,
    ); // no bounds
    // The Logs page's `r` Render range alias is deliberately not honored as a
    // time range here: Render's Metrics uses `t` for time and `r` for request
    // aggregation (`status_code`, `method`, `host`).
    expect(validate({ r: "1h" })).toStrictEqual(CLEARED_SERVICE_METRICS_SEARCH);
  });
});

describe("ServiceMetricsPage (w5/m48 — static sites get no pod metrics)", () => {
  it("shows both cards for a web service", () => {
    serverState.service = {
      id: "srv-1",
      type: "web_service",
      suspended: false,
      phase: "Running",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("application card")).toBeInTheDocument();
    expect(screen.getByText("network card")).toBeInTheDocument();
  });

  // w4/717: Shell actions on Memory/CPU follow the Shell page and Logs tab's
  // eligibility rule (`Boolean(service.sshAddress)`).
  it("enables Shell actions on the Application card only when the service has an sshAddress (w4/717)", () => {
    serverState.service = {
      id: "srv-1",
      type: "web_service",
      suspended: false,
      phase: "Running",
      sshAddress: "srv-1@ssh.bex.co",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("application card (shell)")).toBeInTheDocument();
  });

  // w5/m125: a parked service's current-limit read is empty for want of a pod,
  // so the card must not read it as "no limit configured".
  it("tells the Application card when the service is parked", () => {
    serverState.service = {
      id: "srv-1",
      type: "web_service",
      suspended: false,
      phase: "Hibernated",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("application card (parked)")).toBeInTheDocument();
  });

  it("hides the Application (CPU/memory) card for a static site", () => {
    serverState.service = {
      id: "srv-1",
      type: "static_site",
      phase: "Running",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.queryByText("application card")).not.toBeInTheDocument();
    // Outbound Bandwidth alone: Render's request charts are web-only (w4/766).
    expect(screen.getByText("network card")).toHaveAttribute(
      "data-serves-requests",
      "false",
    );
  });

  it("holds the Application card until the type is known (never fires pod queries for a static site)", () => {
    serverState.service = null;
    serverState.loading = true;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.queryByText("application card")).not.toBeInTheDocument();
    expect(screen.getByText("network card")).toBeInTheDocument();
  });

  // w4/m236 t007: when the service resolves after first render, the
  // Application card must appear exactly once — a duplicate sibling
  // key={serviceId} (Application + Network) left the overwritten fiber's DOM
  // mounted and frozen beside its fresh replacement.
  it("renders exactly one Application card when the service resolves after first render", () => {
    const consoleError = vi
      .spyOn(console, "error")
      .mockImplementation(() => {});
    try {
      serverState.service = null;
      serverState.loading = true;
      const { rerender } = render(<ServiceMetricsPage serviceId="srv-1" />);
      expect(screen.queryByText("application card")).not.toBeInTheDocument();

      serverState.service = {
        id: "srv-1",
        type: "web_service",
        suspended: false,
        phase: "Running",
      } as ServiceView;
      serverState.loading = false;
      rerender(<ServiceMetricsPage serviceId="srv-1" />);

      expect(screen.getAllByText("application card")).toHaveLength(1);
      expect(screen.getAllByText("network card")).toHaveLength(1);
      // The production duplicate was a fiber leaked by react-dom's keyed
      // reconciliation; React names the cause itself. The stubbed DOM does
      // not reproduce the leak, so pin the warning too: duplicate sibling
      // keys must never come back.
      const duplicateKeyWarning = consoleError.mock.calls.some((args) =>
        args.some((a) => typeof a === "string" && a.includes("same key")),
      );
      expect(duplicateKeyWarning).toBe(false);
    } finally {
      consoleError.mockRestore();
    }
  });
});

// w3/103: Render's cron job Metrics page (CronJobMetrics) is the range picker
// and Network Metrics → Outbound Bandwidth, with no event data for the chart.
describe("ServiceMetricsPage for a cron job (w3/103)", () => {
  it("shows the range picker and Outbound Bandwidth only", () => {
    serverState.service = {
      id: "crn-1",
      type: "cron_job",
      suspended: false,
      phase: "Running",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId="crn-1" />);

    // The toolbar has no event filter or timeline toggle, so no timeline.
    expect(screen.getByText("filters")).toHaveAttribute("data-events", "no");
    expect(screen.queryByText("timeline")).not.toBeInTheDocument();
    expect(screen.queryByText(/application card/)).not.toBeInTheDocument();
    const network = screen.getByText("network card");
    expect(network).toHaveAttribute("data-serves-requests", "false");
    expect(network).toHaveAttribute("data-markers", "no");
    expect(useServiceWindowEvents).not.toHaveBeenCalled();
  });

  it.each([
    ["web_service", "true"],
    ["private_service", "false"],
    ["background_worker", "false"],
  ])(
    "keeps a %s's event controls, markers and Application card",
    (type, servesRequests) => {
      serverState.service = {
        id: "srv-1",
        type,
        suspended: false,
        phase: "Running",
      } as ServiceView;
      render(<ServiceMetricsPage serviceId="srv-1" />);

      expect(screen.getByText("filters")).toHaveAttribute("data-events", "yes");
      expect(screen.getByText("application card")).toBeInTheDocument();
      const network = screen.getByText("network card");
      expect(network).toHaveAttribute("data-serves-requests", servesRequests);
      expect(network).toHaveAttribute("data-markers", "yes");
      expect(useServiceWindowEvents).toHaveBeenCalledWith(
        "srv-1",
        expect.anything(),
      );
    },
  );

  it("keeps a static site's event controls and markers", () => {
    serverState.service = {
      id: "srv-1",
      type: "static_site",
      phase: "Running",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("filters")).toHaveAttribute("data-events", "yes");
    expect(screen.getByText("network card")).toHaveAttribute(
      "data-markers",
      "yes",
    );
  });
});

// w4/818: Render's ServiceMetrics and CronJobMetrics offer Open in logs on
// the service's Logs (`./logs`), a static site's included (w4/828).
describe("ServiceMetricsPage's Open in logs (w4/818)", () => {
  it.each([
    ["web_service", "srv-1"],
    ["private_service", "srv-1"],
    ["background_worker", "srv-1"],
    ["cron_job", "crn-1"],
  ])("hands a %s's toolbar its Logs page", (type, id) => {
    serverState.service = {
      id,
      type,
      suspended: false,
      phase: "Running",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId={id} />);

    expect(screen.getByText("filters")).toHaveAttribute(
      "data-logs-path",
      `/services/${id}/logs`,
    );
  });

  it("hands a static site's toolbar its Logs page under /static", () => {
    serverState.service = {
      id: "srv-1",
      type: "static_site",
      phase: "Running",
    } as ServiceView;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("filters")).toHaveAttribute(
      "data-logs-path",
      "/static/srv-1/logs",
    );
  });

  it("hands none before the service loads", () => {
    serverState.service = null;
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("filters")).toHaveAttribute(
      "data-logs-path",
      "none",
    );
  });
});

// w4/m728: Render's ServiceMetrics reads isFree (the plan is named Free) and
// then draws no Application Metrics, Total Requests or Response Times: only
// Outbound Bandwidth, then the greyed Application Metrics card.
describe("ServiceMetricsPage on Free (w4/m728)", () => {
  function service(overrides: Partial<ServiceView>): ServiceView {
    return {
      id: "srv-1",
      type: "web_service",
      plan: "free",
      suspended: false,
      phase: "Running",
      ...overrides,
    } as ServiceView;
  }

  it("draws Outbound Bandwidth, then the upgrade card, and no CPU or memory card", () => {
    serverState.service = service({});
    render(<ServiceMetricsPage serviceId="srv-1" />);

    // The Application card is the page's only CPU, memory and instance
    // reader; the Free card reads nothing (its own test).
    expect(screen.queryByText(/application card/)).not.toBeInTheDocument();
    const network = screen.getByText("network card");
    expect(network).toHaveAttribute("data-serves-requests", "false");
    const free = screen.getByText("free card srv-1");
    expect(
      network.compareDocumentPosition(free) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    // The toolbar, the timeline and the bandwidth chart's markers stay.
    expect(screen.getByText("filters")).toHaveAttribute("data-events", "yes");
    expect(network).toHaveAttribute("data-markers", "yes");
  });

  it("keeps the card while a Free service sleeps or is suspended", () => {
    serverState.service = service({ phase: "Hibernated" });
    const { unmount } = render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(screen.getByText("free card srv-1")).toBeInTheDocument();
    unmount();

    serverState.service = service({ suspended: true, phase: "Suspended" });
    render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(screen.getByText("free card srv-1")).toBeInTheDocument();
    expect(screen.queryByText(/application card/)).not.toBeInTheDocument();
  });

  it.each([
    ["a paid web service", { plan: "starter" }, "application card", "true"],
    [
      "a suspended paid web service",
      { plan: "standard", suspended: true, phase: "Suspended" },
      "application card (parked)",
      "true",
    ],
    ["an untiered web service", { plan: null }, "application card", "true"],
  ])("leaves %s's page as it was", (_name, overrides, card, servesRequests) => {
    serverState.service = service(overrides as Partial<ServiceView>);
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText(card)).toBeInTheDocument();
    expect(screen.getByText("network card")).toHaveAttribute(
      "data-serves-requests",
      servesRequests,
    );
    expect(screen.queryByText(/free card/)).not.toBeInTheDocument();
  });

  it("leaves a static site and a cron job on their own pages", () => {
    serverState.service = service({ type: "static_site" });
    const { unmount } = render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(screen.queryByText(/free card/)).not.toBeInTheDocument();
    expect(screen.getByText("network card")).toHaveAttribute(
      "data-serves-requests",
      "false",
    );
    unmount();

    serverState.service = service({ type: "cron_job" });
    render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(screen.queryByText(/free card/)).not.toBeInTheDocument();
  });
});

// w4/766: Render's `ut(hasBandwidthOnly)` leaves Last 30 minutes, Last hour
// and Last 4 hours out of the picker on a page whose only chart is Outbound
// Bandwidth (a Free service's, a static site's), and the page shows a link's
// shorter range as Last 12 hours. A cron job's `CronJobMetrics` keeps them.
describe("ServiceMetricsPage's range picker on a bandwidth-only page (w4/766)", () => {
  const BANDWIDTH_ONLY = "12h,24h,2d,7d,14d,30d";
  const FULL = `30m,1h,4h,${BANDWIDTH_ONLY}`;

  function renderWith(service: Partial<ServiceView>, range?: string) {
    serverState.service = {
      id: "srv-1",
      suspended: false,
      phase: "Running",
      ...service,
    } as ServiceView;
    render(
      <ServiceMetricsPage
        serviceId="srv-1"
        search={{
          ...CLEARED_SERVICE_METRICS_SEARCH,
          range: range as ServiceMetricsSearch["range"],
        }}
        onSearchChange={vi.fn()}
      />,
    );
    return screen.getByText("filters");
  }

  it.each([
    ["a Free web service", { type: "web_service", plan: "free" }],
    ["a static site", { type: "static_site" }],
    ["a Free static site", { type: "static_site", plan: "free" }],
  ])("offers %s Last 12 hours to Last 30 days", (_name, service) => {
    const filters = renderWith(service);
    expect(filters).toHaveAttribute("data-presets", BANDWIDTH_ONLY);
    expect(filters).toHaveAttribute("data-range", "12h");
  });

  it.each(["30m", "1h", "4h"])(
    "opens a Free web service's ?range=%s on Last 12 hours",
    (range) => {
      expect(
        renderWith({ type: "web_service", plan: "free" }, range),
      ).toHaveAttribute("data-range", "12h");
    },
  );

  it("opens a static site's ?range=1h on Last 12 hours", () => {
    expect(renderWith({ type: "static_site" }, "1h")).toHaveAttribute(
      "data-range",
      "12h",
    );
  });

  it("keeps a wider range a link names", () => {
    expect(
      renderWith({ type: "web_service", plan: "free" }, "7d"),
    ).toHaveAttribute("data-range", "7d");
  });

  it.each([
    ["a paid web service", { type: "web_service", plan: "starter" }],
    ["an untiered web service", { type: "web_service", plan: null }],
    ["a private service", { type: "private_service", plan: "starter" }],
    ["a background worker", { type: "background_worker", plan: "starter" }],
    ["a cron job", { type: "cron_job", plan: "starter" }],
  ])("leaves %s the full ladder and its ?range=30m", (_name, service) => {
    const filters = renderWith(service as Partial<ServiceView>, "30m");
    expect(filters).toHaveAttribute("data-presets", FULL);
    expect(filters).toHaveAttribute("data-range", "30m");
  });
});

// w22/108: Render's ServiceMetrics reads Total Requests and Response Times at
// its range's request resolution and the Application charts at its app
// resolution (its metrics chunk's `$` and `Q`, read 2026-12-20), and a link's
// `rres` and `ares` replace either on every range.
describe("ServiceMetricsPage's steps (w22/108)", () => {
  const NOW = Date.parse("2026-12-01T12:00:00.000Z");

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(NOW);
    serverState.service = {
      id: "srv-1",
      type: "web_service",
      suspended: false,
      phase: "Running",
      plan: "pro",
      createdAt: "2026-01-01T00:00:00.000Z",
    } as ServiceView;
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  function renderSteps(search: Partial<ServiceMetricsSearch>) {
    render(
      <ServiceMetricsPage
        serviceId="srv-1"
        search={{ ...CLEARED_SERVICE_METRICS_SEARCH, ...search }}
        onSearchChange={vi.fn()}
      />,
    );
    return {
      app: screen.getByText("application card").getAttribute("data-step"),
      request: screen.getByText("network card").getAttribute("data-step"),
    };
  }

  it.each([
    ["30m", "30", "240"],
    ["1h", "30", "240"],
    ["4h", "30", "240"],
    ["12h", "30", "240"],
    ["24h", "60", "1800"],
    ["2d", "60", "1800"],
    ["7d", "600", "86400"],
    ["14d", "3600", "86400"],
    ["30d", "3600", "86400"],
  ])(
    "reads Last %s at %s s (app) and %s s (requests)",
    (range, app, request) => {
      expect(
        renderSteps({ range: range as ServiceMetricsSearch["range"] }),
      ).toEqual({ app, request });
    },
  );

  it("opens on Last 12 hours' steps", () => {
    expect(renderSteps({})).toEqual({ app: "30", request: "240" });
  });

  it.each([
    [
      "6 hours",
      "2026-11-30T00:00:00.000Z",
      "2026-11-30T06:00:00.000Z",
      "30",
      "240",
    ],
    [
      "3 days",
      "2026-11-20T00:00:00.000Z",
      "2026-11-23T00:00:00.000Z",
      "600",
      "86400",
    ],
    [
      "10 days",
      "2026-11-10T00:00:00.000Z",
      "2026-11-20T00:00:00.000Z",
      "3600",
      "86400",
    ],
  ])(
    "reads a custom %s at its span's steps",
    (_name, rangeStart, rangeEnd, app, request) => {
      expect(renderSteps({ range: "custom", rangeStart, rangeEnd })).toEqual({
        app,
        request,
      });
    },
  );

  it.each(["30m", "7d"])("reads Last %s at a link's ares and rres", (range) => {
    expect(
      renderSteps({
        range: range as ServiceMetricsSearch["range"],
        ares: 120,
        rres: 3600,
      }),
    ).toEqual({ app: "120", request: "3600" });
  });

  it("pins only the step a link names", () => {
    expect(renderSteps({ range: "7d", rres: 1800 })).toEqual({
      app: "600",
      request: "1800",
    });
  });

  it("reads a cron job's Outbound Bandwidth card at the request step too", () => {
    serverState.service = {
      ...serverState.service,
      type: "cron_job",
    } as ServiceView;
    render(
      <ServiceMetricsPage
        serviceId="srv-1"
        search={{ ...CLEARED_SERVICE_METRICS_SEARCH, range: "7d" }}
        onSearchChange={vi.fn()}
      />,
    );
    expect(screen.getByText("network card")).toHaveAttribute(
      "data-step",
      "86400",
    );
  });
});

// w4/769: Render's ServiceMetrics opens a service under 12 hours old on the
// shortest range that covers its age (`Wt`, read once as the page opens), and
// a range in the URL wins. Its CronJobMetrics and its bandwidth-only page do
// not read the age.
describe("ServiceMetricsPage's opening range for a young service (w4/769)", () => {
  const NOW = Date.parse("2026-12-01T12:00:00.000Z");
  const MINUTE = 60 * 1000;
  const createdAgo = (ms: number) => new Date(NOW - ms).toISOString();

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(NOW);
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  function page(
    serviceId: string,
    range?: string,
    onSearchChange: (patch: Partial<ServiceMetricsSearch>) => void = vi.fn(),
  ) {
    return (
      <ServiceMetricsPage
        serviceId={serviceId}
        search={{
          ...CLEARED_SERVICE_METRICS_SEARCH,
          range: range as ServiceMetricsSearch["range"],
        }}
        onSearchChange={onSearchChange}
      />
    );
  }

  function setService(service: Partial<ServiceView>) {
    serverState.service = {
      id: "srv-1",
      suspended: false,
      phase: "Running",
      plan: "starter",
      ...service,
    } as ServiceView;
  }

  const openedRange = () =>
    screen.getByText("filters").getAttribute("data-range");

  it.each([
    ["web_service", 10 * MINUTE, "30m"],
    ["web_service", 45 * MINUTE, "1h"],
    ["private_service", 3 * 60 * MINUTE, "4h"],
    ["background_worker", 11 * 60 * MINUTE, "12h"],
    ["web_service", 13 * 60 * MINUTE, "12h"],
  ])("opens a paid %s created %i ms ago on %s", (type, ageMs, range) => {
    setService({ type, createdAt: createdAgo(ageMs) });
    render(page("srv-1"));
    expect(openedRange()).toBe(range);
  });

  it.each(["12h", "7d", "1h"])(
    "lets a URL's ?range=%s win over the service's age",
    (range) => {
      setService({ type: "web_service", createdAt: createdAgo(10 * MINUTE) });
      render(page("srv-1", range));
      expect(openedRange()).toBe(range);
    },
  );

  it.each([
    ["a cron job", { type: "cron_job" }],
    ["a Free web service", { type: "web_service", plan: "free" }],
    ["a static site", { type: "static_site", plan: null }],
  ])("opens %s on Last 12 hours whatever its age", (_name, service) => {
    setService({ ...service, createdAt: createdAgo(10 * MINUTE) });
    render(page("srv-1"));
    expect(openedRange()).toBe("12h");
  });

  it("writes the range it opened on into the URL, as Render writes ?t=", () => {
    setService({ type: "web_service", createdAt: createdAgo(45 * MINUTE) });
    const onSearchChange = vi.fn();
    render(page("srv-1", undefined, onSearchChange));
    expect(onSearchChange).toHaveBeenCalledWith({
      range: "1h",
      rangeStart: undefined,
      rangeEnd: undefined,
    });
  });

  it.each([
    [
      "a service 13 hours old",
      { type: "web_service" },
      13 * 60 * MINUTE,
      undefined,
    ],
    ["a young cron job", { type: "cron_job" }, 10 * MINUTE, undefined],
    [
      "a young service whose URL names a range",
      { type: "web_service" },
      10 * MINUTE,
      "7d",
    ],
  ])("leaves the URL alone for %s", (_name, service, ageMs, range) => {
    setService({ ...service, createdAt: createdAgo(ageMs) });
    const onSearchChange = vi.fn();
    render(page("srv-1", range, onSearchChange));
    expect(onSearchChange).not.toHaveBeenCalled();
  });

  it("keeps the range it opened on as the service ages", () => {
    setService({ type: "web_service", createdAt: createdAgo(10 * MINUTE) });
    const { rerender } = render(page("srv-1"));
    vi.setSystemTime(NOW + 2 * 60 * MINUTE);
    rerender(page("srv-1"));
    expect(openedRange()).toBe("30m");
  });

  it("reads another service's age when its page opens", () => {
    setService({
      type: "web_service",
      createdAt: createdAgo(48 * 60 * MINUTE),
    });
    const { rerender } = render(page("srv-1"));
    expect(openedRange()).toBe("12h");
    // srv-2 is created four hours after srv-1's page opened, and opened an
    // hour after that.
    vi.setSystemTime(NOW + 5 * 60 * MINUTE);
    setService({
      id: "srv-2",
      type: "web_service",
      createdAt: createdAgo(-4 * 60 * MINUTE),
    });
    rerender(page("srv-2"));
    expect(openedRange()).toBe("1h");
  });
});

// w4/m728: the route's own pending frame reads the service the parent loaded,
// and draws the Free card under Outbound Bandwidth for a Free one.
describe("the Metrics route's pending frame on Free (w4/m728)", () => {
  async function renderPending(resource: { type: string; plan: string }) {
    const Pending = Route.options.pendingComponent!;
    const root = createRootRoute({ component: Outlet });
    const service = createRoute({
      getParentRoute: () => root,
      path: "/services/$serviceId",
      loader: () => ({ state: "ready" as const, resource }),
      component: Outlet,
    });
    const metrics = createRoute({
      getParentRoute: () => service,
      path: "metrics",
      component: Pending,
    });
    const router = createRouter({
      routeTree: root.addChildren([service.addChildren([metrics])]),
      history: createMemoryHistory({
        initialEntries: ["/services/srv-1/metrics"],
      }),
    });
    const { container } = render(<RouterProvider router={router} />);
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="service-metrics"]'),
      ).not.toBeNull(),
    );
    return [
      ...container.querySelectorAll<HTMLElement>("[data-skeleton-region]"),
    ];
  }

  it("draws the Free card for a Free service, and the Application card's frame otherwise", async () => {
    const free = await renderPending({ type: "web_service", plan: "free" });
    expect(free.map((region) => region.dataset.skeletonRegion)).toEqual([
      "stream-banner",
      "metrics-filters",
      "network-metrics",
      "free-application-metrics",
      "stream-footer",
      "event-timeline",
    ]);
    expect(free[3]).toHaveTextContent("free card srv-1");
  });

  it("keeps a paid service's frame", async () => {
    const paid = await renderPending({ type: "web_service", plan: "starter" });
    expect(paid.map((region) => region.dataset.skeletonRegion)).toEqual([
      "stream-banner",
      "metrics-filters",
      "application-metrics",
      "network-metrics",
      "stream-footer",
      "event-timeline",
    ]);
  });
});

// w6/m870: Render's ServiceMetrics renderEmpty, in its order: a service
// created under 30 minutes ago has no activity to show yet, else a manually
// suspended one has no metrics; Render's CronJobMetrics has the first only.
describe("ServiceMetricsPage empty charts (w6/m870)", () => {
  const minutesAgo = (minutes: number) =>
    new Date(Date.now() - minutes * 60_000).toISOString();
  const service = (overrides: Partial<ServiceView>) =>
    ({
      id: "srv-1",
      type: "web_service",
      suspended: false,
      phase: "Running",
      createdAt: minutesAgo(24 * 60),
      ...overrides,
    }) as ServiceView;

  beforeEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
  });

  it("reads No activity to show for a service created under 30 minutes ago", () => {
    serverState.service = service({ createdAt: minutesAgo(10) });
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(screen.getByText("No activity to show")).toBeInTheDocument();
    expect(
      screen.getByText(
        "New activity that matches your filters will appear here.",
      ),
    ).toBeInTheDocument();
  });

  it("reads that metrics aren't available for a manually suspended service, new or not first", () => {
    serverState.service = service({
      suspended: true,
      manuallySuspended: true,
      phase: "Suspended",
    });
    const view = render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(
      screen.getByText("Metrics aren't available for suspended services"),
    ).toBeInTheDocument();
    view.unmount();

    serverState.service = service({
      suspended: true,
      manuallySuspended: true,
      createdAt: minutesAgo(5),
    });
    render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(screen.getByText("No activity to show")).toBeInTheDocument();
  });

  it("names the default range for an older service and a suspended cron job", () => {
    serverState.service = service({});
    const view = render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(
      screen.getByText("No data captured in the last 12 hours"),
    ).toBeInTheDocument();
    view.unmount();

    serverState.service = service({
      type: "cron_job",
      suspended: true,
      manuallySuspended: true,
    });
    const cron = render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(
      screen.getByText("No data captured in the last 12 hours"),
    ).toBeInTheDocument();
    cron.unmount();

    serverState.service = service({
      type: "cron_job",
      createdAt: minutesAgo(1),
    });
    render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(screen.getByText("No activity to show")).toBeInTheDocument();
  });

  it("names the custom time window for an empty chart", () => {
    serverState.service = service({});
    const start = minutesAgo(180);
    const end = minutesAgo(60);
    render(
      <ServiceMetricsPage
        serviceId="srv-1"
        search={{ range: "custom", rangeStart: start, rangeEnd: end }}
      />,
    );

    expect(
      screen.getByText(
        `No data captured ${formatTimeWindow(start, end, "en")}`,
        { normalizer: (text) => text },
      ),
    ).toBeInTheDocument();
  });

  it("names the disk's size to the Application card", () => {
    serverState.service = service({ hasDisk: true, diskSizeGB: 10 });
    render(<ServiceMetricsPage serviceId="srv-1" />);

    expect(
      screen.getByText("application card (disk 10 GB)"),
    ).toBeInTheDocument();
  });
});

// w6/m1100: Render's ServiceMetrics and CronJobMetrics (its dashboard bundle,
// read 2026-12-14) open with a dismissible "Want to stream your metrics to
// another observability tool?" banner and end with the same words, each
// linking the Observability page's Metrics Stream section. A static site's
// Metrics page is not among Render's, so it has neither.
describe("ServiceMetricsPage's metrics stream banner and footer (w6/m1100)", () => {
  const PROMPT = "Want to stream your metrics to another observability tool?";
  const banner = () => screen.queryByRole("status");
  const service = (type: string, plan = "starter") =>
    ({
      id: "srv-1",
      type,
      plan,
      suspended: false,
      phase: "Running",
    }) as ServiceView;
  beforeEach(() => {
    vi.stubGlobal("localStorage", memoryStorage());
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it.each([
    ["web_service", "starter"],
    ["private_service", "starter"],
    ["background_worker", "starter"],
    ["cron_job", "starter"],
    ["web_service", "free"],
  ])("shows both on a %s's (%s) page, linking Integrations", (type, plan) => {
    serverState.service = service(type, plan);
    render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(banner()).toHaveTextContent(PROMPT);
    expect(screen.getAllByText(PROMPT)).toHaveLength(2);
    const links = screen.getAllByRole("link", { name: "Visit Integrations" });
    expect(links).toHaveLength(2);
    for (const link of links) {
      expect(link).toHaveAttribute("href", "/observability#metrics-stream");
    }
    // The banner comes first, above the toolbar; the footer last.
    const [top, bottom] = screen.getAllByText(PROMPT);
    expect(
      top.compareDocumentPosition(screen.getByText("filters")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.getByText("network card").compareDocumentPosition(bottom) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("shows neither on a static site's page", () => {
    serverState.service = service("static_site");
    render(<ServiceMetricsPage serviceId="srv-1" />);
    expect(screen.getByText("network card")).toBeInTheDocument();
    expect(screen.queryByText(PROMPT)).toBeNull();
    expect(
      screen.queryByRole("link", { name: "Visit Integrations" }),
    ).toBeNull();
  });

  it("keeps a dismissed banner dismissed on every page, and the footer", async () => {
    serverState.service = service("web_service");
    const { unmount } = render(<ServiceMetricsPage serviceId="srv-1" />);
    await userEvent.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(banner()).toBeNull();
    expect(screen.getByText(PROMPT)).toBeInTheDocument();
    expect(localStorage.getItem("bex-otel-banner-dismissed")).toBe("true");
    unmount();

    // A reload, and a cron job's page, keep it dismissed.
    for (const type of ["web_service", "cron_job"]) {
      serverState.service = service(type);
      const page = render(<ServiceMetricsPage serviceId="srv-1" />);
      expect(banner()).toBeNull();
      expect(screen.getAllByText(PROMPT)).toHaveLength(1);
      page.unmount();
    }
  });
});

// w27/m1141: the page and its frame draw one list of sections.
describe("the Metrics page and its loading frame", () => {
  beforeEach(() => {
    vi.stubGlobal("localStorage", memoryStorage());
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });
  const PAGE = [
    "stream-banner",
    "metrics-filters",
    "application-metrics",
    "network-metrics",
    "stream-footer",
    "event-timeline",
  ];
  const FREE = [
    "stream-banner",
    "metrics-filters",
    "network-metrics",
    "free-application-metrics",
    "stream-footer",
    "event-timeline",
  ];
  const drawBoth = (service: ServiceView | null) => {
    serverState.service = service;
    serverState.loading = service == null;
    const page = render(<ServiceMetricsPage serviceId="srv-1" />);
    const frame = render(
      <ServiceMetricsSkeleton serviceId="srv-1" service={service} />,
    );
    return expectSameSections(page.container, frame.container);
  };

  it.each([
    ["a web service", { type: "web_service" }, PAGE],
    ["a private service", { type: "private_service" }, PAGE],
    ["a worker", { type: "background_worker" }, PAGE],
    [
      "an image-backed service",
      { type: "web_service", runtime: "image" },
      PAGE,
    ],
    ["a suspended service", { type: "web_service", suspended: true }, PAGE],
    ["a Free service", { type: "web_service", plan: "free" }, FREE],
    [
      "a suspended Free service",
      { type: "web_service", plan: "free", suspended: true },
      FREE,
    ],
    [
      "a cron job",
      { type: "cron_job" },
      ["stream-banner", "metrics-filters", "network-metrics", "stream-footer"],
    ],
    [
      "a static site",
      { type: "static_site", plan: null },
      ["metrics-filters", "network-metrics", "event-timeline"],
    ],
  ])("draw the same sections for %s", (_, fields, sections) => {
    expect(
      drawBoth({
        id: "srv-1",
        plan: "starter",
        suspended: false,
        phase: "Running",
        ...fields,
      } as ServiceView),
    ).toEqual(sections);
  });

  // The page opens with the timeline from this width up, by its own measure;
  // the frame has none, so its class names the width.
  it("draw the event timeline from the same width", () => {
    expect(EVENT_TIMELINE_PENDING_CLASS.split(" ")).toEqual(
      expect.arrayContaining([
        "hidden",
        `@min-[${TIMELINE_OPEN_FROM}px]/charts:block`,
      ]),
    );
  });

  it("draw the same reason for a role that may not read activity", () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    serverState.service = {
      id: "srv-1",
      type: "web_service",
      plan: "starter",
      suspended: false,
      phase: "Running",
    } as ServiceView;
    const page = render(<ServiceMetricsPage serviceId="srv-1" />);
    const frame = render(
      <ServiceMetricsSkeleton
        serviceId="srv-1"
        service={serverState.service}
      />,
    );
    for (const { container } of [page, frame]) {
      expect(container).toHaveTextContent(ACTIVITY_REASON);
      expect(
        container.querySelector("[data-page-section], [data-skeleton-region]"),
      ).toBeNull();
    }
  });
});
