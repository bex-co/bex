import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState, type ReactNode } from "react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  LOG_READ_FAILURE_TITLE,
  LOG_READ_FAILURES,
} from "@/test/log-read-failures";
import { ProjectLogViewer } from "../project-log-viewer";
import { useMostRecentLog } from "../../hooks/use-most-recent-log";
import type { UseLogHistoryResult } from "../../hooks/use-log-history";
import {
  EMPTY_LOG_FILTERS,
  LOG_TYPE_APP,
  LOG_TYPE_REQUEST,
  type LogLine,
  type ProjectLogScope,
} from "../../types";
import {
  DEFAULT_LOG_RANGE,
  LIVE_TAIL,
  type LogRange,
} from "../../lib/log-range";
import { logContextSearch } from "../../lib/log-search";
import {
  DEFAULT_RANGE_PRESET,
  parseCustomRange,
  rangeFromSearch,
} from "@/features/metrics/lib/range";
import { setupVirtualGeometry } from "@/test/virtual-geometry";
import { ProjectLogViewPageSkeleton } from "@/common/components/route-skeletons";
import {
  explorerThemeClasses,
  LOG_THEME_CASES,
  LogThemeContext,
} from "@/test/log-theme";

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
// A project observability view's explorer (w3/m505): the history and the tail
// read the view's scope, each line names its resource, and every state reads
// differently — none says "no logs" for a read that failed.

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
// The paused view's new-line watch (w3/m528).
const watchState = { available: false, dismiss: vi.fn() };
const useNewLogsWatchSpy = vi.fn();
vi.mock("../../hooks/use-live-logs", () => ({
  useLiveLogs: (...args: unknown[]) => {
    useLiveLogsSpy(...args);
    return { lines: [], status: "open" };
  },
  useNewLogsWatch: (...args: unknown[]) => {
    useNewLogsWatchSpy(...args);
    return watchState;
  },
}));
// A chip's values (Render's "Common filter values"): the view's own
// discovery, read only while a chip is typed (w4/m887).
const discoverySpy = vi.fn();
vi.mock("../../hooks/use-log-label-values", () => ({
  useProjectLogLabelDiscovery: (...args: unknown[]) => {
    discoverySpy(...args);
    return args[1] === "instance"
      ? { values: ["srv-web-ab1cd", "srv-web-xy9zq"], status: "ready" }
      : { values: [], status: "loading" };
  },
}));
const retentionSpy = vi.fn();
// The plan's log window: unbounded, unless a test sets one (w4/819).
const retention: {
  bound: { maxSpanSeconds: number; upgradePlan?: string } | undefined;
} = { bound: undefined };
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: (resource: string) => {
    retentionSpy(resource);
    return retention.bound;
  },
}));
// The workspace's default log stream (w6/m1100): unknown unless a test sets
// it.
const logStream: { hasEndpoint: boolean | undefined } = {
  hasEndpoint: undefined,
};
vi.mock("@/features/observability/hooks/use-log-stream-endpoint", () => ({
  useHasLogStreamEndpoint: () => logStream.hasEndpoint,
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({
    to,
    params,
    children,
  }: {
    to: string;
    params?: Record<string, string>;
    children: ReactNode;
  }) => (
    <a href={to.replace(/\$(\w+)/g, (_, key: string) => params?.[key] ?? "")}>
      {children}
    </a>
  ),
}));

setupVirtualGeometry();

const SCOPE: ProjectLogScope = {
  project: "prj-observed",
  filterDocument: { filters: [], version: 1 },
};

function line(over: Partial<LogLine>): LogLine {
  return {
    key: over.key ?? "k",
    timestamp: new Date().toISOString(),
    instance: "",
    resource: "",
    type: "app",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
    message: "",
    spans: null,
    ...over,
  };
}

// The view's page owns the range (the URL's `r`); this holds it the same way.
function Viewer({
  logType,
  initial,
}: {
  logType: typeof LOG_TYPE_APP | typeof LOG_TYPE_REQUEST;
  initial: LogRange;
}) {
  const [range, setRange] = useState(initial);
  return (
    <ProjectLogViewer
      scope={SCOPE}
      logType={logType}
      range={range}
      onRangeChange={setRange}
    />
  );
}

function viewer(
  logType: typeof LOG_TYPE_APP | typeof LOG_TYPE_REQUEST,
  range: LogRange = DEFAULT_LOG_RANGE,
) {
  return render(<Viewer logType={logType} initial={range} />);
}

