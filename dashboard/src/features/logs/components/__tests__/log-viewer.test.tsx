import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import {
  act,
  cleanup,
  render,
  screen,
  fireEvent,
  waitFor,
} from "@testing-library/react";
import { useState } from "react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  LOG_READ_FAILURE_TITLE,
  LOG_READ_FAILURES,
} from "@/test/log-read-failures";
import userEvent from "@testing-library/user-event";
import { press, pressLoadMore } from "@/test/press";
import {
  RouterContextProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import { renderToStaticMarkup } from "react-dom/server";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { parseRangePreset } from "@/features/metrics/lib/range";
import { LogViewer } from "../log-viewer";
import { useMostRecentLog } from "../../hooks/use-most-recent-log";
import { useDownloadLogs } from "../../hooks/use-download-logs";
import type { UseLogHistoryResult } from "../../hooks/use-log-history";
import {
  DEFAULT_RANGE_PRESET,
  RANGE_PRESETS,
  rangeFromSearch,
  type RangeBound,
} from "@/features/metrics/lib/range";
import { parseServiceMetricsSearch } from "@/features/metrics/lib/metrics-search";
import {
  EMPTY_LOG_FILTERS,
  LOG_TYPE_LABEL_KEYS,
  type LogFilters,
  type LogLine,
} from "../../types";
import { logFiltersFromSearch, logFiltersToSearch } from "../../lib/log-search";
import {
  DEFAULT_LOG_RANGE,
  LIVE_TAIL,
  type LogRange,
} from "../../lib/log-range";
import {
  scrollViewport,
  scrollViewportToBottom,
  setupVirtualGeometry,
} from "@/test/virtual-geometry";
import {
  explorerThemeClasses,
  LOG_THEME_CASES,
  LogThemeContext,
} from "@/test/log-theme";

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
// Drive the viewer's states by stubbing its data layer, mirroring the
// services.$serviceId routing test's approach.
const historyState: UseLogHistoryResult = {
  lines: [],
  loading: false,
  error: undefined,
  storeUnavailable: false,
  hasMore: false,
  loadingOlder: false,
  loadOlder: () => undefined,
  resources: undefined,
};
const useHistorySpy = vi.fn();
vi.mock("../../hooks/use-log-history", () => ({
  useLogHistory: (...args: unknown[]) => {
    useHistorySpy(...args);
    return historyState;
  },
}));
const useLiveLogsSpy = vi.fn();
const liveState: { lines: LogLine[] } = { lines: [] };
// The paused view's new-line watch (w3/m528): what it reports, and what it
// was asked to watch.
const watchState = { available: false, dismiss: vi.fn() };
const useNewLogsWatchSpy = vi.fn();
vi.mock("../../hooks/use-live-logs", () => ({
  useLiveLogs: (...args: unknown[]) => {
    useLiveLogsSpy(...args);
    return { lines: liveState.lines, status: "idle" };
  },
  useNewLogsWatch: (...args: unknown[]) => {
    useNewLogsWatchSpy(...args);
    return watchState;
  },
}));
// The plan notice links to Billing, and Options' Theme Settings to account
// Settings (w3/m528); render the router Link as its anchor.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));
// The plan's log window (w9/m389) is its own query; the reader tests keep the
// picker unbounded, and the bound test sets one.
// Its plan also says whether request logs are locked (Hobby, w3/122).
const retention: {
  bound: RangeBound | undefined;
  locked: boolean;
  asked: string[];
} = { bound: undefined, locked: false, asked: [] };
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: () => retention.bound,
  useRequestLogsLocked: (resource: string) => {
    retention.asked.push(resource);
    return resource !== "" && retention.locked;
  },
}));
// The workspace's default log stream (w6/m1100), which the retention states
// suggest one by: unknown unless a test sets it.
const logStream: { hasEndpoint: boolean | undefined } = {
  hasEndpoint: undefined,
};
vi.mock("@/features/observability/hooks/use-log-stream-endpoint", () => ({
  useHasLogStreamEndpoint: () => logStream.hasEndpoint,
}));
// What each picker's discovery was asked (w4/m883): label and options.
const discoverySpy = vi.fn();
vi.mock("../../hooks/use-log-label-values", () => ({
  useLogLabelDiscovery: (...args: unknown[]) => {
    discoverySpy(...args);
    return { values: [], resolved: false };
  },
  useLogLabelValues: () => [],
}));
vi.mock("../../hooks/use-verified-domains", () => ({
  useVerifiedDomains: () => undefined,
}));

const shownRow: LogLine = {
  key: "reader-row",
  timestamp: new Date(Date.now() - 60_000).toISOString(),
  instance: "pod",
  message: "retained investigation row",
  type: "app",
  level: "",
  method: "",
  statusCode: "",
  host: "",
  path: "",
  spans: null,
  resource: "",
};

// The viewer embeds the virtualized LogLineList (w9/m83): give jsdom the layout
// geometry the virtualizer needs, or the rendered rows never mount.
setupVirtualGeometry();

// The route owns the range (the URL's `range`, w3/m537); this holds it the
// same way, so the picker, New logs in Live Tail and the empty state can
// change it.
function Viewer({
  initial = DEFAULT_LOG_RANGE,
  ...props
}: Omit<Parameters<typeof LogViewer>[0], "range" | "onRangeChange"> & {
  initial?: LogRange;
}) {
  const [range, setRange] = useState(initial);
  return <LogViewer {...props} range={range} onRangeChange={setRange} />;
}

const rangePicker = () =>
  screen.getByRole("combobox", { name: "Log history range" });

// What a web service's Logs opens on when its URL names no type (w3/101):
// Application logs, as Render's explorer opens a resource with request logs.
const WEB_OPENING = { ...EMPTY_LOG_FILTERS, type: "app" as const };

beforeEach(() => {
  historyState.lines = [];
  historyState.loading = false;
  historyState.error = undefined;
  historyState.storeUnavailable = false;
  historyState.hasMore = false;
  historyState.loadingOlder = false;
  historyState.loadOlder = () => undefined;
  liveState.lines = [];
  retention.locked = false;
  retention.asked = [];
  logStream.hasEndpoint = undefined;
  useHistorySpy.mockReset();
  useLiveLogsSpy.mockReset();
});

describe("LogViewer store-unavailable state (w5/008)", () => {
  it("shows the explanatory 'needs the log store' state on a 503", () => {
    historyState.storeUnavailable = true;
    render(<LogViewer resource="web" />);
    expect(
      screen.getByText("Request logs need the log store"),
    ).toBeInTheDocument();
    // Not the generic error title.
    expect(screen.queryByText(LOG_READ_FAILURE_TITLE.en)).toBeNull();
  });

  it("shows Render's error state for a non-store error, with no button (w4/821)", () => {
    historyState.error = new Error("upstream exploded");
    render(<LogViewer resource="web" />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      LOG_READ_FAILURE_TITLE.en,
    );
    expect(
      screen.getByText("Refresh the page to try again."),
    ).toBeInTheDocument();
    // A read that never got an answer shows no raw transport text (w5/167).
    expect(screen.queryByText("upstream exploded")).toBeNull();
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  });

  it("shows the Pro-plan notice, not a load failure, when request logs are plan-refused (w8/m138)", () => {
    historyState.error = new CombinedGraphQLErrors({
      errors: [
        {
          message:
            "bad request: type: HTTP request logs require the Pro plan or higher; this workspace is on Hobby",
          extensions: {
            code: "PLAN_FEATURE_REQUIRED",
            plan: "hobby",
            feature: "requestLogs",
            requiredPlan: "pro",
            field: "type",
          },
        },
      ],
    } as never);
    render(
      <LogViewer
        resource="web"
        range={LIVE_TAIL}
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
      />,
    );
    expect(
      screen.getByText("HTTP request logs require the Pro plan"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open Billing" })).toHaveAttribute(
      "href",
      "/billing",
    );
    expect(screen.queryByText(LOG_READ_FAILURE_TITLE.en)).toBeNull();
    // No live tail retrying against the refusal: a Live tail link reads
    // Last hour there (w3/m537).
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: false }),
    );
    expect(rangePicker()).toHaveTextContent("Last hour");
  });

  it("keeps the generic error for another feature's plan refusal", () => {
    historyState.error = new CombinedGraphQLErrors({
      errors: [
        {
          message: "nope",
          extensions: { code: "PLAN_FEATURE_REQUIRED", feature: "webhooks" },
        },
      ],
    } as never);
    render(<LogViewer resource="web" />);
    expect(screen.getByText(LOG_READ_FAILURE_TITLE.en)).toBeInTheDocument();
    expect(screen.getByText("Nope")).toBeInTheDocument();
    expect(
      screen.queryByText("HTTP request logs require the Pro plan"),
    ).toBeNull();
  });

  it("renders log lines when history has content", () => {
    historyState.lines = [
      {
        key: "k1",
        timestamp: "t",
        instance: "bv612",
        message: "hello from the app",
        type: "app",
        level: "",
        method: "",
        statusCode: "",
        host: "",
        path: "",
        spans: null,
        resource: "",
      },
    ];
    render(<LogViewer resource="web" />);
    expect(screen.getByText("hello from the app")).toBeInTheDocument();
  });

  it("shows filtered empty-state copy when a filter yields zero results", () => {
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, text: "zzz_no_such_term" }}
      />,
    );
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
    expect(
      screen.getByText("No logs match these filters."),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("No logs in this time range"),
    ).not.toBeInTheDocument();
  });

  it("shows filtered empty-state copy when an instance filter yields zero results", () => {
    render(
      <LogViewer
        resource="web"
        urlFilters={{
          ...EMPTY_LOG_FILTERS,
          instance: "zzz-no-such-pod",
        }}
      />,
    );
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
    expect(
      screen.queryByText("No logs in this time range"),
    ).not.toBeInTheDocument();
  });

  it("shows range-relative empty-state copy when there are no logs and no filter", () => {
    render(<LogViewer resource="web" />);
    expect(screen.getByText("No logs in this time range")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Try a longer time range, or pick Live tail to watch for new lines.",
      ),
    ).toBeInTheDocument();
    // Never the unassertable "this service has never logged" claim — every range
    // is bounded, so the page structurally can't know that (w6/m111).
    expect(
      screen.queryByText("This service hasn't produced any logs yet."),
    ).not.toBeInTheDocument();
  });

  it("shows a truncation notice only when hasMore is true (w4/m107)", () => {
    historyState.lines = [
      {
        key: "k1",
        timestamp: "t",
        instance: "bv612",
        message: "hello from the app",
        type: "app",
        level: "",
        method: "",
        statusCode: "",
        host: "",
        path: "",
        spans: null,
        resource: "",
      },
    ];
    historyState.hasMore = false;
    const { rerender } = render(<LogViewer resource="web" />);
    expect(
      screen.queryByText(/Only part of this time range is loaded/),
    ).not.toBeInTheDocument();

    // A full page with more behind it is a capped view (w4/m107)...
    historyState.lines = Array.from({ length: 100 }, (_, i) => ({
      ...historyState.lines[0],
      key: `k${i}`,
    }));
    historyState.hasMore = true;
    rerender(<LogViewer resource="web" />);
    expect(
      screen.getByText(/Only part of this time range is loaded/),
    ).toBeInTheDocument();

    // Older pages accumulate under the same caption: it names no count, so
    // 200 loaded rows are never described as the newest 100 (w4/280).
    historyState.lines = Array.from({ length: 200 }, (_, i) => ({
      ...historyState.lines[0],
      key: `k${i}`,
    }));
    rerender(<LogViewer resource="web" />);
    expect(
      screen.getByText(
        "Only part of this time range is loaded. Load older to continue.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/100/)).not.toBeInTheDocument();

    // ...while a short page with more behind it is a search the server
    // time-boxed: the rest of the range is unsearched, not capped (w4/m140).
    historyState.lines = historyState.lines.slice(0, 3);
    rerender(<LogViewer resource="web" />);
    expect(
      screen.getByText(/Only the newest part of this range has been searched/),
    ).toBeInTheDocument();
  });

  it("says a time-boxed search found nothing yet and offers to keep searching (w4/m140)", () => {
    historyState.hasMore = true;
    historyState.loadOlder = vi.fn();
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, text: "zzqqxx-no-such-token" }}
      />,
    );
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
    expect(
      screen.getByText(/Only the newest part of this range has been searched/),
    ).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Load older" }));
    expect(historyState.loadOlder).toHaveBeenCalled();
  });

  // w3-routine/343: Load older is off while it reads and goes with the last
  // page. The reader keeps their place in the lines, so the keyboard stays.
  it.each([
    ["on the button while older lines remain", true],
    ["on the lines once every line is read", false],
  ])("keeps the keyboard %s after Load older", async (_, hasMore) => {
    historyState.lines = [shownRow];
    historyState.hasMore = true;
    const { rerender } = render(<LogViewer resource="web" />);
    const pane = screen.getByRole("region", { name: "Log lines" });
    const button = screen.getByRole("button", { name: "Load older" });
    await pressLoadMore(userEvent.setup(), button, {
      reads: () => {
        historyState.loadingOlder = true;
        rerender(<LogViewer resource="web" />);
        expect(button).toHaveTextContent("Loading older");
      },
      arrives: () => {
        historyState.loadingOlder = false;
        historyState.hasMore = hasMore;
        historyState.lines = [{ ...shownRow, key: "older" }, shownRow];
        rerender(<LogViewer resource="web" />);
      },
    });
    expect(hasMore ? button : pane).toHaveFocus();
  });

  it("shows a search timeout as advice to narrow it, in Render's words (w4/m140, w4/821)", () => {
    historyState.error = codedGraphQLError("QUERY_TIMEOUT");
    render(<LogViewer resource="web" />);
    expect(screen.getByText(LOG_READ_FAILURE_TITLE.en)).toBeInTheDocument();
    expect(
      screen.getByText("Your search timed out. Try narrowing the time range."),
    ).toBeInTheDocument();
  });

  it("keeps the truncation notice while live tail remains available (w4/m107)", () => {
    historyState.lines = [
      {
        key: "k1",
        timestamp: "t",
        instance: "bv612",
        message: "historical",
        type: "app",
        level: "",
        method: "",
        statusCode: "",
        host: "",
        path: "",
        spans: null,
        resource: "",
      },
    ];
    historyState.hasMore = true;
    historyState.loadOlder = vi.fn();
    render(<LogViewer resource="web" range={LIVE_TAIL} />);
    expect(screen.getByText("historical")).toBeInTheDocument();
    expect(screen.getByRole("status")).toBeInTheDocument();
    // Live tail still tails alongside page-back.
    expect(useLiveLogsSpy).toHaveBeenCalled();
    const liveOpts = useLiveLogsSpy.mock.calls.at(-1)?.[0] as {
      enabled: boolean;
    };
    expect(liveOpts.enabled).toBe(true);
  });

  it("follows the live tail from the selected window's start, not offset 0 (w6/m111)", () => {
    render(<LogViewer resource="web" range={LIVE_TAIL} />);

    const opts = useLiveLogsSpy.mock.calls.at(-1)?.[0] as { startTime: string };
    const window = useHistorySpy.mock.calls.at(-1)?.[2] as {
      startTime: string;
      endTime: string;
    };
    // The tail's lower bound is exactly the history window's start, so the first
    // SSE connect can't surface lines older than the range. Live tail reads the
    // last 4 hours before new lines arrive, as Render's does (w3/m537).
    expect(opts.startTime).toBe(window.startTime);
    expect(opts).toMatchObject({ enabled: true });
    expect(Date.parse(window.endTime) - Date.parse(window.startTime)).toBe(
      4 * 60 * 60 * 1000,
    );
    expect(Date.parse(opts.startTime)).toBeLessThanOrEqual(Date.now());
  });

  it("passes the selected relative range as concrete history-query bounds", () => {
    const range = RANGE_PRESETS.find((preset) => preset.id === "4h")!;
    render(<LogViewer resource="web" range={range} />);

    const window = useHistorySpy.mock.calls.at(-1)?.[2] as {
      startTime: string;
      endTime: string;
    };
    expect(Date.parse(window.endTime) - Date.parse(window.startTime)).toBe(
      4 * 60 * 60 * 1000,
    );
    // A preset is a snapshot: no tail, as Render's relative range (w3/m537).
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      enabled: false,
    });
  });
});

