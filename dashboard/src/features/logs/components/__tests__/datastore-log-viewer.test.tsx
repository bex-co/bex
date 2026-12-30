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
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import type { UseLogHistoryResult } from "../../hooks/use-log-history";
import { DatastoreLogViewer, SandboxLogViewer } from "../datastore-log-viewer";
import { useMostRecentLog } from "../../hooks/use-most-recent-log";
import {
  DEFAULT_RANGE_PRESET,
  rangeFromSearch,
  type RangeBound,
} from "@/features/metrics/lib/range";
import userEvent from "@testing-library/user-event";
import { serverRendered } from "@/test/hydration";
import { uncodedGraphQLError } from "@/test/mocks/apollo";
import { applyTouchLayout } from "@/test/touch-layout";
import {
  LOG_READ_FAILURE_TITLE,
  LOG_READ_FAILURES,
} from "@/test/log-read-failures";
import { EMPTY_LOG_FILTERS, type LogLine } from "../../types";
import { FakeEventSource } from "@/test/mocks/event-source";
import {
  scrollViewport,
  setupVirtualGeometry,
  VIRTUAL_VIEWPORT_HEIGHT,
} from "@/test/virtual-geometry";
import {
  explorerThemeClasses,
  LOG_THEME_CASES,
  LogThemeContext,
} from "@/test/log-theme";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { LIVE_TAIL, type LogRange } from "../../lib/log-range";
import {
  LOGS_REASON,
  billingCapabilities,
  contributorCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
// Options ends with Theme Settings, a router Link (w3/m528): render it as
// its anchor, with no router around the component.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));

const state: UseLogHistoryResult = {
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
    return state;
  },
}));
// The plan's log window (w9/m389) is its own query; the reader tests keep the
// picker unbounded, and the bound test sets one.
const retention: {
  bound: (RangeBound & { upgradePlan?: string }) | undefined;
} = { bound: undefined };
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: () => retention.bound,
}));
vi.mock("../../hooks/use-log-label-values", () => ({
  useLogLabelValues: () => ["dpg-example-1"],
}));
// The workspace's default log stream (w6/m1100): unknown unless a test sets
// it.
const logStream: { hasEndpoint: boolean | undefined } = {
  hasEndpoint: undefined,
};
vi.mock("@/features/observability/hooks/use-log-stream-endpoint", () => ({
  useHasLogStreamEndpoint: () => logStream.hasEndpoint,
}));

// The viewer embeds the virtualized LogLineList (w9/m83): give jsdom the layout
// geometry the virtualizer needs, or the rendered rows never mount.
setupVirtualGeometry();

// Picks a range in the tab's picker, as a reader does (w3/m537).
async function pickRange(
  name: string,
  user: ReturnType<typeof userEvent.setup> = userEvent.setup(),
) {
  await user.click(screen.getByRole("combobox", { name: /range/i }));
  await user.click(screen.getByRole("option", { name }));
}

function line(i: number): LogLine {
  return {
    key: `id:line-${i}`,
    timestamp: `2026-07-15T12:00:${String(i % 60).padStart(2, "0")}Z`,
    instance: "dpg-example-1",
    message: i === 0 ? "checkpoint complete" : `line ${i}`,
    spans: null,
    resource: "",
    type: "postgres",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
  };
}

beforeEach(() => {
  logStream.hasEndpoint = undefined;
  state.lines = [];
  state.loading = false;
  state.error = undefined;
  state.hasMore = false;
  state.loadingOlder = false;
  state.loadOlder = () => undefined;
  useHistorySpy.mockReset();
});