const rangePicker = () =>
  screen.getByRole("combobox", { name: "Log history range" });

const resources = [
  {
    id: "srv-web",
    name: "storefront",
    type: "web_service",
    environmentId: null,
  },
  { id: "dpg-db", name: "orders-db", type: "postgres", environmentId: null },
];

beforeEach(() => {
  Object.assign(historyState, {
    lines: [],
    loading: false,
    error: undefined,
    storeUnavailable: false,
    hasMore: false,
    resources: undefined,
  });
  useHistorySpy.mockReset();
  useLiveLogsSpy.mockReset();
  retentionSpy.mockReset();
  retention.bound = undefined;
  logStream.hasEndpoint = undefined;
});

describe("ProjectLogViewer", () => {
  it("corrects a late search URL after clearing without disturbing a new draft", () => {
    const write = vi.fn();
    const page = (text: string) => (
      <ProjectLogViewer
        scope={SCOPE}
        logType={LOG_TYPE_APP}
        range={LIVE_TAIL}
        onRangeChange={() => undefined}
        urlFilters={{ ...EMPTY_LOG_FILTERS, text }}
        onFiltersChange={write}
      />
    );
    const { rerender } = render(page(""));
    const box = () => screen.getByLabelText("Search logs");
    const submit = (text: string) => {
      fireEvent.change(box(), { target: { value: text } });
      fireEvent.keyDown(box(), { key: "Enter" });
    };
    submit("first");
    submit("");
    expect(write.mock.calls.map(([filters]) => filters.text)).toEqual([
      "first",
      "",
    ]);
    fireEvent.change(box(), { target: { value: "next draft" } });
    write.mockClear();
    rerender(page("first"));
    expect(write).toHaveBeenCalledExactlyOnceWith(EMPTY_LOG_FILTERS);
    expect(box()).toHaveValue("next draft");
    expect(useHistorySpy.mock.calls.at(-1)![1].text).toBe("");
    rerender(page(""));
    write.mockClear();
    submit("");
    expect(write).not.toHaveBeenCalled();
  });

  it("reads the view's scope with its log type, history and tail alike", () => {
    viewer(LOG_TYPE_REQUEST, LIVE_TAIL);
    const [resource, filters, , , , scope] = useHistorySpy.mock.calls.at(-1)!;
    expect(resource).toBe("");
    expect(filters.type).toBe("request");
    expect(scope).toBe(SCOPE);
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({
        project: SCOPE,
        type: "request",
        enabled: true,
      }),
    );
  });

  // w6/362: bex-api refuses a wildcard typed as `instance:`, and still reads one
  // a view was saved with, which it knows by the filter document it comes in.
  it("sends a saved wildcard Instance in the view's document, never as a typed filter", () => {
    const scope: ProjectLogScope = {
      project: "prj-observed",
      filterDocument: {
        filters: [{ field: "INSTANCE", operator: "IS", values: ["srv-web-*"] }],
        version: 1,
      },
    };
    render(
      <ProjectLogViewer
        scope={scope}
        logType={LOG_TYPE_APP}
        range={LIVE_TAIL}
        onRangeChange={vi.fn()}
      />,
    );
    const [, filters, , , , read] = useHistorySpy.mock.calls.at(-1)!;
    expect(read).toBe(scope);
    expect(filters.instance).toBe("");
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ project: scope, instance: "", enabled: true }),
    );
  });

  it("names each line's resource and bounds the range by the project's plan", () => {
    historyState.resources = resources;
    historyState.lines = [
      line({ key: "1", resource: "srv-web", message: "web line" }),
      line({ key: "2", resource: "dpg-db", message: "pg line" }),
    ];
    viewer(LOG_TYPE_APP);
    expect(screen.getByRole("link", { name: "[storefront]" })).toHaveAttribute(
      "href",
      "/services/srv-web",
    );
    expect(screen.getByRole("link", { name: "[orders-db]" })).toHaveAttribute(
      "href",
      "/databases/dpg-db",
    );
    expect(retentionSpy).toHaveBeenLastCalledWith("srv-web");
  });

  it("says a view with nothing in it is empty, apart from a quiet range", () => {
    historyState.resources = [];
    viewer(LOG_TYPE_REQUEST);
    expect(
      screen.getByText("Nothing to read in this view yet"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Request Logs read the project's web services, and there are none in this view yet.",
      ),
    ).toBeInTheDocument();
  });

  it("says a quiet range is quiet", () => {
    historyState.resources = resources;
    viewer(LOG_TYPE_APP);
    expect(screen.getByText("No logs in this range")).toBeInTheDocument();
    expect(
      screen.queryByText("Nothing to read in this view yet"),
    ).not.toBeInTheDocument();
  });

  it("shows the Pro-plan refusal for Request Logs on Hobby, with no tail", () => {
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
    viewer(LOG_TYPE_REQUEST, LIVE_TAIL);
    expect(
      screen.getByText("HTTP request logs require the Pro plan"),
    ).toBeInTheDocument();
    // A Live tail link reads Last hour there, with Live tail disabled.
    expect(rangePicker()).toHaveTextContent("Last hour");
    expect(screen.getByRole("link", { name: "Open Billing" })).toHaveAttribute(
      "href",
      "/billing",
    );
    expect(screen.queryByText("No logs in this range")).not.toBeInTheDocument();
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: false }),
    );
  });

  it("shows Render's Too many resources for a view past 100, with no tail or watch (w4/m886)", () => {
    historyState.error = new CombinedGraphQLErrors({
      errors: [
        {
          message:
            "bad request: this view reads 101 resources, and one project log query reads at most 100; provide resource or narrow it with an Environment, Resource or Resource Type filter",
          extensions: {
            errorCode: "too_many_resources",
            code: 400,
            resources: 101,
            maxResources: 100,
          },
        },
      ],
    } as never);
    viewer(LOG_TYPE_APP, LIVE_TAIL);
    expect(screen.getByText("Too many resources")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Logs can show up to 100 resources at a time. Use filters to narrow this view by environment, resource type, or resource.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(LOG_READ_FAILURE_TITLE.en)).toBeNull();
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: false }),
    );

    viewer(LOG_TYPE_REQUEST, DEFAULT_LOG_RANGE);
    expect(useNewLogsWatchSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: false }),
    );
  });

  it("never reads a failed or timed-out read as an empty one", () => {
    historyState.error = new Error("upstream exploded");
    historyState.resources = [];
    const { unmount } = viewer(LOG_TYPE_APP);
    expect(screen.getByText(LOG_READ_FAILURE_TITLE.en)).toBeInTheDocument();
    expect(
      screen.queryByText("Nothing to read in this view yet"),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("No logs in this range")).not.toBeInTheDocument();
    unmount();

    historyState.error = codedGraphQLError("QUERY_TIMEOUT");
    viewer(LOG_TYPE_APP);
    expect(screen.queryByText("No logs in this range")).not.toBeInTheDocument();
  });

  it("says the log store is missing rather than empty", () => {
    historyState.storeUnavailable = true;
    viewer(LOG_TYPE_REQUEST);
    expect(
      screen.getByText("Request logs need the log store"),
    ).toBeInTheDocument();
  });

  it.each([LOG_TYPE_APP, LOG_TYPE_REQUEST] as const)(
    "submits only the fields offered on %s",
    (type) => {
      viewer(type, LIVE_TAIL);
      const input = screen.getByRole("textbox", { name: "Search logs" });
      fireEvent.change(input, { target: { value: "method:GET" } });
      fireEvent.keyDown(input, { key: "Enter" });
      const request = type === LOG_TYPE_REQUEST;
      const text = request ? "" : "method:GET";
      expect(input).toHaveValue(text);
      expect(useHistorySpy.mock.calls.at(-1)![1]).toMatchObject({
        method: request ? "GET" : "",
        text,
      });
      expect(useLiveLogsSpy.mock.calls.at(-1)![0]).toMatchObject({ text });
    },
  );

  it("turns a typed level: operator into a chip and the rest into text", () => {
    viewer(LOG_TYPE_APP);
    fireEvent.change(screen.getByRole("textbox", { name: "Search logs" }), {
      target: { value: "level:error timeout" },
    });
    fireEvent.keyDown(screen.getByRole("textbox", { name: "Search logs" }), {
      key: "Enter",
    });
    const filters = useHistorySpy.mock.calls.at(-1)![1];
    expect(filters).toMatchObject({ level: "error", text: "timeout" });
    expect(
      screen.getByRole("button", { name: "level: error" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Search logs" })).toHaveValue(
      "timeout",
    );
  });

  // Render's project views pass their log type's fields (`ProjectLogs-*.js`:
  // Application Logs `app`, Request Logs `request`; w4/m887).
  it("offers level: and instance: in Application Logs, every request field in Request Logs", async () => {
    const user = userEvent.setup();
    const fields = async () => {
      await user.click(screen.getByRole("textbox", { name: "Search logs" }));
      return within(screen.getByRole("listbox", { name: "Add a filter" }))
        .getAllByRole("option")
        .map((option) => option.textContent);
    };
    const { unmount } = viewer(LOG_TYPE_APP);
    expect(await fields()).toEqual([
      "level:info, debug, warning, error, ...",
      "instance:lqtnn, 22nrk, sn5g9, jjfpc, ...",
    ]);
    expect(screen.getByRole("link", { name: "Syntax tips" })).toHaveAttribute(
      "href",
      "https://bex.co/docs/platform/logging#wildcards-and-regular-expressions",
    );
    unmount();
    viewer(LOG_TYPE_REQUEST);
    expect((await fields()).map((field) => field?.split(":")[0])).toEqual([
      "level",
      "method",
      "status_code",
      "host",
      "path",
      "instance",
    ]);
  });

  it("lists a chip's values from the view's discovery while it is typed, and filters by the one picked", async () => {
    const user = userEvent.setup();
    viewer(LOG_TYPE_APP);
    // Nothing is read while no chip is typed.
    expect(discoverySpy).toHaveBeenLastCalledWith("prj-observed", "", "app", {
      skip: true,
    });
    await user.click(screen.getByRole("textbox", { name: "Search logs" }));
    await user.keyboard("instance:");
    expect(discoverySpy).toHaveBeenLastCalledWith(
      "prj-observed",
      "instance",
      "app",
      { skip: false },
    );
    const values = screen.getByRole("listbox", {
      name: "Common filter values",
    });
    // Each instance by the slug its lines show.
    expect(
      within(values)
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["ab1cd", "xy9zq"]);
    await user.keyboard("{ArrowDown}{ArrowDown}{Enter}");
    expect(useHistorySpy.mock.calls.at(-1)![1].instance).toBe("srv-web-xy9zq");
    expect(
      screen.getByRole("button", { name: "instance: xy9zq" }),
    ).toBeInTheDocument();
  });

  // The loading panel fills the screen, so a read that answers without lines
  // keeps that box instead of collapsing to a short card under it, as the
  // service Logs tab does (production's walk at 1440 and 390, w3/m505).
  const planRefusal = () =>
    new CombinedGraphQLErrors({
      errors: [
        {
          message: "HTTP request logs require the Pro plan or higher",
          extensions: { code: "PLAN_FEATURE_REQUIRED", feature: "requestLogs" },
        },
      ],
    } as never);
  it.each([
    [
      "the Pro-plan refusal",
      LOG_TYPE_REQUEST,
      "HTTP request logs require the Pro plan",
      () => {
        historyState.error = planRefusal();
      },
    ],
    [
      "a missing log store",
      LOG_TYPE_REQUEST,
      "Request logs need the log store",
      () => {
        historyState.storeUnavailable = true;
      },
    ],
    [
      "a timed-out read",
      LOG_TYPE_APP,
      "Your search timed out. Try narrowing the time range.",
      () => {
        historyState.error = codedGraphQLError("QUERY_TIMEOUT");
      },
    ],
    [
      "a failed read",
      LOG_TYPE_APP,
      LOG_READ_FAILURE_TITLE.en,
      () => {
        historyState.error = new Error("upstream exploded");
      },
    ],
    [
      "a view with nothing in it",
      LOG_TYPE_APP,
      "Nothing to read in this view yet",
      () => {
        historyState.resources = [];
      },
    ],
    [
      "a quiet range",
      LOG_TYPE_APP,
      "No logs in this range",
      () => {
        historyState.resources = resources;
      },
    ],
  ] as const)(
    "draws %s in the loading panel's own box",
    (_, logType, title, arrange) => {
      historyState.loading = true;
      const loading = viewer(logType);
      const panelHeight = loading
        .getByRole("status", { name: "Loading logs…" })
        .querySelector<HTMLElement>("[style]")?.style.height;
      expect(panelHeight).toMatch(/^\d+px$/);
      loading.unmount();

      historyState.loading = false;
      arrange();
      viewer(logType);
      expect(
        screen.getByText(title).closest<HTMLElement>("[style]")?.style.height,
      ).toBe(panelHeight);
    },
  );

  it("clears the live tail on Shift+L and maximizes from its toolbar (w3/m509)", () => {
    historyState.lines = [line({ key: "a", message: "from the web" })];
    historyState.resources = resources;
    const { container } = viewer(LOG_TYPE_APP, LIVE_TAIL);
    fireEvent.keyDown(window, { key: "L", shiftKey: true });
    expect(screen.getByText("Logs cleared")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Maximize" }));
    expect(container.firstElementChild?.className).toContain("fixed inset-0");
  });

  it("clears the live tail from Options ▸ Clear logs, and lists none on a preset (w3/092)", async () => {
    const user = userEvent.setup();
    historyState.lines = [line({ key: "a", message: "from the web" })];
    historyState.resources = resources;
    viewer(LOG_TYPE_APP, LIVE_TAIL);
    const options = () =>
      user.click(screen.getByRole("button", { name: "Log options" }));
    await options();
    await user.click(screen.getByRole("menuitem", { name: /Clear logs/ }));
    expect(screen.getByText("Logs cleared")).toBeInTheDocument();

    await user.click(rangePicker());
    await user.click(screen.getByRole("option", { name: "Last hour" }));
    expect(screen.getByText("from the web")).toBeInTheDocument();
    await options();
    expect(screen.getByRole("menuitem", { name: /Copy logs/ })).toBeVisible();
    expect(screen.queryByRole("menuitem", { name: /Clear logs/ })).toBeNull();
  });

  it("reserves the ready Maximize and Options buttons in the pending frame (w3/m509)", () => {
    const sizes = (root: HTMLElement) =>
      [...root.querySelectorAll<HTMLElement>("button, [data-slot=skeleton]")]
        .filter((el) => el.className.includes("max-lg:size-11"))
        .map((el) =>
          el.className
            .split(/\s+/)
            .filter((name) => /^(\w+:)*size-/.test(name))
            .sort()
            .join(" "),
        );
    const ready = sizes(viewer(LOG_TYPE_APP).container);
    expect(ready).toHaveLength(2);
    expect(sizes(render(<ProjectLogViewPageSkeleton />).container)).toEqual(
      ready,
    );
  });

  // It was 36px beside a 32px range (w3-routine/328).
  it("keeps the search box as tall as the range beside it, ready and pending", () => {
    const ready = viewer(LOG_TYPE_APP).container;
    expect(ready.querySelector("[data-touch-box]")).toHaveClass("min-h-8");
    const [search, range] = render(
      <ProjectLogViewPageSkeleton />,
    ).container.querySelector('[data-skeleton-region="log-toolbar"]')!.children;
    for (const el of [search, range]) {
      expect(el).toHaveClass("h-8", "max-lg:h-11", "pointer-coarse:h-11");
    }
  });

  // Live tail is a range (w3/m537): neither the toolbar nor its pending
  // frame holds a Live switch, and the pending row is the ready one's
  // [search | range | Maximize | Options].
  it("holds no Live switch, ready or pending, and lists Live tail first in the range, then Render's log ranges (w3/100)", async () => {
    const user = userEvent.setup();
    const ready = viewer(LOG_TYPE_APP).container;
    const pending = render(<ProjectLogViewPageSkeleton />).container;
    for (const root of [ready, pending]) {
      expect(within(root).queryByRole("switch", { hidden: true })).toBeNull();
    }
    expect(
      pending.querySelector('[data-skeleton-region="log-toolbar"]')!.children,
    ).toHaveLength(3);
    await user.click(rangePicker());
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual([
      "Live tail",
      "Last hour",
      "Last 4 hours",
      "Last 24 hours",
      "Last 2 days",
      "Last 7 days",
      "Last 14 days",
      "Last 30 days",
      "Custom…",
    ]);
  });
});

// Render's explorer pieces in a project view (w3/m528): a View in context link
// opens paused on its marked line, the link is offered only while a search
// narrows the view, and a project view offers no SSH (Render passes
// `servicePath: null`).
describe("ProjectLogViewer row menu and paused watch (w3/m528)", () => {
  beforeEach(() => {
    watchState.available = false;
    useNewLogsWatchSpy.mockReset();
  });
  const watchArgs = () =>
    useNewLogsWatchSpy.mock.calls.at(-1)?.[0] as {
      enabled: boolean;
      subscription: Record<string, unknown>;
    };

  it("opens a View in context link on its custom range and marked line, with no tail and no watch", () => {
    const marked = line({ key: "id:a", message: "first" });
    historyState.lines = [marked];
    const context = logContextSearch(marked)!;
    const { container } = render(
      <ProjectLogViewer
        scope={SCOPE}
        logType={LOG_TYPE_APP}
        range={parseCustomRange(context.rangeStart, context.rangeEnd)!}
        onRangeChange={() => undefined}
        contextLine="id:a"
      />,
    );
    expect(container.querySelector("[data-marked]")).toHaveTextContent("first");
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: false }),
    );
    expect(watchArgs().enabled).toBe(false);
  });

  it("watches a preset range for a new line, and picks Live tail from New logs in Live Tail", async () => {
    const user = userEvent.setup();
    historyState.lines = [line({ key: "id:a", message: "first" })];
    watchState.available = true;
    viewer(LOG_TYPE_APP);
    expect(watchArgs().enabled).toBe(true);
    expect(watchArgs().subscription).toMatchObject({
      project: SCOPE,
      type: LOG_TYPE_APP,
    });
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: false }),
    );
    await user.click(
      screen.getByRole("button", { name: "New logs in Live Tail" }),
    );
    expect(rangePicker()).toHaveTextContent("Live tail");
    expect(useLiveLogsSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ enabled: true }),
    );
    expect(watchArgs().enabled).toBe(false);
  });

  it("offers View in context once a search narrows the view, and never SSH", async () => {
    const user = userEvent.setup();
    historyState.lines = [
      line({ key: "id:a", message: "first", instance: "srv-web-abcde" }),
    ];
    const contextHref = vi.fn(() => "/ctx");
    const { container } = render(
      <ProjectLogViewer
        scope={SCOPE}
        logType={LOG_TYPE_APP}
        range={DEFAULT_LOG_RANGE}
        onRangeChange={() => undefined}
        contextHref={contextHref}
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
      screen.queryByRole("menuitem", { name: "SSH into instance" }),
    ).toBeNull();
    await user.keyboard("{Escape}");
    await user.type(
      screen.getByRole("textbox", { name: "Search logs" }),
      "first",
    );
    await user.keyboard("{Enter}");
    await openMenu();
    expect(
      screen.getByRole("menuitem", { name: "View in context" }),
    ).toHaveAttribute("href", "/ctx");
  });
});