describe("LogViewer display-text search (w4/m189)", () => {
  it("opts both history and the live tail into display matching", () => {
    render(
      <LogViewer
        resource="web"
        range={LIVE_TAIL}
        urlFilters={{ ...EMPTY_LOG_FILTERS, text: "QA_A31_ANSI_red_end" }}
      />,
    );
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toMatchObject({
      text: "QA_A31_ANSI_red_end",
    });
    expect(useHistorySpy.mock.calls.at(-1)?.[4]).toBe("display");
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      text: "QA_A31_ANSI_red_end",
      textMode: "display",
    });
  });
});

describe("LogViewer URL-backed filter state (w7/m42)", () => {
  it("derives the initial filter state from the URL and queries with it", () => {
    const onFiltersChange = vi.fn();
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, level: "error" }}
        onFiltersChange={onFiltersChange}
      />,
    );

    // The history query receives the URL-derived filters…
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toMatchObject({
      level: "error",
    });
    // …and the mount does NOT sync upward — that state was just derived from
    // the URL, so there is nothing to write (and a mount-time navigate loops
    // under hydration).
    expect(onFiltersChange).not.toHaveBeenCalled();
  });

  it("reports a submitted filter change upward for the URL write", async () => {
    const onFiltersChange = vi.fn();
    render(<LogViewer resource="web" onFiltersChange={onFiltersChange} />);
    onFiltersChange.mockClear();

    fireEvent.change(screen.getByLabelText("Search logs"), {
      target: { value: "boom" },
    });

    expect(onFiltersChange).not.toHaveBeenCalledWith(
      expect.objectContaining({ text: "boom" }),
    );
    fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });
    await waitFor(() =>
      expect(onFiltersChange).toHaveBeenCalledWith({
        ...WEB_OPENING,
        text: "boom",
      }),
    );
  });

  // w4/m883: the pickers narrow by the search the log read sends, once it
  // has committed, not by every keystroke.
  it("narrows the filter pickers by the committed search", async () => {
    render(<LogViewer resource="web" />);
    discoverySpy.mockClear();
    fireEvent.change(screen.getByLabelText("Search logs"), {
      target: { value: "boom" },
    });
    expect(discoverySpy).not.toHaveBeenCalledWith(
      "web",
      "statusCode",
      expect.objectContaining({
        lineFilters: expect.objectContaining({ text: "boom" }),
      }),
    );
    fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });
    await waitFor(() =>
      expect(discoverySpy).toHaveBeenCalledWith(
        "web",
        "statusCode",
        expect.objectContaining({
          lineFilters: { text: "boom", path: "", host: "" },
        }),
      ),
    );
  });

  it("turns a clicked short instance slug into the exact instance filter", async () => {
    const instance = "srv-c185th5c2rvvnhbfiltg-ohoplujmv928mnmaj7j7";
    historyState.lines = [
      {
        key: "k-instance",
        timestamp: "t",
        instance,
        message: "hello from one replica",
        type: "app",
        level: "",
        method: "",
        statusCode: "",
        host: "",
        path: "",
        spans: null,
        resource: "",
      },
    ];
    const onFiltersChange = vi.fn();
    render(<LogViewer resource="web" onFiltersChange={onFiltersChange} />);

    fireEvent.click(
      screen.getByRole("button", {
        name: `Filter logs by instance ${instance}`,
      }),
    );

    await waitFor(() =>
      expect(useHistorySpy.mock.calls.at(-1)?.[1]).toEqual({
        ...WEB_OPENING,
        instance,
      }),
    );
    expect(onFiltersChange).toHaveBeenCalledWith({
      ...WEB_OPENING,
      instance,
    });
  });
});

// w6/353: Render's log reads refuse the bare slug a line shows, so a link that
// names an instance by its slug reads the id it names on the service, and
// writes that id back to the URL. An id stays as linked, and so does a wildcard
// or a regex, which bex-api refuses as Render does (w6/362).
describe("LogViewer linked instance slug (w6/353)", () => {
  it.each([
    ["ohopl", "srv-c185th5c2rvvnhbfiltg-ohopl"],
    ["srv-c185th5c2rvvnhbfiltg-ohopl", "srv-c185th5c2rvvnhbfiltg-ohopl"],
    ["*-ohopl", "*-ohopl"],
    ["/ohopl/", "/ohopl/"],
  ])("reads instance=%s as %s", async (linked, sent) => {
    const onFiltersChange = vi.fn();
    render(
      <LogViewer
        resource="srv-c185th5c2rvvnhbfiltg"
        urlFilters={{ ...EMPTY_LOG_FILTERS, instance: linked }}
        onFiltersChange={onFiltersChange}
      />,
    );
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toMatchObject({
      instance: sent,
    });
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      instance: sent,
    });
  });
});

// w6/m47 t003 split the title so a filtered miss stops asserting "this service
// has never logged". w6/m111 finished the job: since every range is bounded, the
// unfiltered miss can't assert that either — it now reports the empty range.
describe("LogViewer zero-result empty state (w6/m47, w6/m111)", () => {
  it("titles a filtered zero-result view as a filter miss, not an empty range", () => {
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, text: "zzz_no_such_term" }}
      />,
    );
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
    expect(
      screen.getByText("No logs match these filters."),
    ).toBeInTheDocument();
    // The contradictory pairing is the bug: these two must never co-render.
    expect(
      screen.queryByText("No logs in this time range"),
    ).not.toBeInTheDocument();
  });

  it("takes the keyboard to Filters after Clear filters (w3-routine/343)", async () => {
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...WEB_OPENING, text: "zzqqxx-no-such-token" }}
      />,
    );
    await press(
      userEvent.setup(),
      screen.getByRole("button", { name: "Clear filters" }),
    );
    expect(screen.queryByRole("button", { name: "Clear filters" })).toBeNull();
    expect(screen.getByRole("button", { name: "Filters" })).toHaveFocus();
  });

  it("discards a draft when Clear filters removes only a chip", () => {
    const write = vi.fn();
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...WEB_OPENING, level: "warn" }}
        onFiltersChange={write}
      />,
    );
    fireEvent.change(screen.getByLabelText("Search logs"), {
      target: { value: "unfinished" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Clear filters" }));
    expect(screen.getByLabelText("Search logs")).toHaveValue("");
    expect(write).toHaveBeenCalledExactlyOnceWith(WEB_OPENING);
  });

  it("reports the unfiltered zero-result view as an empty range, never a never-logged service", () => {
    render(<LogViewer resource="web" />);
    expect(screen.getByText("No logs in this time range")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Try a longer time range, or pick Live tail to watch for new lines.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("No matching logs")).not.toBeInTheDocument();
    // The claim this page can never truthfully make (w6/m111).
    expect(
      screen.queryByText("This service hasn't produced any logs yet."),
    ).not.toBeInTheDocument();
  });

  // Render's "No matching logs" is a search or a label miss; a log type
  // alone, a web service's opening Application logs included, is not one,
  // and Clear filters would have nothing to clear (w3/101).
  it.each([
    ["Application logs a web service opens on", EMPTY_LOG_FILTERS],
    ["Request logs", { ...EMPTY_LOG_FILTERS, type: "request" as const }],
  ])(
    "reports an empty %s as an empty range, with no Clear filters",
    (_, url) => {
      render(<LogViewer resource="web" urlFilters={url} />);
      expect(
        screen.getByText("No logs in this time range"),
      ).toBeInTheDocument();
      expect(screen.queryByText("No matching logs")).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Clear filters" }),
      ).toBeNull();
    },
  );
});