describe("DatastoreLogViewer", () => {
  // w4/832: Render's database and Key Value explorers pass
  // `shouldDisplayInstanceId: false`, so a line names no instance.
  it.each([
    ["databases", "dpg-example"],
    ["keyvalue", "red-example"],
  ] as const)(
    "renders timestamped %s lines that name no instance, as Render's",
    (kind, resource) => {
      state.lines = [line(0)];
      const { container } = render(
        <DatastoreLogViewer kind={kind} resource={resource} />,
      );

      expect(screen.getByText("checkpoint complete")).toBeInTheDocument();
      expect(screen.getByText("12:00:00 PM")).toBeInTheDocument();
      const row = container.querySelector("[data-index]")!;
      expect(row).not.toHaveTextContent("[dpg-example-1]");
      expect(row.querySelector('[title="dpg-example-1"]')).toBeNull();
    },
  );

  it("tells an empty tab from a failed read", () => {
    const { rerender } = render(
      <DatastoreLogViewer kind="databases" resource="dpg-example" />,
    );
    expect(screen.getByText("No database logs yet")).toBeInTheDocument();

    // A read that never reached bex-api shows translated copy, not the
    // browser's transport text (w5/167).
    state.error = new TypeError("Failed to fetch");
    rerender(<DatastoreLogViewer kind="databases" resource="dpg-example" />);
    expect(screen.getByText(LOG_READ_FAILURE_TITLE.en)).toBeInTheDocument();
    expect(
      screen.getByText("Refresh the page to try again."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Failed to fetch")).toBeNull();

    // The server's wording without its code decides nothing (w5/m128), but
    // it is still the reason shown.
    state.error = uncodedGraphQLError("forbidden: logs source not configured");
    rerender(<DatastoreLogViewer kind="databases" resource="dpg-example" />);
    expect(screen.getByText(LOG_READ_FAILURE_TITLE.en)).toBeInTheDocument();
    expect(
      screen.getByText("Forbidden: logs source not configured"),
    ).toBeInTheDocument();
  });

  // w4/821: a Postgres and a Key Value tab read every failure in Render's
  // explorer's words, in English and in the dashboard's language.
  describe.each([
    ["databases", "dpg-example"],
    ["keyvalue", "red-example"],
  ] as const)("a %s tab's failed read", (kind, resource) => {
    it.each(LOG_READ_FAILURES)("reads $name", ({ error, en }) => {
      state.error = error();
      render(<DatastoreLogViewer kind={kind} resource={resource} />);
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
          state.error = error();
          render(<DatastoreLogViewer kind={kind} resource={resource} />);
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

  it("uses Key Value copy for a red- resource", () => {
    render(<DatastoreLogViewer kind="keyvalue" resource="red-example" />);
    expect(screen.getByText("No log lines")).toBeInTheDocument();
  });

  it.each([
    ["databases", "dpg-example", "No database logs yet"],
    ["keyvalue", "red-example", "No log lines"],
  ] as const)(
    "titles a filtered-empty %s search as no match, not no logs (w4/195)",
    (kind, resource, unfilteredTitle) => {
      render(<DatastoreLogViewer kind={kind} resource={resource} />);
      expect(screen.getByText(unfilteredTitle)).toBeInTheDocument();

      fireEvent.change(screen.getByRole("textbox"), {
        target: { value: "PASSWORD" },
      });
      fireEvent.keyDown(screen.getByRole("textbox"), { key: "Enter" });
      expect(screen.getByText("No matching logs")).toBeInTheDocument();
      // The service viewer's copy, shared since w5/m125.
      expect(
        screen.getByText("No logs match these filters."),
      ).toBeInTheDocument();
      expect(screen.queryByText(unfilteredTitle)).toBeNull();

      // The partial-search branch wraps the same empty state (w4/m140).
      state.hasMore = true;
      fireEvent.change(screen.getByRole("textbox"), {
        target: { value: "PASSWORDS" },
      });
      fireEvent.keyDown(screen.getByRole("textbox"), { key: "Enter" });
      expect(screen.getByText("No matching logs")).toBeInTheDocument();
    },
  );

  it("sends only the datastore filters — no service-only filter (w4/m136)", () => {
    render(<DatastoreLogViewer kind="keyvalue" resource="red-example" />);
    const [resource, filters, window] = useHistorySpy.mock.calls.at(-1) as [
      string,
      typeof EMPTY_LOG_FILTERS,
      { startTime: string; endTime: string },
    ];
    expect(resource).toBe("red-example");
    // type "all" and every empty structured filter are sent as absent args.
    expect(filters).toEqual({ ...EMPTY_LOG_FILTERS, text: "", instance: "" });
    // Datastore search keeps the raw text contract (w4/m189 scoped the
    // display opt-in to the service viewer).
    expect(useHistorySpy.mock.calls.at(-1)?.[4]).toBeUndefined();
    expect(Date.parse(window.endTime) - Date.parse(window.startTime)).toBe(
      60 * 60 * 1000,
    );
  });

  it("states truncation only when the server has more (w4/m136)", () => {
    state.lines = Array.from({ length: 100 }, (_, i) => line(i));
    const { rerender } = render(
      <DatastoreLogViewer kind="databases" resource="dpg-example" />,
    );
    expect(
      screen.queryByText(/Only part of this time range is loaded/),
    ).toBeNull();

    state.hasMore = true;
    rerender(<DatastoreLogViewer kind="databases" resource="dpg-example" />);
    expect(screen.getByRole("status")).toHaveTextContent(
      /Only part of this time range is loaded/,
    );
  });

  it("loads older history when the pane reaches its top (w4/m136)", async () => {
    state.lines = Array.from({ length: 100 }, (_, i) => line(i));
    state.hasMore = true;
    state.loadOlder = vi.fn();
    const { container } = render(
      <DatastoreLogViewer kind="keyvalue" resource="red-example" />,
    );
    const viewport = container.querySelector<HTMLElement>(
      "[data-log-viewport]",
    );
    if (!viewport) throw new Error("log viewport not found");

    scrollViewport(viewport, {
      scrollTop: 0,
      scrollHeight: 2400,
      clientHeight: VIRTUAL_VIEWPORT_HEIGHT,
    });
    expect(state.loadOlder).toHaveBeenCalled();

    // TanStack Virtual's debounced scroll-end callback must run before teardown.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 175));
    });
  });
});

// w4/m219 (a850): text typed into the server-rendered datastore log search
// before handlers attach is wiped by hydration — on both callers.
it.each([
  ["databases", "dpg-example"],
  ["keyvalue", "red-example"],
] as const)(
  "keeps the %s log search uneditable until hydration (w4/m219)",
  async (kind, resource) => {
    state.lines = [line(0)];
    const { hydrate, getByRole } = serverRendered(
      <DatastoreLogViewer kind={kind} resource={resource} />,
    );
    const search = () =>
      getByRole<HTMLInputElement>("textbox", { name: "Search logs" });
    expect(search().disabled).toBe(true);
    await hydrate();
    expect(search().disabled).toBe(false);
    await userEvent.type(search(), "checkpoint");
    expect(search().value).toBe("checkpoint");
  },
);

// w5/m139: a datastore's public instance id is `<id>-<20-char opaque>`;
// shown whole it squeezed the message to nothing on a narrow screen. Render's
// Key Value line names no instance at all (w4/832), so the message keeps the
// row's width beside the time alone.
it("leaves a long datastore instance id off the line", () => {
  const instance = "red-dbbhh61jg4r11240u0l0-qblf27h3o38bsl8kh48l";
  state.lines = [{ ...line(0), instance }];
  const { container } = render(
    <DatastoreLogViewer kind="keyvalue" resource="red-example" />,
  );
  expect(screen.queryByText("[qblf2]")).toBeNull();
  expect(container.querySelector(`[title="${instance}"]`)).toBeNull();
  expect(screen.getByText("checkpoint complete").className).toContain(
    "@max-md/logs:basis-full",
  );
});

// w5/m139: both datastores' lines carry a level, and Render's /logs/subscribe
// takes a postgres or redis resource, so the tab filters by level and tails live.
describe("DatastoreLogViewer level and live tail (w5/m139)", () => {
  let streams: FakeEventSource[] = [];
  const createEventSource = (url: string) => {
    const s = new FakeEventSource(url);
    streams.push(s);
    return s;
  };
  beforeEach(() => {
    streams = [];
  });

  it("filters the history by a linked level's chip and writes a picked one to the URL", async () => {
    const onFiltersChange = vi.fn();
    const user = userEvent.setup();
    render(
      <DatastoreLogViewer
        kind="keyvalue"
        resource="red-example"
        filters={{ text: "", instance: "", level: "warning" }}
        onFiltersChange={onFiltersChange}
      />,
    );
    expect(useHistorySpy).toHaveBeenLastCalledWith(
      "red-example",
      expect.objectContaining({ level: "warning" }),
      expect.anything(),
    );
    // The link's level is the box's chip; editing it lists the levels.
    await user.click(screen.getByRole("button", { name: "level: warning" }));
    await user.clear(
      screen.getByRole("textbox", { name: "Value of the level filter" }),
    );
    const values = screen.getByRole("listbox", {
      name: "Common filter values",
    });
    // Valkey's markers name no error level, so Key Value does not offer one.
    expect(within(values).queryByRole("option", { name: "error" })).toBeNull();
    await user.click(within(values).getByRole("option", { name: "debug" }));
    expect(onFiltersChange).toHaveBeenLastCalledWith({ level: "debug" });
  });

  // Live tail is a range (w3/m537): as on Render, a custom window never
  // tails, ended or not, and nothing watches it for a new line either.
  it.each([
    ["has already ended", -60, -59],
    ["ends in the future", -5, 60],
  ])(
    "never tails a custom range that %s, and still offers Live tail and Render's log ranges",
    async (_, startMinutes, endMinutes) => {
      render(
        <DatastoreLogViewer
          kind="keyvalue"
          resource="red-example"
          filters={{ text: "", instance: "", level: "" }}
          onFiltersChange={() => undefined}
          range={{
            id: "custom",
            startTime: new Date(
              Date.now() + startMinutes * 60_000,
            ).toISOString(),
            endTime: new Date(Date.now() + endMinutes * 60_000).toISOString(),
            resolutionSeconds: 60,
          }}
          onRangeChange={() => undefined}
          createEventSource={createEventSource}
        />,
      );
      expect(screen.queryByRole("switch")).toBeNull();
      expect(streams).toHaveLength(0);
      await userEvent.click(screen.getByRole("combobox", { name: /range/i }));
      expect(screen.getByRole("option", { name: "Live tail" })).toBeEnabled();
      // Render's Logs never list Metrics' 30m and 12h (w3/100).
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
    },
  );

  it("opens no tail until Live tail is picked, then tails with the same filters", async () => {
    // History inside the selected window, as the server returns it: the merge
    // drops lines stamped before the window's start.
    state.lines = [
      { ...line(0), timestamp: new Date(Date.now() - 60_000).toISOString() },
    ];
    render(
      <DatastoreLogViewer
        kind="keyvalue"
        resource="red-example"
        filters={{ text: "", instance: "", level: "warning" }}
        onFiltersChange={() => undefined}
        createEventSource={createEventSource}
      />,
    );
    // On Last hour, the tab only watches for a new line (w3/m528): one stream
    // from its newest line, a start bex-api's clock has passed (w6/338),
    // closed when Live tail opens the tail.
    expect(streams).toHaveLength(1);
    const watch = new URL(streams[0].url, "http://x");
    expect(watch.searchParams.get("level")).toBe("warning");
    expect(watch.searchParams.get("startTime")).toBe(state.lines[0].timestamp);
    await pickRange("Live tail");
    expect(streams).toHaveLength(2);
    expect(streams[0].closed).toBe(true);
    streams.shift();
    const url = new URL(streams[0].url, "http://x");
    expect(url.pathname).toMatch(/\/v1\/logs\/subscribe$/);
    expect(url.searchParams.get("resource")).toBe("red-example");
    expect(url.searchParams.get("level")).toBe("warning");
    expect(url.searchParams.get("type")).toBeNull();
    expect(url.searchParams.get("startTime")).not.toBeNull();

    act(() => {
      streams[0].open();
      streams[0].frame({
        message: "1:M 15 Jul 2026 12:00:59.000 # WARNING low memory",
        timestamp: new Date().toISOString(),
        labels: [
          { name: "type", value: "keyvalue" },
          { name: "instance", value: "red-example-0" },
          { name: "level", value: "warning" },
        ],
      });
    });
    // Frames are flushed in batches.
    expect(
      await screen.findByText(
        "1:M 15 Jul 2026 12:00:59.000 # WARNING low memory",
      ),
    ).toBeInTheDocument();
    // History stays beside the tail.
    expect(screen.getByText("checkpoint complete")).toBeInTheDocument();
  });
});

// w9/m389: the viewer bounds its range picker by the workspace plan's log
// window the retention hook reads from bex-api.
describe("DatastoreLogViewer explorer controls (w3/m509)", () => {
  it("clears its lines on Shift+L only once Live tail is the range", async () => {
    const user = userEvent.setup();
    state.lines = [line(0)];
    render(
      <DatastoreLogViewer
        kind="databases"
        resource="dpg-example"
        createEventSource={(url) => new FakeEventSource(url)}
      />,
    );
    fireEvent.keyDown(window, { key: "L", shiftKey: true });
    expect(screen.getByText("checkpoint complete")).toBeInTheDocument();

    await pickRange("Live tail", user);
    fireEvent.keyDown(window, { key: "L", shiftKey: true });
    expect(screen.getByText("Logs cleared")).toBeInTheDocument();
    expect(screen.queryByText("checkpoint complete")).toBeNull();
  });

  it.each(["databases", "keyvalue"] as const)(
    "lists Options ▸ Clear logs in a %s tab only on Live tail, and clears as Shift+L does (w3/092)",
    async (kind) => {
      const user = userEvent.setup();
      state.lines = [line(0)];
      render(
        <DatastoreLogViewer
          kind={kind}
          resource="dpg-example"
          createEventSource={(url) => new FakeEventSource(url)}
        />,
      );
      const options = () =>
        user.click(screen.getByRole("button", { name: "Log options" }));
      await options();
      expect(screen.getByRole("menuitem", { name: /Copy logs/ })).toBeVisible();
      expect(screen.queryByRole("menuitem", { name: /Clear logs/ })).toBeNull();
      await user.keyboard("{Escape}");

      await pickRange("Live tail", user);
      await options();
      await user.click(screen.getByRole("menuitem", { name: /Clear logs/ }));
      expect(screen.getByText("Logs cleared")).toBeInTheDocument();
      expect(screen.queryByText("checkpoint complete")).toBeNull();
    },
  );

  it("maximizes on M and offers the Options menu", async () => {
    const user = userEvent.setup();
    state.lines = [line(0)];
    const { container } = render(
      <DatastoreLogViewer kind="keyvalue" resource="red-example" />,
    );
    await user.keyboard("m");
    expect(container.firstElementChild?.className).toContain("fixed inset-0");
    await user.click(screen.getByRole("button", { name: "Log options" }));
    expect(
      screen.getByRole("menuitem", { name: /Copy logs/ }),
    ).not.toHaveAttribute("aria-disabled");
  });
});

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
    render(<DatastoreLogViewer kind="databases" resource="dpg-example" />);
    await user.click(screen.getByRole("combobox", { name: /range/i }));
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

// Render's row menu in a datastore Logs tab (w3/m528): View in context while a
// search or pick narrows the tab, no SSH, and the link's marked line.
describe("DatastoreLogViewer row menu (w3/m528)", () => {
  const openMenu = async (
    user: ReturnType<typeof userEvent.setup>,
    container: HTMLElement,
  ) => {
    fireEvent.pointerEnter(container.querySelector('[data-index="0"]')!);
    await user.click(screen.getByRole("button", { name: "Log line options" }));
  };

  it("offers View in context on a narrowed tab, to the Logs page's own URL, and never SSH", async () => {
    const user = userEvent.setup();
    state.lines = [line(0)];
    const { container, rerender } = render(
      <DatastoreLogViewer kind="databases" resource="dpg-example" />,
    );
    await openMenu(user, container);
    expect(
      screen.getByRole("menuitem", { name: "Copy log line" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("menuitem", { name: "View in context" }),
    ).toBeNull();
    expect(
      screen.queryByRole("menuitem", { name: "SSH into instance" }),
    ).toBeNull();
    await user.keyboard("{Escape}");

    rerender(
      <DatastoreLogViewer
        kind="databases"
        resource="dpg-example"
        filters={{ text: "", instance: "", level: "warning" }}
        onFiltersChange={() => undefined}
      />,
    );
    await openMenu(user, container);
    const href = screen
      .getByRole("menuitem", { name: "View in context" })
      .getAttribute("href")!;
    const url = new URL(href, "https://dashboard.bex.co");
    // The Postgres database's own Logs page (w3/m641).
    expect(url.pathname).toBe("/databases/dpg-example/logs");
    expect(Object.fromEntries(url.searchParams)).toEqual({
      range: "custom",
      rangeStart: "2026-07-15T11:50:00.000Z",
      rangeEnd: "2026-07-15T12:10:00.000Z",
      contextLine: "id:line-0",
    });
  });

  it("marks the line a View in context link names", () => {
    state.lines = [line(0), line(1)];
    const { container } = render(
      <DatastoreLogViewer
        kind="keyvalue"
        resource="red-example"
        contextLine="id:line-1"
      />,
    );
    expect(container.querySelector("[data-marked]")).toHaveTextContent(
      "line 1",
    );
  });
});

// Log Explorer Theme (w3/m531): a Postgres or Key Value Logs tab keeps its
// own theme, in its high-contrast twin under High Contrast Mode.
// Live tail is a range (w3/m537).
describe("DatastoreLogViewer Live tail range (w3/m537)", () => {
  it("holds no Live switch, ready or pending, with the pending row's controls", async () => {
    const { DatastoreLogsSkeleton } =
      await import("@/common/components/route-skeletons");
    const ready = render(
      <DatastoreLogViewer kind="databases" resource="dpg-example" />,
    ).container;
    const pending = render(<DatastoreLogsSkeleton />).container;
    for (const root of [ready, pending]) {
      expect(root.querySelector('[role="switch"]')).toBeNull();
    }
    // Search, range, then Maximize and Options (w4/824), as the ready row.
    expect(
      pending.querySelector('[data-skeleton-region="log-filters"]')!.children,
    ).toHaveLength(3);
    expect(
      ready.querySelector("[data-log-search]")!.parentElement!.children,
    ).toHaveLength(3);
  });

  // The search and the range were 36 and 32px beside 44px buttons on a phone.
  it("keeps the search and the range as tall as the buttons beside them, ready and pending (w3-routine/328)", async () => {
    const { DatastoreLogsSkeleton } =
      await import("@/common/components/route-skeletons");
    applyTouchLayout();
    const ready = render(
      <DatastoreLogViewer kind="databases" resource="dpg-example" />,
    ).container;
    const search = ready.querySelector("[data-touch-box]")!;
    expect(search).toHaveClass("min-h-8");
    const range = ready.querySelector('[role="combobox"]')!;
    for (const el of [search, range]) {
      expect(getComputedStyle(el).minHeight).toBe("44px");
    }
    const pending = render(<DatastoreLogsSkeleton />).container;
    const [searchSlot, rangeSlot] = pending.querySelector(
      '[data-skeleton-region="log-filters"]',
    )!.children;
    for (const el of [searchSlot, rangeSlot]) {
      expect(el).toHaveClass("h-8", "max-lg:h-11", "pointer-coarse:h-11");
    }
  });

  it("picks Live tail from New logs in Live Tail, which tails the tab", async () => {
    const streams: FakeEventSource[] = [];
    state.lines = [
      { ...line(0), timestamp: new Date(Date.now() - 60_000).toISOString() },
    ];
    render(
      <DatastoreLogViewer
        kind="databases"
        resource="dpg-example"
        createEventSource={(url) => {
          const s = new FakeEventSource(url);
          streams.push(s);
          return s;
        }}
      />,
    );
    // The watch on Last hour: one stream, whose first newer line brings the
    // button up.
    expect(streams).toHaveLength(1);
    act(() => {
      streams[0].open();
      streams[0].frame({
        message: "a newer line",
        timestamp: new Date().toISOString(),
        labels: [{ name: "type", value: "postgres" }],
      });
    });
    await userEvent.click(
      await screen.findByRole("button", { name: "New logs in Live Tail" }),
    );
    expect(screen.getByRole("combobox", { name: /range/i })).toHaveTextContent(
      "Live tail",
    );
    // The tail opens beside the closed watch.
    expect(streams).toHaveLength(2);
    expect(streams[0].closed).toBe(true);
  });
});

describe("DatastoreLogViewer under Log Explorer Theme (w3/m531)", () => {
  it.each(
    LOG_THEME_CASES.flatMap(([logTheme, highContrast, classes]) =>
      (["databases", "keyvalue"] as const).map(
        (kind) => [kind, logTheme, highContrast, classes] as const,
      ),
    ),
  )(
    "a %s log under %s with High Contrast Mode %s puts %j on its root",
    (kind, logTheme, highContrast, classes) => {
      state.lines = [line(0)];
      const { container } = render(
        <LogThemeContext logTheme={logTheme} highContrast={highContrast}>
          <DatastoreLogViewer
            kind={kind}
            resource={kind === "databases" ? "dpg-example" : "red-example"}
          />
        </LogThemeContext>,
      );
      expect(explorerThemeClasses(container)).toEqual([...classes]);
    },
  );
});

// w9/145: Render's role table gives neither a Viewer nor a Billing member
// "View service logs"; a Contributor reads a datastore's logs.
describe("DatastoreLogViewer per role", () => {
  it.each([
    ["a Viewer", viewerCapabilities, "databases"],
    ["a Billing member", billingCapabilities, "keyvalue"],
  ] as const)(
    // The tab's default Last hour watches for new lines over a stream.
    "%s sees why, and neither the history nor a stream is read",
    (_, capabilities, kind) => {
      vi.mocked(useCapabilities).mockReturnValue(capabilities());
      const sources: string[] = [];
      render(
        <DatastoreLogViewer
          kind={kind}
          resource={kind === "databases" ? "dpg-example" : "red-example"}
          createEventSource={(url) => {
            sources.push(url);
            return new FakeEventSource(url);
          }}
        />,
      );

      expect(screen.getByText("Not available to your role")).toBeVisible();
      expect(screen.getByText(LOGS_REASON)).toBeVisible();
      expect(useHistorySpy).not.toHaveBeenCalled();
      expect(sources).toEqual([]);
    },
  );

  it("a Contributor reads the logs", () => {
    vi.mocked(useCapabilities).mockReturnValue(contributorCapabilities());
    state.lines = [line(0)];
    render(<DatastoreLogViewer kind="keyvalue" resource="red-example" />);

    expect(screen.getByText("checkpoint complete")).toBeInTheDocument();
    expect(useHistorySpy).toHaveBeenCalled();
    expect(screen.queryByText(LOGS_REASON)).not.toBeInTheDocument();
  });
});

// w3/173: DatastoreLogViewer draws StreamStatus under the 520 px log panel only
// on Live tail (`range=live` or Render's `r=live`). DatastoreLogsSkeleton must
// draw the 16 px status bar placeholder only for Live tail too, so the frame
// ends where the ready page does on both Last hour and Live tail.
describe("DatastoreLogsSkeleton stream status parity (w3/173)", () => {
  async function renderPendingAt(href: string) {
    const { DatastoreLogsSkeleton } =
      await import("@/common/components/route-skeletons");
    const root = createRootRoute();
    const logs = createRoute({
      getParentRoute: () => root,
      path: "$",
      component: DatastoreLogsSkeleton,
    });
    const router = createRouter({
      routeTree: root.addChildren([logs]),
      history: createMemoryHistory({ initialEntries: [href] }),
    });
    await router.load();
    return render(<RouterProvider router={router} />).container;
  }

  function hasPendingStatusLine(root: HTMLElement): boolean {
    const status = root.querySelector(
      '[data-skeleton-region="log-lines"] [role="status"]',
    );
    expect(status).not.toBeNull();
    return status!.children.length === 2;
  }

  it("omits the stream status line outside a router without warning", async () => {
    const { DatastoreLogsSkeleton } =
      await import("@/common/components/route-skeletons");
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      const { container } = render(<DatastoreLogsSkeleton />);
      expect(hasPendingStatusLine(container)).toBe(false);
      expect(warn).not.toHaveBeenCalled();
    } finally {
      warn.mockRestore();
    }
  });

  it.each([
    ["/databases/dpg-example/logs", false],
    ["/databases/dpg-example/logs?range=1h", false],
    ["/databases/dpg-example/logs?range=live", true],
    ["/databases/dpg-example/logs?r=live", true],
    ["/databases/dpg-example/logs?range=1h&r=live", false],
    ["/keyvalue/red-example/logs", false],
    ["/keyvalue/red-example/logs?range=live", true],
    ["/keyvalue/red-example/logs?r=live", true],
  ])("%s draws the status line iff Live tail (%s)", async (href, expected) => {
    const container = await renderPendingAt(href);
    expect(hasPendingStatusLine(container)).toBe(expected);
  });

  it("matches DatastoreLogViewer's ready StreamStatus on Last hour vs Live tail", async () => {
    state.lines = [line(0)];
    const lastHourReady = render(
      <DatastoreLogViewer kind="databases" resource="dpg-example" />,
    );
    expect(lastHourReady.queryByText(/streaming/i)).toBeNull();
    const lastHourPending = await renderPendingAt(
      "/databases/dpg-example/logs",
    );
    expect(hasPendingStatusLine(lastHourPending)).toBe(false);

    const streams: FakeEventSource[] = [];
    const liveReady = render(
      <DatastoreLogViewer
        kind="databases"
        resource="dpg-example"
        range={LIVE_TAIL}
        createEventSource={(url) => {
          const s = new FakeEventSource(url);
          streams.push(s);
          return s;
        }}
      />,
    );
    act(() => streams[0].open());
    expect(liveReady.getByText(/streaming/i)).toBeInTheDocument();
    const livePending = await renderPendingAt(
      "/databases/dpg-example/logs?range=live",
    );
    expect(hasPendingStatusLine(livePending)).toBe(true);
  });
});

// w4/m884: a Postgres's or a Key Value's Logs, on a preset range with no lines
// and nothing searched or picked, reads Render's newest-log state, and its
// Custom picker offers Open in metrics on the datastore's Metrics page.
describe("DatastoreLogViewer newest log and Open in metrics (w4/m884)", () => {
  beforeAll(() => {
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
  });
  const newestAsked = () => vi.mocked(useMostRecentLog).mock.calls.at(-1);
  const rangeBox = () => screen.getByRole("combobox", { name: /range/i });

  it("reads when a quiet Postgres last logged, and Jump shows that line's range", () => {
    vi.mocked(useMostRecentLog).mockReturnValue({
      status: "found",
      timestamp: new Date(Date.now() - 3 * 60 * 60 * 1000).toISOString(),
      retention: { days: 14, upgradePlan: "scale" },
    });
    render(<DatastoreLogViewer kind="databases" resource="dpg-example" />);
    expect(
      screen.getByText("The most recent logs were captured 3 hours ago."),
    ).toBeInTheDocument();
    const window = useHistorySpy.mock.calls.at(-1)?.[2] as { endTime: string };
    expect(newestAsked()).toEqual([
      {
        resource: "dpg-example",
        type: "all",
        retentionResource: "dpg-example",
      },
      { endTime: window.endTime, skip: false },
    ]);
    fireEvent.click(
      screen.getByRole("button", { name: "Jump to most recent logs" }),
    );
    expect(rangeBox()).toHaveTextContent("Last 4 hours");
  });

  it("says a Key Value kept no log in the plan's window", () => {
    vi.mocked(useMostRecentLog).mockReturnValue({
      status: "none",
      retention: { days: 14, upgradePlan: "scale" },
    });
    render(<DatastoreLogViewer kind="keyvalue" resource="red-example" />);
    expect(screen.getByText("No logs in the past 14 days")).toBeInTheDocument();
    expect(newestAsked()?.[0]).toMatchObject({ resource: "red-example" });
  });

  it("asks nothing for a search or a pick, or where the host names its own empty copy", () => {
    for (const filters of [
      { text: "checkpoint", instance: "", level: "" },
      { text: "", instance: "dpg-example-1", level: "" },
      { text: "", instance: "", level: "warning" },
    ]) {
      render(
        <DatastoreLogViewer
          kind="databases"
          resource="dpg-example"
          filters={filters}
        />,
      );
      expect(newestAsked()?.[1]).toMatchObject({ skip: true });
      cleanup();
    }
    render(
      <DatastoreLogViewer
        kind="databases"
        resource="dpg-example"
        emptyBody="No upgrade logs yet."
      />,
    );
    expect(newestAsked()?.[1]).toMatchObject({ skip: true });
  });

  it.each([
    ["databases", "dpg-example"],
    ["keyvalue", "red-example"],
  ] as const)(
    "offers Open in metrics on the %s Metrics page",
    async (kind, resource) => {
      const user = userEvent.setup();
      render(<DatastoreLogViewer kind={kind} resource={resource} />);
      await user.click(rangeBox());
      await user.click(screen.getByRole("option", { name: /Custom/ }));
      const link = screen.getByRole("link", { name: "Open in metrics" });
      expect(link.getAttribute("href")).toMatch(
        new RegExp(`^/${kind}/${resource}/metrics\\?range=custom&rangeStart=`),
      );
    },
  );
});

// w4/819: a Postgres's and a Key Value's Logs read Render's words for an
// empty Live tail or custom range (`Logs-*.js` `Ft`, read 2026-12-10), as
// its datastore explorers pass no copy of their own.
describe("DatastoreLogViewer Live tail and custom range empty states (w4/819)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const DAY_MS = 24 * HOUR_MS;
  const customEnding = (endMs: number): LogRange => ({
    id: "custom",
    startTime: new Date(endMs - HOUR_MS).toISOString(),
    endTime: new Date(endMs).toISOString(),
    resolutionSeconds: 30,
  });
  const stream = (url: string) => new FakeEventSource(url);
  afterEach(() => {
    retention.bound = undefined;
  });
  const KINDS = [
    ["databases", "dpg-example", "No database logs yet"],
    ["keyvalue", "red-example", "No log lines"],
  ] as const;

  it.each(KINDS)(
    "reads Render's Live tail and ended words on a %s tab",
    (kind, resource, ownTitle) => {
      render(
        <DatastoreLogViewer
          createEventSource={stream}
          kind={kind}
          resource={resource}
          range={LIVE_TAIL}
        />,
      );
      expect(screen.getByText("No logs to show")).toBeInTheDocument();
      expect(
        screen.getByText(
          "New log entries that match your search parameters will appear here.",
        ),
      ).toBeInTheDocument();
      expect(screen.queryByText(ownTitle)).toBeNull();
      cleanup();

      render(
        <DatastoreLogViewer
          createEventSource={stream}
          kind={kind}
          resource={resource}
          range={customEnding(Date.now() - HOUR_MS)}
        />,
      );
      expect(screen.getByText("No logs to show")).toBeInTheDocument();
      expect(
        screen.getByText("No logs were found in the selected time range."),
      ).toBeInTheDocument();
      cleanup();

      render(
        <DatastoreLogViewer
          createEventSource={stream}
          kind={kind}
          resource={resource}
          range={customEnding(Date.now() + HOUR_MS)}
        />,
      );
      expect(
        screen.getByText(
          "New log entries that match your search parameters will appear here.",
        ),
      ).toBeInTheDocument();
    },
  );

  it.each(KINDS)(
    "says a %s custom range before the plan's window is outside the retention period",
    (kind, resource) => {
      retention.bound = {
        maxSpanSeconds: 14 * 24 * 60 * 60,
        upgradePlan: "scale",
      };
      render(
        <DatastoreLogViewer
          createEventSource={stream}
          kind={kind}
          resource={resource}
          range={customEnding(Date.now() - 15 * DAY_MS)}
        />,
      );
      expect(screen.getByText("No logs to show")).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: "log retention period." })
          .parentElement,
      ).toHaveTextContent(
        "The time range is outside your log retention period. Consider upgrading your workspace.",
      );
      expect(
        screen.getByRole("link", { name: "upgrading your workspace" }),
      ).toHaveAttribute("href", "/billing/update-plan");
      cleanup();

      // With no default log stream, Render's suggests one too (w6/m1100).
      logStream.hasEndpoint = false;
      render(
        <DatastoreLogViewer
          createEventSource={stream}
          kind={kind}
          resource={resource}
          range={customEnding(Date.now() - 15 * DAY_MS)}
        />,
      );
      expect(
        screen.getByRole("link", { name: "log retention period." })
          .parentElement,
      ).toHaveTextContent(
        "The time range is outside your log retention period. Consider setting up a log stream or upgrading your workspace.",
      );
    },
  );

  // A sandbox's logs go to no log stream (ADR129 D2), so its tab suggests
  // none, only the plan page (w6/m1100).
  it("suggests no log stream on a sandbox's tab", () => {
    retention.bound = {
      maxSpanSeconds: 14 * 24 * 60 * 60,
      upgradePlan: "scale",
    };
    logStream.hasEndpoint = false;
    render(
      <SandboxLogViewer
        createEventSource={stream}
        group="sbg-example"
        sandbox="sbx-example"
        range={customEnding(Date.now() - 15 * DAY_MS)}
      />,
    );
    expect(
      screen.getByRole("link", { name: "log retention period." }).parentElement,
    ).toHaveTextContent(
      /^The time range is outside your log retention period\. Consider upgrading your workspace\.$/,
    );
    expect(screen.queryByRole("link", { name: "log stream" })).toBeNull();
  });

  it("keeps a search's No matching logs, and a host's own copy", () => {
    render(
      <DatastoreLogViewer
        createEventSource={stream}
        kind="databases"
        resource="dpg-example"
        range={LIVE_TAIL}
        filters={{ text: "checkpoint", instance: "", level: "" }}
      />,
    );
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
    expect(screen.queryByText("No logs to show")).toBeNull();
    cleanup();

    render(
      <DatastoreLogViewer
        createEventSource={stream}
        kind="databases"
        resource="dpg-example"
        range={customEnding(Date.now() - HOUR_MS)}
        emptyBody="No upgrade logs yet."
      />,
    );
    expect(screen.getByText("No upgrade logs yet.")).toBeInTheDocument();
    expect(screen.queryByText("No logs to show")).toBeNull();
  });
});

// w6/m1100: a datastore's tab ends a list paged back to the plan's floor
// with Render's end-of-retention line, as a service's does; a sandbox's
// suggests no log stream there either.
describe("DatastoreLogViewer end-of-retention line (w6/m1100)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const DAY_MS = 24 * HOUR_MS;
  const LAST_7_DAYS = rangeFromSearch({ range: "7d" }, DEFAULT_RANGE_PRESET);
  const stream = (url: string) => new FakeEventSource(url);
  const at = (ms: number, key: string): LogLine => ({
    ...line(1),
    key,
    timestamp: new Date(ms).toISOString(),
    message: `line ${key}`,
  });
  beforeEach(() => {
    retention.bound = {
      maxSpanSeconds: (7 * DAY_MS) / 1000,
      upgradePlan: "pro",
    };
    logStream.hasEndpoint = false;
    state.lines = [
      at(Date.now() - 7 * DAY_MS + 5 * 60 * 1000, "oldest"),
      at(Date.now() - HOUR_MS, "newest"),
    ];
  });
  afterEach(() => {
    retention.bound = undefined;
  });

  it.each([
    ["databases", "dpg-example"],
    ["keyvalue", "red-example"],
  ] as const)("ends a %s tab's list at the floor", (kind, resource) => {
    render(
      <DatastoreLogViewer
        createEventSource={stream}
        kind={kind}
        resource={resource}
        range={LAST_7_DAYS}
      />,
    );
    expect(screen.getByText(/^No more logs to show\./)).toHaveTextContent(
      "No more logs to show. Any older entries exceed your account's log retention period. Consider setting up a log stream.",
    );
  });

  it("says only the retention period on a sandbox's tab", () => {
    render(
      <SandboxLogViewer
        createEventSource={stream}
        group="sbg-example"
        sandbox="sbx-example"
        range={LAST_7_DAYS}
      />,
    );
    expect(screen.getByText(/^No more logs to show\./)).toHaveTextContent(
      /^No more logs to show\. Any older entries exceed your account's log retention period\.$/,
    );
  });
});