// Log Explorer Theme (w3/m531): a project's Application Logs and Request
// Logs views keep their own theme, in its high-contrast twin under High
// Contrast Mode.
describe("ProjectLogViewer under Log Explorer Theme (w3/m531)", () => {
  it.each(
    LOG_THEME_CASES.flatMap(([logTheme, highContrast, classes]) =>
      ([LOG_TYPE_APP, LOG_TYPE_REQUEST] as const).map(
        (logType) => [logType, logTheme, highContrast, classes] as const,
      ),
    ),
  )(
    "the %s view under %s with High Contrast Mode %s puts %j on its root",
    (logType, logTheme, highContrast, classes) => {
      const { container } = render(
        <LogThemeContext logTheme={logTheme} highContrast={highContrast}>
          <ProjectLogViewer
            scope={SCOPE}
            logType={logType}
            range={DEFAULT_LOG_RANGE}
            onRangeChange={() => undefined}
          />
        </LogThemeContext>,
      );
      expect(explorerThemeClasses(container)).toEqual([...classes]);
    },
  );
});

// w4/m884: a project view's preset range with no lines and nothing searched
// reads Render's newest-log state (its project views ask `mostRecentLog`
// too) for the view's scope and type, with the plan of its resources. A
// project view has no Metrics page, so its Custom picker offers no Open in
// metrics, as Render's (`servicePath: null`).
describe("ProjectLogViewer newest log (w4/m884)", () => {
  beforeAll(() => {
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
  });

  it("reads when the view last logged, and Jump shows that line's range", () => {
    historyState.resources = resources;
    vi.mocked(useMostRecentLog).mockReturnValue({
      status: "found",
      timestamp: new Date(Date.now() - 26 * 60 * 60 * 1000).toISOString(),
      retention: { days: 7, upgradePlan: "pro" },
    });
    viewer(LOG_TYPE_REQUEST);
    expect(
      screen.getByText("The most recent logs were captured 1 day ago."),
    ).toBeInTheDocument();
    const window = useHistorySpy.mock.calls.at(-1)?.[2] as { endTime: string };
    expect(vi.mocked(useMostRecentLog).mock.calls.at(-1)).toEqual([
      {
        resource: "",
        project: SCOPE,
        type: "request",
        retentionResource: "srv-web",
      },
      { endTime: window.endTime, skip: false },
    ]);
    fireEvent.click(
      screen.getByRole("button", { name: "Jump to most recent logs" }),
    );
    expect(rangePicker()).toHaveTextContent("Last 2 days");
  });

  it("asks nothing for a view with nothing to read in it", () => {
    historyState.resources = [];
    viewer(LOG_TYPE_APP);
    expect(vi.mocked(useMostRecentLog).mock.calls.at(-1)?.[1]).toMatchObject({
      skip: true,
    });
  });

  it("offers no Open in metrics", async () => {
    const user = userEvent.setup();
    viewer(LOG_TYPE_APP);
    await user.click(rangePicker());
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Open in metrics" })).toBeNull();
  });
});