// w3/101: Render's explorer turns its initial `all` into `app` for a resource
// that offers both app and request logs, so a web service's Logs opens on
// Application logs; a worker, cron job or private service keeps All logs.
describe("LogViewer opening log type (w3/101)", () => {
  const typePicker = () => screen.getByRole("combobox", { name: "Log type" });
  const historyFilters = () => useHistorySpy.mock.calls.at(-1)?.[1];
  const pickType = async (name: string) => {
    await userEvent.click(typePicker());
    await userEvent.click(screen.getByRole("option", { name }));
  };
  // A route-like host: each report becomes the next URL through the route's
  // own spelling, which names no type for All logs.
  function Host({ url: initial }: { url: LogFilters }) {
    const [url, setUrl] = useState(initial);
    return (
      <LogViewer
        resource="web"
        urlFilters={url}
        onFiltersChange={(filters) =>
          setUrl(logFiltersFromSearch(logFiltersToSearch(filters)))
        }
      />
    );
  }

  it("opens a web service on Application logs when its URL names no type", () => {
    render(<LogViewer resource="web" />);
    expect(typePicker()).toHaveTextContent("Application logs");
    expect(historyFilters()).toEqual(WEB_OPENING);
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      type: "app",
    });
  });

  it("keeps All logs on a service without request logs, with no type dropdown (w3/122)", () => {
    render(<LogViewer resource="worker" servesRequests={false} />);
    expect(screen.queryByRole("combobox", { name: "Log type" })).toBeNull();
    expect(historyFilters()).toEqual(EMPTY_LOG_FILTERS);
  });

  it("opens a link naming a type on it", () => {
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
      />,
    );
    expect(typePicker()).toHaveTextContent("Request logs");
    expect(historyFilters()).toEqual({ ...EMPTY_LOG_FILTERS, type: "request" });
  });

  it.each([
    ["a URL naming no type", EMPTY_LOG_FILTERS],
    ["a Request logs link", { ...EMPTY_LOG_FILTERS, type: "request" as const }],
  ])(
    "keeps All logs picked from %s, though its URL then names no type",
    async (_, url) => {
      render(<Host url={url} />);
      await pickType("All logs");
      await waitFor(() => expect(historyFilters()).toEqual(EMPTY_LOG_FILTERS));
      expect(typePicker()).toHaveTextContent("All logs");
      // A search written after it keeps it too.
      fireEvent.change(screen.getByLabelText("Search logs"), {
        target: { value: "boom" },
      });
      fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });
      await waitFor(() =>
        expect(historyFilters()).toEqual({
          ...EMPTY_LOG_FILTERS,
          text: "boom",
        }),
      );
      expect(typePicker()).toHaveTextContent("All logs");
    },
  );
});

// w3/122: on a plan without request logs Render lists Request logs disabled
// and skips it as an opening type, so a web service's view is never on it.
describe("LogViewer on a plan without request logs (w3/122)", () => {
  const typePicker = () => screen.getByRole("combobox", { name: "Log type" });
  const historyTypes = () =>
    useHistorySpy.mock.calls.map((call) => (call[1] as LogFilters).type);

  it("opens a Request logs link on Application logs, and never reads request lines", () => {
    retention.locked = true;
    const onFiltersChange = vi.fn();
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
        onFiltersChange={onFiltersChange}
      />,
    );
    expect(typePicker()).toHaveTextContent("Application logs");
    expect(historyTypes()).not.toContain("request");
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toEqual(WEB_OPENING);
    // Opening writes no URL (w3/101's rule holds).
    expect(onFiltersChange).not.toHaveBeenCalled();
  });

  it("moves a Request logs view to Application logs once the plan's answer arrives", () => {
    const onFiltersChange = vi.fn();
    const url = { ...EMPTY_LOG_FILTERS, type: "request" as const };
    const { rerender } = render(
      <LogViewer
        resource="web"
        urlFilters={url}
        onFiltersChange={onFiltersChange}
      />,
    );
    expect(typePicker()).toHaveTextContent("Request logs");
    retention.locked = true;
    rerender(
      <LogViewer
        resource="web"
        urlFilters={url}
        onFiltersChange={onFiltersChange}
      />,
    );
    expect(typePicker()).toHaveTextContent("Application logs");
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toEqual(WEB_OPENING);
    // The URL follows what the view now shows.
    expect(onFiltersChange).toHaveBeenLastCalledWith(WEB_OPENING);
  });

  it("asks the plan for a web service's resource, and none for a service without request logs", () => {
    render(<LogViewer resource="web" />);
    expect(new Set(retention.asked)).toEqual(new Set(["web"]));
    cleanup();
    retention.asked = [];
    render(<LogViewer resource="worker" servesRequests={false} />);
    expect(new Set(retention.asked)).toEqual(new Set([""]));
  });
});