// w6/302: a searched Postgres's or Key Value's tab with no older page ends
// with Render's "All N matching logs loaded", as a service's does.
describe("DatastoreLogViewer all matching logs loaded (w6/302)", () => {
  const HOUR_MS = 60 * 60 * 1000;
  const LAST_7_DAYS = rangeFromSearch({ range: "7d" }, DEFAULT_RANGE_PRESET);
  const loaded = (...ages: number[]) => {
    state.lines = ages.map((age, i) => ({
      ...line(i),
      timestamp: new Date(Date.now() - age).toISOString(),
    }));
  };
  const tab = (kind: "databases" | "keyvalue", resource: string, text = "") =>
    render(
      <DatastoreLogViewer
        createEventSource={(url) => new FakeEventSource(url)}
        kind={kind}
        resource={resource}
        range={LAST_7_DAYS}
        filters={{ text, instance: "", level: "" }}
      />,
    );
  const endRow = () => screen.queryByText(/matching logs loaded$/);
  const kinds = [
    ["databases", "dpg-example"],
    ["keyvalue", "red-example"],
  ] as const;

  it.each(kinds)(
    "says all 2 matching logs are loaded on a searched %s tab",
    (kind, resource) => {
      loaded(2 * HOUR_MS, HOUR_MS);
      tab(kind, resource, "line");
      expect(endRow()).toHaveTextContent(/^All 2 matching logs loaded$/);
    },
  );

  it("leaves the count out for a single line", () => {
    loaded(HOUR_MS);
    tab("databases", "dpg-example", "line");
    expect(endRow()).toHaveTextContent(/^All matching logs loaded$/);
  });

  it.each(kinds)(
    "shows none on a %s tab while older pages remain, or with no search",
    (kind, resource) => {
      loaded(2 * HOUR_MS, HOUR_MS);
      state.hasMore = true;
      tab(kind, resource, "line");
      expect(screen.getByRole("button", { name: "Load older" })).toBeVisible();
      expect(endRow()).toBeNull();
      cleanup();

      state.hasMore = false;
      tab(kind, resource);
      expect(screen.getByText("line 1")).toBeInTheDocument();
      expect(endRow()).toBeNull();
    },
  );
});