// w4/819: a project's views read Render's words for an empty Live tail or
// custom range (`Logs-*.js` `Ft`, read 2026-12-10), as its project views pass
// no copy of their own.
describe("ProjectLogViewer Live tail and custom range empty states (w4/819)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const DAY_MS = 24 * HOUR_MS;
  const customEnding = (endMs: number): LogRange => ({
    id: "custom",
    startTime: new Date(endMs - HOUR_MS).toISOString(),
    endTime: new Date(endMs).toISOString(),
    resolutionSeconds: 30,
  });

  it("reads Render's Live tail words on Live tail", () => {
    historyState.resources = resources;
    viewer(LOG_TYPE_APP, LIVE_TAIL);
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText(
        "New log entries that match your search parameters will appear here.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("No logs in this range")).toBeNull();
  });

  it("reads Render's ended words on a custom range that has ended", () => {
    historyState.resources = resources;
    viewer(LOG_TYPE_REQUEST, customEnding(Date.now() - HOUR_MS));
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText("No logs were found in the selected time range."),
    ).toBeInTheDocument();
  });

  it("says a custom range before the plan's window is outside the retention period, with no upgrade on the longest", () => {
    historyState.resources = resources;
    retention.bound = { maxSpanSeconds: 30 * 24 * 60 * 60 };
    viewer(LOG_TYPE_APP, customEnding(Date.now() - 31 * DAY_MS));
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "log retention period." }).parentElement,
    ).toHaveTextContent(
      /^The time range is outside your log retention period\.$/,
    );
    expect(
      screen.queryByRole("link", { name: "upgrading your workspace" }),
    ).toBeNull();
    // The plan is any of the view's resources', as the picker reads it.
    expect(retentionSpy).toHaveBeenLastCalledWith("srv-web");
  });

  it("suggests a log stream on the longest window while the workspace has none (w6/m1100)", () => {
    historyState.resources = resources;
    retention.bound = { maxSpanSeconds: 30 * 24 * 60 * 60 };
    logStream.hasEndpoint = false;
    viewer(LOG_TYPE_REQUEST, customEnding(Date.now() - 31 * DAY_MS));
    expect(
      screen.getByRole("link", { name: "log retention period." }).parentElement,
    ).toHaveTextContent(
      /^The time range is outside your log retention period\. Consider setting up a log stream\.$/,
    );
  });
});