// w4/830: Render's log list gives way to its error state whatever lines it
// shows (`Logs-*.js`, read 2026-12-10); the history hook reports only the
// failures that do (a failed older page or Live tail re-read reports none).
describe("LogViewer failed read over lines already shown", () => {
  const LOAD_OLDER_ZH = "加载更早的日志";
  // The lines on screen, then the read that fails under them.
  function failOverLines(failure: () => void, loadOlder = "Load older") {
    historyState.lines = [shownRow];
    historyState.hasMore = true;
    const { rerender } = render(<LogViewer resource="web" />);
    expect(screen.getByText("retained investigation row")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: loadOlder })).toBeInTheDocument();
    failure();
    rerender(<LogViewer resource="web" />);
  }

  it.each(LOG_READ_FAILURES)("gives way for $name", ({ error, en }) => {
    failOverLines(() => {
      historyState.error = error();
    });
    expect(screen.queryByText("retained investigation row")).toBeNull();
    expect(screen.queryByText(/Couldn't load logs/)).toBeNull();
    expect(screen.getByRole("alert")).toHaveTextContent(
      LOG_READ_FAILURE_TITLE.en,
    );
    expect(screen.getByText(en)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Load older" })).toBeNull();
  });

  it.each(LOG_READ_FAILURES)(
    "gives way for $name in Chinese",
    async ({ error, zh }) => {
      const i18n = (await import("@/i18n/init")).default;
      await i18n.changeLanguage("zh");
      try {
        failOverLines(() => {
          historyState.error = error();
        }, LOAD_OLDER_ZH);
        expect(screen.queryByText("retained investigation row")).toBeNull();
        expect(
          screen.queryByRole("button", { name: LOAD_OLDER_ZH }),
        ).toBeNull();
        expect(screen.getByRole("alert")).toHaveTextContent(
          LOG_READ_FAILURE_TITLE.zh,
        );
        expect(screen.getByText(zh)).toBeInTheDocument();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  it("gives way to the log store's state when the read needs the store", () => {
    failOverLines(() => {
      historyState.error = codedGraphQLError("LOG_STORE_UNAVAILABLE");
      historyState.storeUnavailable = true;
    });
    expect(screen.queryByText("retained investigation row")).toBeNull();
    expect(
      screen.getByText("Request logs need the log store"),
    ).toBeInTheDocument();
  });
});

describe("LogViewer combined live reader (w4/m192)", () => {
  const row = (message: string, msAgo: number): LogLine => {
    const timestamp = new Date(Date.now() - msAgo).toISOString();
    return {
      key: `${timestamp}|pod|${message}`,
      timestamp,
      instance: "pod",
      message,
      type: "app",
      level: "",
      method: "",
      statusCode: "",
      host: "",
      path: "",
      spans: null,
      resource: "",
    };
  };

  it("reads older live replay above newer history, newest at the bottom", () => {
    // One object for the overlap: two row() calls can straddle a millisecond
    // and mint different keys, which defeats the dedupe under CI load.
    const overlap = row("QA n=369", 60_000);
    historyState.lines = [overlap];
    liveState.lines = [
      row("QA START", 600_000),
      overlap,
      row("QA n=370", 30_000),
    ];
    render(<LogViewer resource="web" range={LIVE_TAIL} />);
    const shown = screen.getAllByText(/^QA /).map((node) => node.textContent);
    expect(shown).toEqual(["QA START", "QA n=369", "QA n=370"]);
  });

  it("keys the tail's reader identity on line filters, not on the range", () => {
    const { rerender } = render(<LogViewer resource="web" range={LIVE_TAIL} />);
    const readerKey = () =>
      (useLiveLogsSpy.mock.calls.at(-1)?.[0] as { readerKey: string })
        .readerKey;
    const unfiltered = readerKey();
    rerender(<LogViewer resource="web" range={DEFAULT_LOG_RANGE} />);
    expect(readerKey()).toBe(unfiltered);
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      enabled: false,
    });

    rerender(
      <LogViewer
        key="filtered"
        resource="web"
        range={LIVE_TAIL}
        urlFilters={{ ...EMPTY_LOG_FILTERS, level: "error" }}
      />,
    );
    expect(readerKey()).not.toBe(unfiltered);
  });
});

// Render's search box (w4/m887): a field picked in the box is a chip, the
// same structured filter the URL carries, so the log narrows to it.
describe("LogViewer search box chips (w4/m887)", () => {
  it("narrows the log to a chip typed in the search box and writes it to the URL", async () => {
    const user = userEvent.setup();
    const onFiltersChange = vi.fn();
    render(<LogViewer resource="web" onFiltersChange={onFiltersChange} />);
    await user.click(screen.getByLabelText("Search logs"));
    await user.keyboard("level:error{Enter}");
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toMatchObject({
      level: "error",
      text: "",
    });
    expect(onFiltersChange).toHaveBeenLastCalledWith(
      expect.objectContaining({ level: "error" }),
    );
    expect(
      screen.getByRole("button", { name: "level: error" }),
    ).toBeInTheDocument();
  });
});

describe("LogViewer adopts navigation it did not write (w4/m204)", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  const SOURCE = {
    ...EMPTY_LOG_FILTERS,
    type: "app" as const,
    text: "qa-alpha",
  };
  const search = () => screen.getByLabelText<HTMLInputElement>("Search logs");
  const historyFilters = () => useHistorySpy.mock.calls.at(-1)?.[1];
  const tail = () => useLiveLogsSpy.mock.calls.at(-1)?.[0];
  const type = (value: string) =>
    fireEvent.change(search(), { target: { value } });
  const submit = () => fireEvent.keyDown(search(), { key: "Enter" });
  const settle = (ms = 300) => act(() => vi.advanceTimersByTime(ms));

  it("means Application logs and no search once a clean Live tail link is followed", () => {
    const onFiltersChange = vi.fn();
    const { rerender } = render(
      <LogViewer
        resource="web"
        urlFilters={SOURCE}
        onFiltersChange={onFiltersChange}
      />,
    );
    expect(search().value).toBe("qa-alpha");
    expect(tail()).toMatchObject({ enabled: false, type: "app" });
    useHistorySpy.mockClear();
    useLiveLogsSpy.mockClear();

    rerender(
      <LogViewer
        resource="web"
        range={LIVE_TAIL}
        onFiltersChange={onFiltersChange}
      />,
    );

    // No pass after the navigation queries or tails with the source's
    // filters; a web service's clean link opens Application logs (w3/101).
    for (const [, filters] of useHistorySpy.mock.calls) {
      expect(filters).toEqual(WEB_OPENING);
    }
    for (const [options] of useLiveLogsSpy.mock.calls) {
      expect(options).toMatchObject({ enabled: true, type: "app", text: "" });
    }
    expect(useHistorySpy).toHaveBeenCalled();
    expect(search().value).toBe("");
    expect(
      screen.getByRole("combobox", { name: "Log history range" }),
    ).toHaveTextContent("Live tail");
    // Nothing written back but the destination itself, now or after a debounce.
    settle(1000);
    for (const call of onFiltersChange.mock.calls) {
      expect(call).toEqual([WEB_OPENING]);
    }
    expect(historyFilters()).toEqual(WEB_OPENING);
  });

  it("adopts every filter field of a filtered destination", () => {
    const destination = {
      type: "request" as const,
      level: "error",
      method: "POST",
      statusCode: "503",
      instance: "pod-2",
      text: "needle",
      path: "/api",
      host: "",
    };
    const { rerender } = render(<LogViewer resource="web" range={LIVE_TAIL} />);
    rerender(<LogViewer resource="web" urlFilters={destination} />);
    expect(historyFilters()).toEqual(destination);
    expect(tail()).toMatchObject({
      enabled: false,
      type: "request",
      text: "needle",
      instance: "pod-2",
    });
    expect(search().value).toBe("needle");
  });

  it("drops a pending draft when an external navigation supersedes it", () => {
    const onFiltersChange = vi.fn();
    const { rerender } = render(
      <LogViewer
        resource="web"
        urlFilters={SOURCE}
        onFiltersChange={onFiltersChange}
      />,
    );
    type("qa-alpha-and-more");
    settle(200);
    rerender(<LogViewer resource="web" onFiltersChange={onFiltersChange} />);
    settle(1000);
    expect(search().value).toBe("");
    expect(historyFilters()).toEqual(WEB_OPENING);
    expect(onFiltersChange).not.toHaveBeenCalledWith(
      expect.objectContaining({ text: "qa-alpha-and-more" }),
    );
  });

  it("keeps a partial regex local until Enter and submits a single patch", () => {
    const write = vi.fn();
    render(
      <LogViewer resource="web" range={LIVE_TAIL} onFiltersChange={write} />,
    );
    type("/[");
    settle(1200);
    expect(write).not.toHaveBeenCalled();
    expect(historyFilters()).toEqual(WEB_OPENING);
    expect(tail()).toMatchObject({ enabled: true, text: "" });
    type("level:error /[a-z]+  boom/");
    submit();
    expect(write).toHaveBeenCalledExactlyOnceWith({
      ...WEB_OPENING,
      level: "error",
      text: "/[a-z]+  boom/",
    });
    expect(historyFilters()).toEqual(write.mock.calls[0][0]);
    expect(tail()).toMatchObject({
      enabled: true,
      requestFilters: { level: "error" },
      text: "/[a-z]+  boom/",
    });
    type("method:GET");
    submit();
    expect(historyFilters()).toMatchObject({ method: "", text: "method:GET" });
  });

  it("keeps text typed since its own write when that write echoes back", () => {
    // A route-like host: every reported state comes back as the next URL.
    function Host() {
      const [filters, setFilters] = useState(EMPTY_LOG_FILTERS);
      return (
        <LogViewer
          resource="web"
          urlFilters={filters}
          onFiltersChange={setFilters}
        />
      );
    }
    render(<Host />);
    type("a");
    settle(299);
    expect(historyFilters()).toMatchObject({ text: "" });
    submit();
    // "a" is committed and written; its echo arrives while "ab" is a draft.
    expect(historyFilters()).toMatchObject({ text: "a" });
    type("ab");
    settle(100);
    expect(search().value).toBe("ab");
    submit();
    expect(historyFilters()).toMatchObject({ text: "ab" });
    expect(search().value).toBe("ab");
  });

  // w4/538: Render's documented field operators typed into the search box
  // become the structured filters (chips and query params); only the
  // remaining words search text.
  it("turns Render's search operators into structured filters", () => {
    render(
      <LogViewer
        resource="web"
        range={LIVE_TAIL}
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
      />,
    );
    type("status_code:/2../ method:/(GET|POST)/ host:web.onbex.co qa-alpha");
    submit();
    expect(historyFilters()).toMatchObject({
      statusCode: "/2../",
      method: "/(GET|POST)/",
      host: "web.onbex.co",
      text: "qa-alpha",
    });
    expect(search().value).toBe("qa-alpha");
    expect(tail()).toMatchObject({
      text: "qa-alpha",
      requestFilters: {
        statusCode: "/2../",
        method: "/(GET|POST)/",
        host: "web.onbex.co",
      },
    });
    // An unknown name stays text.
    type("color:red");
    submit();
    expect(historyFilters()).toMatchObject({
      text: "color:red",
      statusCode: "/2../",
    });
  });

  it("drops a draft when the destination changes another field", () => {
    const { rerender } = render(<LogViewer resource="web" />);
    type("boom");
    settle(200);
    rerender(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
      />,
    );
    // The destination replaced the draft, so nothing commits "boom" later.
    settle(300);
    expect(search()).toHaveValue("");
    expect(historyFilters()).toEqual({ ...EMPTY_LOG_FILTERS, type: "request" });
  });

  it("does not reopen the reader on rerenders that navigate nowhere", () => {
    const { rerender } = render(
      <LogViewer resource="web" urlFilters={{ ...SOURCE }} />,
    );
    const first = historyFilters();
    type("typed");
    rerender(<LogViewer resource="web" urlFilters={{ ...SOURCE }} />);
    // Same URL, fresh object: the draft stays and the query identity holds.
    expect(search().value).toBe("typed");
    expect(historyFilters()).toBe(first);
  });

  it("keeps a change made before an earlier write echoes, and re-reports it", () => {
    const onFiltersChange = vi.fn();
    // The URL the route writes for each report: a web service's carries its
    // Application logs (w3/101).
    const view = (text: string) => (
      <LogViewer
        resource="web"
        urlFilters={{ ...WEB_OPENING, text }}
        onFiltersChange={onFiltersChange}
      />
    );
    const { rerender } = render(view(""));
    type("a");
    submit(); // reported, not yet echoed
    type("");
    submit(); // cleared before the echo
    expect(onFiltersChange.mock.calls).toEqual([
      [{ ...WEB_OPENING, text: "a" }],
      [WEB_OPENING],
    ]);
    onFiltersChange.mockClear();

    rerender(view("a")); // the first write echoes back late

    expect(search().value).toBe("");
    expect(historyFilters()).toMatchObject({ text: "" });
    // The URL is told the current state again, so it converges on the view.
    expect(onFiltersChange).toHaveBeenLastCalledWith(WEB_OPENING);
    rerender(view(""));
    expect(search().value).toBe("");
  });

  it("still adopts a state it once showed after that state has been acknowledged", () => {
    const view = (text: string) => (
      <LogViewer resource="web" urlFilters={{ ...EMPTY_LOG_FILTERS, text }} />
    );
    const { rerender } = render(view(""));
    type("a");
    submit();
    rerender(view("a")); // own write acknowledged
    rerender(view("")); // Back to the earlier entry: not an echo
    expect(search().value).toBe("");
    expect(historyFilters()).toMatchObject({ text: "" });
  });
});

describe("LogViewer search committed while paused (w4/306)", () => {
  const T0 = Date.parse("2026-10-15T00:59:00.000Z");
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(T0);
  });
  afterEach(() => vi.useRealTimers());

  const hour = RANGE_PRESETS.find((preset) => preset.id === "1h")!;
  type Window = { startTime: string; endTime: string };
  const queries = () =>
    useHistorySpy.mock.calls.map(([, filters, window]) => ({
      text: (filters as { text: string }).text,
      type: (filters as { type: string }).type,
      ...(window as Window),
    }));
  const search = (value: string) =>
    fireEvent.change(screen.getByLabelText("Search logs"), {
      target: { value },
    });
  const at = (ms: number) => new Date(T0 + ms).toISOString();

  it("queries a newly committed search up to its commit, before the next tick", () => {
    const { rerender } = render(<LogViewer resource="web" range={LIVE_TAIL} />);
    // A matching line arrives live at T0+10s, then Last hour is picked.
    act(() => vi.advanceTimersByTime(10_000));
    rerender(<LogViewer resource="web" range={hour} />);
    act(() => vi.advanceTimersByTime(4_700));
    useHistorySpy.mockClear();
    search("QA_A497_THIRD_LITERAL");
    act(() => vi.advanceTimersByTime(300));
    fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });

    const searched = queries().filter(
      (q) => q.text === "QA_A497_THIRD_LITERAL",
    );
    expect(searched.length).toBeGreaterThan(0);
    // Not one query for the new search ends at the mount sample.
    for (const q of searched) {
      expect(q.endTime).toBe(at(15_000));
      expect(Date.parse(q.endTime) - Date.parse(q.startTime)).toBe(3600_000);
    }
    // On a preset the window stays frozen at the commit (w4/399): no
    // tick follows the new search, and no history query slides.
    const count = queries().length;
    act(() => vi.advanceTimersByTime(30_000));
    expect(queries().length).toBe(count);
    expect(queries().at(-1)?.endTime).toBe(at(15_000));

    // Clearing the search is a new predicate too, over the same span.
    act(() => vi.advanceTimersByTime(5_000));
    search("");
    act(() => vi.advanceTimersByTime(300));
    fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });
    expect(queries().at(-1)).toMatchObject({ text: "", endTime: at(50_300) });
  });

  it("does not resample while typing or on a rerender that changes nothing", () => {
    const { rerender } = render(<LogViewer resource="web" range={hour} />);
    act(() => vi.advanceTimersByTime(10_000));
    search("QA");
    act(() => vi.advanceTimersByTime(100));
    search("QA_A");
    act(() => vi.advanceTimersByTime(100));
    // Drafts are not committed predicates: still the mount sample.
    expect(queries().at(-1)).toMatchObject({ text: "", endTime: at(0) });
    rerender(<LogViewer resource="web" range={hour} />);
    expect(queries().at(-1)?.endTime).toBe(at(0));
    const calls = useHistorySpy.mock.calls.length;
    act(() => vi.advanceTimersByTime(300));
    fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });
    expect(queries().at(-1)).toMatchObject({
      text: "QA_A",
      endTime: at(10_500),
    });
    // Settling takes a bounded number of renders, not a reset loop.
    expect(useHistorySpy.mock.calls.length - calls).toBeLessThan(6);
  });

  it("samples again for a new resource or a structured filter", () => {
    const { rerender } = render(<LogViewer resource="web" range={hour} />);
    act(() => vi.advanceTimersByTime(7_000));
    rerender(<LogViewer resource="worker" range={hour} />);
    expect(queries().at(-1)?.endTime).toBe(at(7_000));
    act(() => vi.advanceTimersByTime(3_000));
    rerender(
      <LogViewer
        resource="worker"
        range={hour}
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
      />,
    );
    expect(queries().at(-1)).toMatchObject({
      type: "request",
      endTime: at(10_000),
    });
  });

  // A custom range never tails, ended or not (w3/m537): Render's
  // `liveMode` is `timeRange === "live"`.
  it.each([
    ["has already ended", -7_200_000, -3_600_000],
    ["ends in the future", -3_600_000, 3_600_000],
  ])(
    "never opens the tail for a custom window that %s",
    (_, startMs, endMs) => {
      render(
        <LogViewer
          resource="web"
          range={{
            id: "custom",
            startTime: new Date(Date.now() + startMs).toISOString(),
            endTime: new Date(Date.now() + endMs).toISOString(),
            resolutionSeconds: 30,
          }}
        />,
      );
      expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
        enabled: false,
      });
      expect(screen.queryByRole("switch")).toBeNull();
    },
  );

  it("keeps a custom window fixed when the search changes", () => {
    const custom = {
      id: "custom" as const,
      startTime: "2026-10-14T00:00:00.000Z",
      endTime: "2026-10-14T01:00:00.000Z",
      resolutionSeconds: 30,
    };
    render(<LogViewer resource="web" range={custom} />);
    act(() => vi.advanceTimersByTime(60_000));
    search("QA");
    act(() => vi.advanceTimersByTime(300));
    fireEvent.keyDown(screen.getByLabelText("Search logs"), { key: "Enter" });
    expect(queries().at(-1)).toMatchObject({
      text: "QA",
      startTime: custom.startTime,
      endTime: custom.endTime,
    });
  });
});