// w4/824: a Postgres's, a Key Value's and a sandbox's Logs search with
// Render's box, whose Add a filter offers `level:` alone: Render's datastore
// and sandbox explorers pass `shouldDisplayInstanceId: false` and one `app`
// log type (`index-*.js`, `log-filters-*.js`, read 2026-12-10).
describe("DatastoreLogViewer search box (w4/824)", () => {
  const search = () => screen.getByRole("textbox", { name: "Search logs" });
  const addFilter = () =>
    screen.queryByRole("listbox", { name: "Add a filter" });
  const lastRead = () =>
    useHistorySpy.mock.calls.at(-1)?.[1] as typeof EMPTY_LOG_FILTERS;

  it.each([
    ["databases", "dpg-example"],
    ["keyvalue", "red-example"],
  ] as const)(
    "a %s tab offers level: alone, and no Level or Instance select",
    async (kind, resource) => {
      const user = userEvent.setup();
      render(<DatastoreLogViewer kind={kind} resource={resource} />);
      expect(screen.getAllByRole("combobox")).toHaveLength(1);
      await user.click(search());
      expect(
        within(addFilter()!)
          .getAllByRole("option")
          .map((option) => option.textContent?.split(":")[0]),
      ).toEqual(["level"]);
      expect(screen.getByRole("link", { name: "Syntax tips" })).toBeVisible();
    },
  );

  it("makes level:error a chip that narrows the read", async () => {
    const user = userEvent.setup();
    render(<DatastoreLogViewer kind="databases" resource="dpg-example" />);
    await user.click(search());
    await user.keyboard("level:error{Enter}");
    expect(screen.getByRole("button", { name: "level: error" })).toBeVisible();
    expect(lastRead()).toMatchObject({ level: "error", text: "" });
    // Its ✕ widens the read again.
    await user.click(
      screen.getByRole("button", { name: "Remove level filter" }),
    );
    expect(lastRead()).toMatchObject({ level: "" });
  });

  it("lifts a pasted level: out of the text on Enter, in one URL write", async () => {
    const onFiltersChange = vi.fn();
    render(
      <DatastoreLogViewer
        kind="keyvalue"
        resource="red-example"
        filters={{ text: "", instance: "", level: "" }}
        onFiltersChange={onFiltersChange}
      />,
    );
    // A service-only operator stays text: the datastore read refuses it.
    fireEvent.change(search(), {
      target: { value: "level:warning BGSAVE status_code:500" },
    });
    await act(() => new Promise((resolve) => setTimeout(resolve, 350)));
    expect(onFiltersChange).not.toHaveBeenCalled();
    expect(lastRead()).toMatchObject({ text: "", level: "" });
    fireEvent.keyDown(search(), { key: "Enter" });
    expect(lastRead()).toMatchObject({
      text: "BGSAVE status_code:500",
      level: "warning",
    });
    expect(search()).toHaveValue("BGSAVE status_code:500");
    expect(onFiltersChange).toHaveBeenCalledTimes(1);
    expect(onFiltersChange).toHaveBeenCalledWith({
      text: "BGSAVE status_code:500",
      level: "warning",
    });
  });

  it("shows a linked instance as its chip, narrowing the read until it is removed", async () => {
    const onFiltersChange = vi.fn();
    const user = userEvent.setup();
    render(
      <DatastoreLogViewer
        kind="databases"
        resource="dpg-example"
        filters={{ text: "", instance: "dpg-example-1", level: "" }}
        onFiltersChange={onFiltersChange}
      />,
    );
    expect(lastRead()).toMatchObject({ instance: "dpg-example-1" });
    expect(
      screen.getByRole("button", { name: "instance: dpg-example-1" }),
    ).toBeVisible();
    // Add a filter still offers level: alone.
    await user.click(search());
    expect(within(addFilter()!).getAllByRole("option")).toHaveLength(1);
    await user.click(
      screen.getByRole("button", { name: "Remove instance filter" }),
    );
    expect(onFiltersChange).toHaveBeenLastCalledWith({ instance: "" });
  });
});