// w6/m1100: a project view paged back to the plan's floor ends with Render's
// end-of-retention line, as Render's project views share its explorer.
describe("ProjectLogViewer end-of-retention line (w6/m1100)", () => {
  const DAY_MS = 24 * 60 * 60 * 1000;
  const LAST_7_DAYS = rangeFromSearch({ range: "7d" }, DEFAULT_RANGE_PRESET);
  const END =
    "No more logs to show. Any older entries exceed your account's log retention period.";

  it("ends a list paged back to the floor, and suggests a log stream without one", () => {
    historyState.resources = resources;
    retention.bound = {
      maxSpanSeconds: (7 * DAY_MS) / 1000,
      upgradePlan: "pro",
    };
    logStream.hasEndpoint = false;
    historyState.lines = [
      line({
        key: "oldest",
        timestamp: new Date(Date.now() - 7 * DAY_MS + 60_000).toISOString(),
        resource: "srv-web",
        message: "oldest line",
      }),
    ];
    viewer(LOG_TYPE_APP, LAST_7_DAYS);
    expect(screen.getByText(/^No more logs to show\./)).toHaveTextContent(
      `${END} Consider setting up a log stream.`,
    );
    cleanup();

    logStream.hasEndpoint = true;
    viewer(LOG_TYPE_APP, LAST_7_DAYS);
    expect(screen.getByText(/^No more logs to show\./)).toHaveTextContent(
      new RegExp(`^${END}$`),
    );
  });
});