// w9/m389: the viewer bounds its range picker by the workspace plan's log
// window the retention hook reads from bex-api.
describe("the range picker follows the plan's log window", () => {
  beforeAll(() => {
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
  });
  afterEach(() => {
    retention.bound = undefined;
  });

  it("disables the presets past the window and shows the plan's hint", async () => {
    retention.bound = {
      maxSpanSeconds: 7 * 24 * 60 * 60,
      hint: "Logs are kept for 7 days on the Hobby plan.",
    };
    const user = userEvent.setup();
    render(<LogViewer resource="web" />);
    await user.click(screen.getByLabelText("Log history range"));
    expect(
      screen.getByRole("option", { name: "Last 30 days" }),
    ).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByRole("option", { name: "Last 7 days" }),
    ).not.toHaveAttribute("aria-disabled");
    expect(
      screen.getByText("Logs are kept for 7 days on the Hobby plan."),
    ).toBeInTheDocument();
  });
});

describe("LogViewer explorer controls (w3/m509)", () => {
  const appLine = (key: string, second: number): LogLine => ({
    key,
    timestamp: new Date(Date.now() - (60 - second) * 1000).toISOString(),
    instance: "",
    message: key,
    spans: null,
    resource: "",
    type: "app",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
  });

  it("clears a live tail's lines on Shift+L and brings them back on request", async () => {
    historyState.lines = [appLine("older line", 1), appLine("newer line", 2)];
    render(<LogViewer resource="web" range={LIVE_TAIL} />);
    expect(screen.getByText("newer line")).toBeInTheDocument();

    fireEvent.keyDown(window, { key: "L", shiftKey: true });
    expect(screen.getByText("Logs cleared")).toBeInTheDocument();
    expect(screen.queryByText("newer line")).toBeNull();

    await userEvent.click(
      screen.getByRole("button", { name: "Show earlier lines" }),
    );
    expect(screen.getByText("newer line")).toBeInTheDocument();
  });

  it("clears a live tail's lines from Options ▸ Clear logs, as Shift+L does (w3/092)", async () => {
    const user = userEvent.setup();
    historyState.lines = [appLine("older line", 1), appLine("newer line", 2)];
    render(<LogViewer resource="web" range={LIVE_TAIL} />);
    await user.click(screen.getByRole("button", { name: "Log options" }));
    await user.click(screen.getByRole("menuitem", { name: /Clear logs/ }));
    expect(screen.getByText("Logs cleared")).toBeInTheDocument();
    expect(screen.queryByText("newer line")).toBeNull();
  });

  it("does not clear a log on a preset range, and its Options list no Clear logs", async () => {
    const user = userEvent.setup();
    historyState.lines = [appLine("kept line", 1)];
    render(<LogViewer resource="web" />);
    fireEvent.keyDown(window, { key: "L", shiftKey: true });
    expect(screen.getByText("kept line")).toBeInTheDocument();
    expect(screen.queryByText("Logs cleared")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Log options" }));
    expect(screen.getByRole("menuitem", { name: /Copy logs/ })).toBeVisible();
    expect(screen.queryByRole("menuitem", { name: /Clear logs/ })).toBeNull();
  });

  it("maximizes the explorer and focuses its search on /", async () => {
    const user = userEvent.setup();
    historyState.lines = [appLine("a line", 1)];
    const { container } = render(<LogViewer resource="web" />);
    const frame = container.querySelector<HTMLElement>("[data-log-frame]")!;
    await user.click(screen.getByRole("button", { name: "Maximize" }));
    expect(frame.className).toContain("fixed inset-0");
    await user.keyboard("{Escape}");
    expect(frame.className).not.toContain("fixed inset-0");
    await user.keyboard("/");
    expect(screen.getByRole("textbox", { name: "Search logs" })).toHaveFocus();
  });

  // Render's service Logs explorer has no Download logs: only a deploy's,
  // a cron deploy's and a build's log offer it (w4/m885).
  it("offers no Download logs, even where a download could be read", async () => {
    const user = userEvent.setup();
    vi.mocked(useDownloadLogs).mockReturnValue({
      state: "idle",
      expiredAfterDays: null,
      download: vi.fn(),
    });
    historyState.lines = [appLine("a line", 1)];
    render(<LogViewer resource="web" />);
    await user.click(screen.getByRole("button", { name: "Log options" }));
    expect(screen.getByRole("menuitem", { name: /Copy logs/ })).toBeVisible();
    expect(
      screen.queryByRole("menuitem", { name: /Download logs/ }),
    ).toBeNull();
  });

  it("offers Copy logs only while lines are shown", async () => {
    const user = userEvent.setup();
    render(<LogViewer resource="web" />);
    await user.click(screen.getByRole("button", { name: "Log options" }));
    expect(screen.getByRole("menuitem", { name: /Copy logs/ })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
  });
});

// Live tail is a range (w3/m537): what picks it, and where it cannot run.
describe("LogViewer Live tail range (w3/m537)", () => {
  it("tails on Live tail only", () => {
    render(<Viewer resource="web" />);
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      enabled: false,
    });
    cleanup();
    render(<Viewer resource="web" initial={LIVE_TAIL} />);
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      enabled: true,
    });
  });

  it("reads Last hour, with Live tail disabled and its reason, where the tail cannot follow the filters", async () => {
    const user = userEvent.setup();
    render(
      <LogViewer
        resource="web"
        range={LIVE_TAIL}
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "app", method: "GET" }}
      />,
    );
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      enabled: false,
    });
    const window = useHistorySpy.mock.calls.at(-1)?.[2] as {
      startTime: string;
      endTime: string;
    };
    expect(Date.parse(window.endTime) - Date.parse(window.startTime)).toBe(
      60 * 60 * 1000,
    );
    expect(rangePicker()).toHaveTextContent("Last hour");
    const reason =
      "Live tail is unavailable — method, status, path and host filter request logs, so app logs can't be tailed with them.";
    expect(screen.getByText(reason)).toBeVisible();
    await user.click(rangePicker());
    const live = screen.getByRole("option", { name: "Live tail" });
    expect(live).toHaveAttribute("aria-disabled", "true");
    expect(live).toHaveAccessibleDescription(reason);
  });
});

describe("the Logs tab's pending frame holds its explorer buttons (w3/m509)", () => {
  it("reserves Maximize (hidden on a phone) and Options, at the ready buttons' sizes", async () => {
    const { ServiceLogsBodySkeleton } =
      await import("@/common/components/route-skeletons");
    const boxes = (root: HTMLElement) =>
      [...root.querySelectorAll<HTMLElement>("button, [data-slot=skeleton]")]
        .filter((el) => el.className.includes("max-lg:size-11"))
        .map((el) =>
          el.className
            .split(/\s+/)
            .filter((name) => /^(\w[\w-]*:)*(size-|hidden$)/.test(name))
            .sort()
            .join(" "),
        );
    historyState.lines = [];
    const ready = boxes(render(<LogViewer resource="web" />).container);
    expect(ready).toEqual([
      "max-lg:size-11 max-sm:hidden pointer-coarse:size-11 size-8",
      "max-lg:size-11 pointer-coarse:size-11 size-8",
    ]);
    expect(boxes(render(<ServiceLogsBodySkeleton />).container)).toEqual(ready);
  });

  // Live tail is a range (w3/m537): no Live switch in the bar or its pending
  // frame. On a phone the range has a row of its own with Filters, wide enough
  // for its label, and Filters takes the rest (w3-routine/306).
  it("holds no Live switch, and the ready bar's range and Filters row", async () => {
    const { ServiceLogsBodySkeleton } =
      await import("@/common/components/route-skeletons");
    const ready = render(<LogViewer resource="web" />).container;
    const pending = render(<ServiceLogsBodySkeleton />).container;
    for (const root of [ready, pending]) {
      expect(root.querySelector('[role="switch"]')).toBeNull();
    }
    const row = (root: HTMLElement) =>
      root.querySelector<HTMLElement>("[data-log-dock] > .contents")!;
    expect(row(pending).className).toBe(row(ready).className);
    expect(row(ready)).toHaveClass(
      "max-sm:order-last",
      "max-sm:flex",
      "max-sm:w-full",
    );
    const [range, filters] = row(ready).children;
    const [rangeSlot, filtersSlot] = row(pending).children;
    expect(range).toHaveAttribute("role", "combobox");
    expect(rangeSlot.textContent).toBe(range.textContent);
    for (const el of [range, rangeSlot]) {
      expect(el).toHaveClass("w-auto", "min-w-40", "sm:min-w-32");
    }
    expect(filters).toHaveTextContent("Filters");
    // The slot's fixed desktop width gives way to the row on a phone.
    for (const el of [filters, filtersSlot]) {
      expect(el).toHaveClass("max-sm:w-auto", "max-sm:flex-1");
    }
  });

  // A custom window's text would push Maximize and Options to a second line at
  // 1280 px; a phone, whose range row wraps, shows it whole.
  it("caps a custom window past a phone, and never a preset", () => {
    const trigger = (range: LogRange) => {
      cleanup();
      return render(
        <LogViewer resource="web" range={range} />,
      ).container.querySelector(
        '[data-log-dock] > .contents > [role="combobox"]',
      )!;
    };
    expect(trigger(parseRangePreset("30d")!).className).not.toMatch(/max-w-/);
    expect(
      trigger({
        id: "custom",
        startTime: "2026-12-01T10:00:00Z",
        endTime: "2026-12-03T12:30:00Z",
        resolutionSeconds: 60,
      }),
    ).toHaveClass("max-w-full", "sm:max-w-40");
  });

  // w3-routine/320: the type was a fixed 128 or 160 px, or half a phone's row,
  // which cut "Application logs" in seven of eight languages.
  it.each(SUPPORTED_LANGUAGES)(
    "is as wide as each %s type name, and the frame holds the one the URL opens on",
    async (language) => {
      const { ServiceLogsBodySkeleton } =
        await import("@/common/components/route-skeletons");
      const i18n = (await import("@/i18n/init")).default;
      await i18n.changeLanguage(language);
      try {
        for (const [url, type] of [
          ["/", "app"],
          ["/?type=request", "request"],
        ] as const) {
          cleanup();
          const ready = render(
            <LogViewer
              resource="web"
              urlFilters={{ ...EMPTY_LOG_FILTERS, type }}
            />,
          ).container.querySelector("[data-log-dock] > [role=combobox]")!;
          const router = createRouter({
            routeTree: createRootRoute(),
            history: createMemoryHistory({ initialEntries: [url] }),
          });
          const slot = render(
            <RouterContextProvider router={router}>
              <ServiceLogsBodySkeleton />
            </RouterContextProvider>,
          ).container.querySelector("[data-log-dock]")!.firstElementChild!;
          expect(ready.textContent).toBe(i18n.t(LOG_TYPE_LABEL_KEYS[type]));
          expect(slot.textContent).toBe(ready.textContent);
          for (const el of [ready, slot]) {
            const widths = [...el.classList].filter((name) =>
              /(^|:)(min-|max-)?w-/.test(name),
            );
            expect(widths).toEqual([
              "w-fit",
              "min-w-40",
              "sm:min-w-32",
              "xl:min-w-40",
            ]);
          }
        }
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  // Radix copies the picked item's text one render late, so the server's
  // trigger would be empty, then grow.
  it("has the type's name in the server's markup", () => {
    expect(renderToStaticMarkup(<LogViewer resource="web" />)).toContain(
      "Application logs",
    );
  });

  // w3/122: a one-type service's bar has no type dropdown, in the frame as in
  // the ready bar.
  it("holds no type slot for a service with one log type", async () => {
    const { ServiceLogsBodySkeleton } =
      await import("@/common/components/route-skeletons");
    const ready = render(
      <LogViewer resource="worker" servesRequests={false} />,
    ).container;
    const pending = render(
      <ServiceLogsBodySkeleton servesRequests={false} />,
    ).container;
    const dock = (root: HTMLElement) =>
      [...root.querySelector("[data-log-dock]")!.children] as HTMLElement[];
    expect(ready.querySelector('[aria-label="Log type"]')).toBeNull();
    // Search, the range and Filters row, and the actions, in that order, in
    // both.
    expect(dock(ready)).toHaveLength(3);
    expect(dock(pending)).toHaveLength(3);
    const search = ready
      .querySelector<HTMLElement>(
        '[data-log-dock] input[aria-label="Search logs"]',
      )!
      .closest<HTMLElement>("[data-log-search]")!;
    expect(dock(ready)[0]).toBe(search);
    for (const slot of [dock(ready)[0], dock(pending)[0]]) {
      expect(slot).toHaveClass("flex-1", "max-sm:min-w-16");
    }
    const withType = render(<ServiceLogsBodySkeleton />).container;
    expect(dock(withType)).toHaveLength(4);
  });
});

// Render's explorer pieces w3/m509 left out (w3/m528), as the service Logs tab
// wires them: held lines while tailing, the paused view's New logs in Live
// Tail, the row menu's View in context and SSH, and the marked line.
describe("LogViewer row menu and new-log buttons (w3/m528)", () => {
  // A minute apart, the newest a minute ago: inside the default hour.
  const lines = (from: number, to: number): LogLine[] =>
    Array.from({ length: to - from }, (_, i) => {
      const n = from + i;
      return {
        key: `id:${n}`,
        timestamp: new Date(Date.now() - (200 - n) * 1000).toISOString(),
        instance: "srv-web-0123456789abcdefghij",
        message: `m${n}`,
        type: "app",
        level: "",
        method: "",
        statusCode: "",
        host: "",
        path: "",
        spans: null,
        resource: "",
      };
    });
  const watchArgs = () =>
    useNewLogsWatchSpy.mock.calls.at(-1)?.[0] as {
      enabled: boolean;
      since: string;
      lines: LogLine[];
      subscription: Record<string, unknown>;
    };
  const viewport = (container: HTMLElement) =>
    container.querySelector<HTMLElement>("[data-log-viewport]")!;
  beforeEach(() => {
    watchState.available = false;
    watchState.dismiss = vi.fn();
    useNewLogsWatchSpy.mockReset();
  });

  it("watches for a new line only on a preset range, from the frozen window's end", () => {
    historyState.lines = lines(0, 3);
    const { rerender } = render(<LogViewer resource="web" />);
    expect(watchArgs().enabled).toBe(true);
    const history = useHistorySpy.mock.calls.at(-1)?.[2] as {
      endTime: string;
    };
    expect(watchArgs().since).toBe(history.endTime);
    // The lines on screen, whose newest the watch's tail starts at (w6/338).
    expect(watchArgs().lines.map((line) => line.message)).toEqual([
      "m0",
      "m1",
      "m2",
    ]);
    expect(watchArgs().subscription).toMatchObject({
      resource: "web",
      type: "app",
      textMode: "display",
    });
    // Live tail: the tail itself streams.
    rerender(<LogViewer key="live" resource="web" range={LIVE_TAIL} />);
    expect(watchArgs().enabled).toBe(false);
    // A custom range, as View in context opens, is never invited back to Live.
    rerender(
      <LogViewer
        key="custom"
        resource="web"
        range={{
          id: "custom",
          startTime: new Date(Date.now() - 600_000).toISOString(),
          endTime: new Date(Date.now() + 600_000).toISOString(),
          resolutionSeconds: 60,
        }}
      />,
    );
    expect(watchArgs().enabled).toBe(false);
    // A window whose first page has not answered: no line to start from yet.
    historyState.loading = true;
    rerender(<LogViewer key="loading" resource="web" />);
    expect(watchArgs().enabled).toBe(false);
    historyState.loading = false;
    // A filter the tail cannot follow.
    rerender(
      <LogViewer
        key="unsupported"
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "app", method: "GET" }}
      />,
    );
    expect(watchArgs().enabled).toBe(false);
  });

  it("watches nothing on a plan that refuses the request view", () => {
    historyState.error = new CombinedGraphQLErrors({
      errors: [
        {
          message: "HTTP request logs require the Pro plan or higher",
          extensions: { code: "PLAN_FEATURE_REQUIRED", feature: "requestLogs" },
        },
      ],
    });
    render(
      <LogViewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
      />,
    );
    expect(watchArgs().enabled).toBe(false);
  });

  it("picks Live tail from New logs in Live Tail, and leaves Dismiss to the watch", () => {
    historyState.lines = lines(0, 3);
    watchState.available = true;
    render(<Viewer resource="web" />);
    expect(rangePicker()).toHaveTextContent("Last hour");
    fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(watchState.dismiss).toHaveBeenCalledTimes(1);
    fireEvent.click(
      screen.getByRole("button", { name: "New logs in Live Tail" }),
    );
    expect(rangePicker()).toHaveTextContent("Live tail");
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      enabled: true,
    });
    expect(watchArgs().enabled).toBe(false);
  });

  it("holds tailed lines while the reader is away, and never on a preset", () => {
    historyState.lines = lines(0, 60);
    const { container, rerender } = render(
      <LogViewer resource="web" range={LIVE_TAIL} />,
    );
    // From the newest line, where the list opens, to the top.
    const scrollAway = () =>
      act(() => {
        const el = viewport(container);
        scrollViewportToBottom(el, 5000);
        scrollViewport(el, {
          scrollTop: 0,
          scrollHeight: 5000,
          clientHeight: 520,
        });
      });
    scrollAway();
    liveState.lines = lines(60, 75);
    rerender(<LogViewer resource="web" range={LIVE_TAIL} />);
    expect(
      screen.getByRole("button", { name: "15+ new logs" }),
    ).toBeInTheDocument();

    // On a preset, nothing is held: a resumed reader's lines show at once.
    rerender(<LogViewer key="paused" resource="web" />);
    scrollAway();
    liveState.lines = lines(60, 80);
    rerender(<LogViewer key="paused" resource="web" />);
    expect(screen.queryByRole("button", { name: /new logs$/ })).toBeNull();
  });

  it("offers View in context only while a search or filter narrows the view, and SSH where the route gives it", async () => {
    const user = userEvent.setup();
    historyState.lines = lines(0, 3);
    const contextHref = vi.fn((line: LogLine) => `/ctx/${line.key}`);
    const shell = vi.fn(() => ({ href: "/services/web/shell?instance=x" }));
    // A worker opens on All logs, which narrows nothing; a web service's
    // opening Application logs is a narrowed view, as on Render (w3/101).
    const { container, rerender } = render(
      <LogViewer
        resource="web"
        servesRequests={false}
        contextHref={contextHref}
        shell={shell}
      />,
    );
    const openMenu = async () => {
      fireEvent.pointerEnter(container.querySelector('[data-index="0"]')!);
      await user.click(
        screen.getByRole("button", { name: "Log line options" }),
      );
    };
    await openMenu();
    expect(
      screen.queryByRole("menuitem", { name: "View in context" }),
    ).toBeNull();
    expect(
      screen.getByRole("menuitem", { name: "SSH into instance" }),
    ).toHaveAttribute("href", "/services/web/shell?instance=x");
    await user.keyboard("{Escape}");

    rerender(
      <LogViewer
        key="filtered"
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, text: "m" }}
        contextHref={contextHref}
        shell={shell}
      />,
    );
    await openMenu();
    const link = screen.getByRole("menuitem", { name: "View in context" });
    expect(link).toHaveAttribute("href", "/ctx/id:0");
    expect(link).toHaveAttribute("target", "_blank");
  });

  it("marks the line a View in context link names", () => {
    historyState.lines = lines(0, 3);
    const { container } = render(
      <LogViewer resource="web" contextLine="id:1" />,
    );
    expect(container.querySelector("[data-marked]")).toHaveTextContent("m1");
  });
});

// Log Explorer Theme (w3/m531): a service's Logs tab keeps its own theme,
// in its high-contrast twin under High Contrast Mode, or follows the page.
describe("LogViewer under Log Explorer Theme (w3/m531)", () => {
  it.each(LOG_THEME_CASES)(
    "%s with High Contrast Mode %s puts %j on its root",
    (logTheme, highContrast, classes) => {
      const { container } = render(
        <LogThemeContext logTheme={logTheme} highContrast={highContrast}>
          <LogViewer resource="web" />
        </LogThemeContext>,
      );
      expect(explorerThemeClasses(container)).toEqual(classes);
    },
  );
});