// w6/302: a searched project view with no older page ends with Render's
// "All N matching logs loaded". The view's own log type is no search:
// Render's project views keep their explorer's type at All logs.
describe("ProjectLogViewer all matching logs loaded (w6/302)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const LAST_7_DAYS = rangeFromSearch({ range: "7d" }, DEFAULT_RANGE_PRESET);
  const loaded = (...ages: number[]) => {
    historyState.resources = resources;
    historyState.lines = ages.map((age, i) =>
      line({
        key: `${i}`,
        timestamp: new Date(Date.now() - age).toISOString(),
        resource: "srv-web",
        message: `line ${i}`,
      }),
    );
  };
  const view = (
    logType: typeof LOG_TYPE_APP | typeof LOG_TYPE_REQUEST,
    text: string,
  ) =>
    render(
      <ProjectLogViewer
        scope={SCOPE}
        logType={logType}
        range={LAST_7_DAYS}
        onRangeChange={() => undefined}
        urlFilters={{ ...EMPTY_LOG_FILTERS, text }}
      />,
    );
  const endRow = () => screen.queryByText(/matching logs loaded$/);

  it("says all 2 matching logs are loaded once a search has no older page", () => {
    loaded(2 * HOUR_MS, HOUR_MS);
    view(LOG_TYPE_APP, "line");
    expect(endRow()).toHaveTextContent(/^All 2 matching logs loaded$/);
  });

  it("leaves the count out for a single line", () => {
    loaded(HOUR_MS);
    view(LOG_TYPE_REQUEST, "line");
    expect(endRow()).toHaveTextContent(/^All matching logs loaded$/);
  });

  it("shows none while older pages remain", () => {
    loaded(2 * HOUR_MS, HOUR_MS);
    historyState.hasMore = true;
    view(LOG_TYPE_APP, "line");
    expect(screen.getByRole("button", { name: "Load older" })).toBeVisible();
    expect(endRow()).toBeNull();
  });

  it.each([LOG_TYPE_APP, LOG_TYPE_REQUEST] as const)(
    "shows none with no search on a %s view",
    (logType) => {
      loaded(2 * HOUR_MS, HOUR_MS);
      view(logType, "");
      expect(screen.getByText("line 0")).toBeInTheDocument();
      expect(endRow()).toBeNull();
    },
  );
});