// w4/m884: on a preset range with no lines and nothing searched, Render's
// explorer reads its newest line (`mostRecentLog`) and says how long ago it
// was captured, with Jump to most recent logs; with none in the plan's
// window it says so, with the plan's days.
describe("LogViewer newest-log empty state (w4/m884)", () => {
  const newestAsked = () => vi.mocked(useMostRecentLog).mock.calls.at(-1);
  const found = (ageMs: number) =>
    vi.mocked(useMostRecentLog).mockReturnValue({
      status: "found",
      timestamp: new Date(Date.now() - ageMs).toISOString(),
      retention: { days: 7, upgradePlan: "pro" },
    });

  it("reads how long ago a quiet service last logged, and Jump shows that line's range", () => {
    found(3 * 60 * 60 * 1000 + 5 * 60 * 1000);
    render(
      <Viewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
      />,
    );
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Try expanding your time window or confirm your service is running and emitting logs.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("The most recent logs were captured 3 hours ago."),
    ).toBeInTheDocument();
    // Render's state offers its Jump alone.
    expect(
      screen.queryByRole("button", { name: "Switch to Live Tail" }),
    ).toBeNull();
    // Asked for the explorer's own scope and type, from the empty read's end.
    const [scope, options] = newestAsked()!;
    const window = useHistorySpy.mock.calls.at(-1)?.[2] as { endTime: string };
    expect(scope).toEqual({
      resource: "web",
      type: "request",
      retentionResource: "web",
    });
    expect(options).toEqual({ endTime: window.endTime, skip: false });

    fireEvent.click(
      screen.getByRole("button", { name: "Jump to most recent logs" }),
    );
    expect(rangePicker()).toHaveTextContent("Last 4 hours");
    // Jump changes the range alone: the log type stays.
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toMatchObject({
      type: "request",
    });
    expect(useHistorySpy.mock.calls.at(-1)?.[3]).toBe(
      JSON.stringify(RANGE_PRESETS.find((preset) => preset.id === "4h")),
    );
  });

  it("holds the time and the button invisible while the newest line is read", () => {
    vi.mocked(useMostRecentLog).mockReturnValue({ status: "loading" });
    render(<Viewer resource="web" />);
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    const jump = screen.getByText("Jump to most recent logs");
    expect(jump).toHaveClass("invisible");
    expect(jump).toHaveAttribute("aria-hidden", "true");
  });

  it("says no log is kept in the plan's window, with the plan page below the longest", () => {
    vi.mocked(useMostRecentLog).mockReturnValue({
      status: "none",
      retention: { days: 7, upgradePlan: "pro" },
    });
    render(<Viewer resource="web" />);
    expect(screen.getByText("No logs in the past 7 days")).toBeInTheDocument();
    expect(
      screen.getByText(/^Your workspace retains logs for 7 days\./),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "upgrading your plan" }),
    ).toHaveAttribute("href", "/billing/update-plan");
    expect(screen.queryByText(/syslog/)).toBeNull();
    expect(
      screen.getByText(
        "If you expected to see recent logs, something may be preventing them from being emitted. Check that the service is deployed and running.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Jump to most recent logs" }),
    ).toBeNull();
    cleanup();

    vi.mocked(useMostRecentLog).mockReturnValue({
      status: "none",
      retention: { days: 30, upgradePlan: null },
    });
    render(<Viewer resource="web" />);
    expect(screen.getByText("No logs in the past 30 days")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "upgrading your plan" }),
    ).toBeNull();
    // Render's longest window suggests streaming the logs instead (its `Ot`
    // on Scale and higher, w6/m1100), whether or not a stream is set.
    const stream = screen.getByRole("link", {
      name: "streaming your logs to a syslog-compatible provider.",
    });
    expect(stream).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/log-streams",
    );
    expect(stream.parentElement).toHaveTextContent(
      /^Your workspace retains logs for 30 days\. If you need longer retention windows, consider streaming your logs to a syslog-compatible provider\.$/,
    );
  });

  it("keeps its own copy where the newest line is unknown", () => {
    // A failed read, and no line where no plan applies (local dev).
    for (const answer of [
      { status: "idle" as const },
      { status: "none" as const },
    ]) {
      vi.mocked(useMostRecentLog).mockReturnValue(answer);
      render(<Viewer resource="web" />);
      expect(
        screen.getByText("No logs in this time range"),
      ).toBeInTheDocument();
      cleanup();
    }
  });

  it("asks nothing for a search, Live tail or a custom range, and a search keeps its own state", () => {
    found(3 * 60 * 60 * 1000);
    render(
      <Viewer
        resource="web"
        urlFilters={{ ...EMPTY_LOG_FILTERS, text: "zzz_no_such_term" }}
      />,
    );
    expect(newestAsked()?.[1]).toMatchObject({ skip: true });
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
    expect(screen.queryByText("No logs to show")).toBeNull();
    cleanup();

    render(<Viewer resource="web" initial={LIVE_TAIL} />);
    expect(newestAsked()?.[1]).toMatchObject({ skip: true });
    cleanup();

    render(
      <Viewer
        resource="web"
        initial={{
          id: "custom",
          startTime: "2026-12-01T00:00:00.000Z",
          endTime: "2026-12-01T01:00:00.000Z",
          resolutionSeconds: 30,
        }}
      />,
    );
    expect(newestAsked()?.[1]).toMatchObject({ skip: true });
  });

  it("asks nothing while lines are shown", () => {
    historyState.lines = [
      {
        key: "k1",
        timestamp: new Date().toISOString(),
        instance: "",
        message: "hello",
        spans: null,
        resource: "",
        type: "app",
        level: "",
        method: "",
        statusCode: "",
        host: "",
        path: "",
      },
    ];
    render(<Viewer resource="web" />);
    expect(newestAsked()?.[1]).toMatchObject({ skip: true });
  });
});

// w4/819: on Live tail and a custom range, the empty explorer reads
// Render's words for its range (`Logs-*.js` `Ft`, read 2026-12-10), with no
// button: Render's has neither Switch to Live Tail nor Last 24 hours.
describe("LogViewer Live tail and custom range empty states (w4/819)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const DAY_MS = 24 * HOUR_MS;
  const customEnding = (endMs: number): LogRange => ({
    id: "custom",
    startTime: new Date(endMs - HOUR_MS).toISOString(),
    endTime: new Date(endMs).toISOString(),
    resolutionSeconds: 30,
  });
  const hobby: RangeBound & { upgradePlan?: string } = {
    maxSpanSeconds: 7 * 24 * 60 * 60,
    upgradePlan: "pro",
  };
  const noButton = () =>
    expect(
      screen.queryAllByRole("button", { name: /Live Tail|Last 24 hours|Jump/ }),
    ).toEqual([]);
  afterEach(() => {
    retention.bound = undefined;
  });

  it("reads Render's Live tail words on Live tail", () => {
    render(<Viewer resource="web" initial={LIVE_TAIL} />);
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText(
        "New log entries that match your search parameters will appear here.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("No logs in this time range")).toBeNull();
    noButton();
  });

  it("reads Render's ended words on a custom range that has ended, and its Live tail words on one still running", () => {
    render(
      <Viewer resource="web" initial={customEnding(Date.now() - HOUR_MS)} />,
    );
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText("No logs were found in the selected time range."),
    ).toBeInTheDocument();
    noButton();
    cleanup();

    render(
      <Viewer resource="web" initial={customEnding(Date.now() + HOUR_MS)} />,
    );
    expect(
      screen.getByText(
        "New log entries that match your search parameters will appear here.",
      ),
    ).toBeInTheDocument();
  });

  // Render's `Pt` (read 2026-12-14, w6/m1100): with no default log stream,
  // a log stream, or below its top plan a log stream or upgrading; with
  // one, nothing after the sentence.
  const expiredBody = () =>
    screen.getByRole("link", { name: "log retention period." }).parentElement;
  const scale = { maxSpanSeconds: 30 * 24 * 60 * 60 };

  it("suggests a log stream or upgrading below the top plan when the workspace has no log stream", () => {
    retention.bound = hobby;
    logStream.hasEndpoint = false;
    render(
      <Viewer resource="web" initial={customEnding(Date.now() - 8 * DAY_MS)} />,
    );
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    const docs = screen.getByRole("link", { name: "log retention period." });
    expect(docs).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/logging#retention-period",
    );
    expect(docs).toHaveAttribute("target", "_blank");
    expect(expiredBody()).toHaveTextContent(
      /^The time range is outside your log retention period\. Consider setting up a log stream or upgrading your workspace\.$/,
    );
    const stream = screen.getByRole("link", { name: "log stream" });
    expect(stream).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/log-streams",
    );
    expect(stream).toHaveAttribute("target", "_blank");
    expect(
      screen.getByRole("link", { name: "upgrading your workspace" }),
    ).toHaveAttribute("href", "/billing/update-plan");
    noButton();
  });

  it("suggests a log stream alone on the plan that keeps logs longest", () => {
    retention.bound = scale;
    logStream.hasEndpoint = false;
    render(
      <Viewer
        resource="web"
        initial={customEnding(Date.now() - 31 * DAY_MS)}
      />,
    );
    expect(expiredBody()).toHaveTextContent(
      /^The time range is outside your log retention period\. Consider setting up a log stream\.$/,
    );
    expect(
      screen.queryByRole("link", { name: "upgrading your workspace" }),
    ).toBeNull();
  });

  it("suggests nothing more once the workspace has a default log stream, on any plan", () => {
    logStream.hasEndpoint = true;
    for (const [bound, endMs] of [
      [hobby, Date.now() - 8 * DAY_MS],
      [scale, Date.now() - 31 * DAY_MS],
    ] as const) {
      retention.bound = bound;
      render(<Viewer resource="web" initial={customEnding(endMs)} />);
      expect(expiredBody()).toHaveTextContent(
        /^The time range is outside your log retention period\.$/,
      );
      expect(screen.queryByRole("link", { name: "log stream" })).toBeNull();
      expect(
        screen.queryByRole("link", { name: "upgrading your workspace" }),
      ).toBeNull();
      cleanup();
    }
  });

  it("suggests no log stream while the workspace's is unknown, only the plan page below the top plan", () => {
    retention.bound = hobby;
    render(
      <Viewer resource="web" initial={customEnding(Date.now() - 8 * DAY_MS)} />,
    );
    expect(expiredBody()).toHaveTextContent(
      /^The time range is outside your log retention period\. Consider upgrading your workspace\.$/,
    );
    expect(screen.queryByText(/log stream/)).toBeNull();
    cleanup();

    retention.bound = scale;
    render(
      <Viewer
        resource="web"
        initial={customEnding(Date.now() - 31 * DAY_MS)}
      />,
    );
    expect(expiredBody()).toHaveTextContent(
      /^The time range is outside your log retention period\.$/,
    );
  });

  it("keeps No matching logs for a search, whatever the range", () => {
    retention.bound = hobby;
    for (const initial of [
      LIVE_TAIL,
      customEnding(Date.now() - HOUR_MS),
      customEnding(Date.now() - 8 * DAY_MS),
    ]) {
      render(
        <Viewer
          resource="web"
          initial={initial}
          urlFilters={{ ...EMPTY_LOG_FILTERS, text: "zzz_no_such_term" }}
        />,
      );
      expect(screen.getByText("No matching logs")).toBeInTheDocument();
      expect(screen.queryByText("No logs to show")).toBeNull();
      cleanup();
    }
  });

  it("offers no button on a preset range where the newest line is unknown", () => {
    render(<Viewer resource="web" initial={DEFAULT_LOG_RANGE} />);
    expect(screen.getByText("No logs in this time range")).toBeInTheDocument();
    noButton();
  });
});