// w4/821: every failed read reads Render's explorer's title and its kind's
// sentence, in English and in the dashboard's language.
describe("ProjectLogViewer failed read in Render's words", () => {
  it.each(LOG_READ_FAILURES)("reads $name", ({ error, en }) => {
    historyState.error = error();
    viewer(LOG_TYPE_APP);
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
        viewer(LOG_TYPE_APP);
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

// w4/830: Render's log list gives way to its error state whatever lines it
// shows (`Logs-*.js`, read 2026-12-10); the history hook reports only the
// failures that do (a failed older page or Live tail re-read reports none).
describe("ProjectLogViewer failed read over lines already shown", () => {
  const LOAD_OLDER_ZH = "加载更早的日志";
  // The lines on screen, then the read that fails under them.
  function failOverLines(error: Error, loadOlder = "Load older") {
    Object.assign(historyState, {
      lines: [
        line({
          key: "shown",
          message: "retained project row",
          resource: "srv-web",
        }),
      ],
      resources,
      hasMore: true,
    });
    const { rerender } = viewer(LOG_TYPE_APP);
    expect(screen.getByText("retained project row")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: loadOlder })).toBeInTheDocument();
    historyState.error = error;
    rerender(<Viewer logType={LOG_TYPE_APP} initial={DEFAULT_LOG_RANGE} />);
  }

  it.each(LOG_READ_FAILURES)("gives way for $name", ({ error, en }) => {
    failOverLines(error());
    expect(screen.queryByText("retained project row")).toBeNull();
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
        failOverLines(error(), LOAD_OLDER_ZH);
        expect(screen.queryByText("retained project row")).toBeNull();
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
});