// w6/m1100: paging back to the plan's retention floor ends the list with
// Render's line (`Logs-*.js` `wi`, read 2026-12-14) in place of Load older,
// with a log stream suggested while the workspace has none. A worker's tab
// opens on All logs; a web service's opening Application logs ends with
// "All N matching logs loaded" instead (w6/302).
describe("LogViewer end-of-retention line (w6/m1100)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const DAY_MS = 24 * HOUR_MS;
  const LAST_7_DAYS = rangeFromSearch({ range: "7d" }, DEFAULT_RANGE_PRESET);
  const WORKER = { resource: "worker", servesRequests: false } as const;
  const hobby: RangeBound & { upgradePlan?: string } = {
    maxSpanSeconds: (7 * DAY_MS) / 1000,
    upgradePlan: "pro",
  };
  const lineAt = (ms: number, key: string): LogLine => ({
    key,
    timestamp: new Date(ms).toISOString(),
    instance: "",
    message: `line ${key}`,
    spans: null,
    resource: "",
    type: "app",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
  });
  // Lines from `oldestMs` up to an hour ago, as a read of the range returns.
  const loaded = (oldestMs: number) => {
    historyState.lines = [
      lineAt(oldestMs, "oldest"),
      lineAt(Date.now() - HOUR_MS, "newest"),
    ];
  };
  const END =
    "No more logs to show. Any older entries exceed your account's log retention period.";
  const endLine = () => screen.queryByText(/^No more logs to show\./);
  afterEach(() => {
    retention.bound = undefined;
  });

  it("says older entries exceed the retention period, and suggests a log stream without one", () => {
    retention.bound = hobby;
    logStream.hasEndpoint = false;
    loaded(Date.now() - 7 * DAY_MS + 10 * 60 * 1000);
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} />);
    expect(endLine()).toHaveTextContent(
      `${END} Consider setting up a log stream.`,
    );
    expect(
      screen.getByRole("link", { name: "log retention period." }),
    ).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/logging#retention-period",
    );
    expect(screen.getByRole("link", { name: "log stream." })).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/log-streams",
    );
    expect(screen.queryByRole("button", { name: "Load older" })).toBeNull();
  });

  it("says only the retention period once a stream is set, or while it is unknown", () => {
    retention.bound = hobby;
    loaded(Date.now() - 7 * DAY_MS + 10 * 60 * 1000);
    for (const hasEndpoint of [true, undefined]) {
      logStream.hasEndpoint = hasEndpoint;
      render(<Viewer {...WORKER} initial={LAST_7_DAYS} />);
      expect(endLine()).toHaveTextContent(new RegExp(`^${END}$`));
      expect(screen.queryByRole("link", { name: "log stream." })).toBeNull();
      cleanup();
    }
  });

  it("shows no line for a service younger than the floor, whose first line ends the list", () => {
    retention.bound = hobby;
    logStream.hasEndpoint = false;
    loaded(Date.now() - 2 * DAY_MS);
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} />);
    expect(screen.getByText("line oldest")).toBeInTheDocument();
    expect(endLine()).toBeNull();
  });

  it("shows no line where the range, not the plan, bounds the read", () => {
    // Last 24 hours on a plan that keeps 7 days, and no plan at all.
    retention.bound = hobby;
    logStream.hasEndpoint = false;
    loaded(Date.now() - DAY_MS + 10 * 60 * 1000);
    render(
      <Viewer
        {...WORKER}
        initial={rangeFromSearch({ range: "24h" }, DEFAULT_RANGE_PRESET)}
      />,
    );
    expect(screen.getByText("line oldest")).toBeInTheDocument();
    expect(endLine()).toBeNull();
    cleanup();

    retention.bound = undefined;
    loaded(Date.now() - 7 * DAY_MS + 10 * 60 * 1000);
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} />);
    expect(endLine()).toBeNull();
  });

  it("keeps Load older while older pages remain, and no line for a search", () => {
    retention.bound = hobby;
    logStream.hasEndpoint = false;
    loaded(Date.now() - 7 * DAY_MS + 10 * 60 * 1000);
    historyState.hasMore = true;
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} />);
    expect(screen.getByRole("button", { name: "Load older" })).toBeVisible();
    expect(endLine()).toBeNull();
    cleanup();

    historyState.hasMore = false;
    render(
      <Viewer
        {...WORKER}
        initial={LAST_7_DAYS}
        urlFilters={{ ...EMPTY_LOG_FILTERS, text: "line" }}
      />,
    );
    expect(screen.getByText("line oldest")).toBeInTheDocument();
    expect(endLine()).toBeNull();
  });
});

// w6/302: with no older page left, Render's end row reads "All N matching
// logs loaded" while its search filters are active (`Logs-*.js`, read
// 2026-12-21): a search, a label, or a log type other than All logs.
describe("LogViewer all matching logs loaded (w6/302)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const DAY_MS = 24 * HOUR_MS;
  const LAST_7_DAYS = rangeFromSearch({ range: "7d" }, DEFAULT_RANGE_PRESET);
  const WORKER = { resource: "worker", servesRequests: false } as const;
  const SEARCH = { ...EMPTY_LOG_FILTERS, text: "line" };
  const lineAt = (ms: number, key: string): LogLine => ({
    key,
    timestamp: new Date(ms).toISOString(),
    instance: "",
    message: `line ${key}`,
    spans: null,
    resource: "",
    type: "app",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
  });
  const loaded = (...ages: number[]) => {
    historyState.lines = ages.map((age, i) => lineAt(Date.now() - age, `${i}`));
  };
  const endRow = () => screen.queryByText(/matching logs loaded$/);
  afterEach(() => {
    retention.bound = undefined;
  });

  it("says all 2 matching logs are loaded once a search has no older page", () => {
    loaded(2 * HOUR_MS, HOUR_MS);
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} urlFilters={SEARCH} />);
    expect(endRow()).toHaveTextContent(/^All 2 matching logs loaded$/);
    expect(endRow()).toHaveAttribute("role", "status");
  });

  it("leaves the count out for a single line", () => {
    loaded(HOUR_MS);
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} urlFilters={SEARCH} />);
    expect(endRow()).toHaveTextContent(/^All matching logs loaded$/);
  });

  it("takes the end-of-retention line's place for a search paged back to the floor", () => {
    retention.bound = { maxSpanSeconds: (7 * DAY_MS) / 1000 };
    logStream.hasEndpoint = false;
    loaded(7 * DAY_MS - 10 * 60 * 1000, HOUR_MS);
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} urlFilters={SEARCH} />);
    expect(endRow()).toHaveTextContent(/^All 2 matching logs loaded$/);
    expect(screen.queryByText(/^No more logs to show\./)).toBeNull();
  });

  it("shows none while older pages remain", () => {
    loaded(2 * HOUR_MS, HOUR_MS);
    historyState.hasMore = true;
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} urlFilters={SEARCH} />);
    expect(screen.getByRole("button", { name: "Load older" })).toBeVisible();
    expect(endRow()).toBeNull();
  });

  it("shows none with no search on All logs", () => {
    loaded(2 * HOUR_MS, HOUR_MS);
    render(<Viewer {...WORKER} initial={LAST_7_DAYS} />);
    expect(screen.getByText("line 0")).toBeInTheDocument();
    expect(endRow()).toBeNull();
  });

  it("counts a web service's opening Application logs as narrowed, as Render's explorer does", () => {
    loaded(2 * HOUR_MS, HOUR_MS);
    render(<Viewer resource="web" initial={LAST_7_DAYS} />);
    expect(endRow()).toHaveTextContent(/^All 2 matching logs loaded$/);
  });
});

// w4/m884: Render's Custom picker offers "Open in metrics" on a service's
// Logs: its Metrics page on the window the picker holds, in a new tab.
describe("LogViewer Open in metrics (w4/m884)", () => {
  beforeAll(() => {
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
  });

  it("opens the service's Metrics page on the custom window", async () => {
    const user = userEvent.setup();
    render(<Viewer resource="srv-web" />);
    await user.click(rangePicker());
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    fireEvent.change(screen.getByLabelText("Start"), {
      target: { value: "2026-07-01T00:00" },
    });
    fireEvent.change(screen.getByLabelText("End"), {
      target: { value: "2026-07-01T06:00" },
    });
    const link = screen.getByRole("link", { name: "Open in metrics" });
    expect(link).toHaveAttribute("target", "_blank");
    const href = new URL(link.getAttribute("href")!, "https://dashboard.test");
    expect(href.pathname).toBe("/services/srv-web/metrics");
    // The Metrics page reads the link as the same window.
    const opened = rangeFromSearch(
      parseServiceMetricsSearch(Object.fromEntries(href.searchParams)),
      DEFAULT_RANGE_PRESET,
    );
    expect(opened).toMatchObject({
      id: "custom",
      startTime: new Date("2026-07-01T00:00").toISOString(),
      endTime: new Date("2026-07-01T06:00").toISOString(),
    });
  });
});

// w4/821: every failed read reads Render's explorer's title and its kind's
// sentence, in English and in the dashboard's language.
describe("LogViewer failed read in Render's words", () => {
  it.each(LOG_READ_FAILURES)("reads $name", ({ error, en }) => {
    historyState.error = error();
    render(<LogViewer resource="web" />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      LOG_READ_FAILURE_TITLE.en,
    );
    expect(screen.getByText(en)).toBeInTheDocument();
  });

  it.each(LOG_READ_FAILURES)(
    "reads $name in Chinese",
    async ({ error, zh }) => {
      const i18n = (await import("@/i18n/init")).default;
      await i18n.changeLanguage("zh");
      try {
        historyState.error = error();
        render(<LogViewer resource="web" />);
        expect(screen.getByRole("alert")).toHaveTextContent(
          LOG_READ_FAILURE_TITLE.zh,
        );
        expect(screen.getByText(zh)).toBeInTheDocument();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );
});

// w38/m1054: embedded one-off job logs (and cron logs, w35/m935) pass
// displayInstanceId={false}: zero unskipped instance discovery queries, no
// Instance filter control, and any incoming instance filter value is stripped.
describe("LogViewer without instance filter (w38/m1054)", () => {
  it("skips instance label discovery, omits the Instance filter, and strips instance filter state", async () => {
    const user = userEvent.setup();
    discoverySpy.mockClear();
    render(
      <LogViewer
        resource="job-1"
        servesRequests={false}
        displayInstanceId={false}
        urlFilters={{ ...EMPTY_LOG_FILTERS, instance: "pod-stale" }}
      />,
    );

    const instanceCalls = discoverySpy.mock.calls.filter(
      ([, label]) => label === "instance",
    );
    expect(instanceCalls.length).toBeGreaterThan(0);
    for (const [, , opts] of instanceCalls) {
      expect(opts).toMatchObject({ skip: true });
    }
    expect(useHistorySpy.mock.calls.at(-1)?.[1]).toMatchObject({
      instance: "",
    });
    expect(useLiveLogsSpy.mock.calls.at(-1)?.[0]).toMatchObject({
      instance: "",
    });
    // Stripping the hidden instance filter keeps the empty state unfiltered.
    expect(screen.getByText("No logs in this time range")).toBeInTheDocument();
    expect(screen.queryByText("No matching logs")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(
      screen.queryByRole("combobox", { name: "Instance" }),
    ).not.toBeInTheDocument();
  });

  it("keeps instance discovery and filter control on service Logs by default", async () => {
    const user = userEvent.setup();
    discoverySpy.mockClear();
    render(<LogViewer resource="srv-web" />);

    expect(discoverySpy).toHaveBeenCalledWith(
      "srv-web",
      "instance",
      expect.objectContaining({ skip: false }),
    );
    await user.click(screen.getByRole("button", { name: "Filters" }));
    expect(
      screen.getByRole("combobox", { name: "Instance" }),
    ).toBeInTheDocument();
  });
});
