import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { fromRenderLog } from "@/features/logs/lib/map";
import { ServiceBaseProvider } from "@/features/services/lib/service-base";
import { DeployLogPanel } from "../deploy-log-panel";
import { useDownloadLogs } from "@/features/logs/hooks/use-download-logs";
import type { LogDownloadTarget } from "@/features/logs/lib/log-download";
import { serverRendered } from "@/test/hydration";
import type { UseDeployLogsResult } from "../../hooks/use-deploy-logs";
import type { LogFilters, LogLine } from "@/features/logs/types";
import { needsAnsiParse, parseAnsi } from "@/features/logs/lib/ansi";
import { setupVirtualGeometry } from "@/test/virtual-geometry";
import {
  explorerThemeClasses,
  LOG_THEME_CASES,
  LogThemeContext,
} from "@/test/log-theme";

// Options ends with Theme Settings, a router Link (w3/m528): render it as
// its anchor, with no router around the component.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));

const ownType = (line: LogLine, bucket: string) =>
  bucket === "build" ? line.type === "build" : line.type !== "build";
const logState: UseDeployLogsResult = {
  lines: [],
  inLogBucket: ownType,
  loading: false,
  error: undefined,
  buildStoreUnavailable: false,
  buildLiveStatus: "idle",
  hasMore: false,
  loadingOlder: false,
  loadOlder: () => undefined,
};

// The hook returns the rows for the submitted query, including empty pages.
let searchResult: (filters: LogFilters) => LogLine[];
const useDeployLogsMock = vi.hoisted(() => vi.fn());
vi.mock("../../hooks/use-deploy-logs", () => ({
  useDeployLogs: (...args: unknown[]) => {
    useDeployLogsMock(...args);
    return { ...logState, lines: searchResult(args[8] as LogFilters) };
  },
}));

// Where an ended log's window lies against the plan's: none unless a test
// sets one.
const retention = vi.hoisted(() => ({
  bound: undefined as { maxSpanSeconds: number } | undefined,
  asked: [] as string[],
}));
vi.mock("@/features/logs/hooks/use-log-retention", () => ({
  useLogRetentionBound: (resource: string) => {
    retention.asked.push(resource);
    return resource ? retention.bound : undefined;
  },
}));
vi.mock("@/features/observability/hooks/use-log-stream-endpoint", () => ({
  useHasLogStreamEndpoint: () => true,
}));

// The panel embeds the virtualized LogLineList (w9/m83): give jsdom the layout
// geometry the virtualizer needs, or the rendered rows never mount.
setupVirtualGeometry();

beforeEach(() => {
  useDeployLogsMock.mockClear();
  retention.bound = undefined;
  retention.asked = [];
  searchResult = () => logState.lines;
  logState.lines = [];
  logState.inLogBucket = ownType;
  logState.loading = false;
  logState.error = undefined;
  logState.buildStoreUnavailable = false;
  logState.buildLiveStatus = "idle";
  logState.hasMore = false;
  logState.loadingOlder = false;
  logState.loadOlder = () => undefined;
});

function line(message: string, type: string): LogLine {
  return {
    key: message,
    timestamp: "2026-07-14T00:01:00Z",
    instance: "",
    message,
    spans: null,
    resource: "",
    type,
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
  };
}

const PARTIAL =
  "Only part of this time range is loaded. Load older to continue.";

const pickType = async (
  user: ReturnType<typeof userEvent.setup>,
  name: string,
) => {
  await user.click(screen.getByRole("button", { name: "Log type" }));
  await user.click(screen.getByRole("menuitemradio", { name }));
};

describe("DeployLogPanel", () => {
  // w21/m324: the deploy's own page scopes its build and pre-deploy lines to
  // it; a picked range asks for the service's logs across deploys.
  it("scopes the log read to its deploy, except under a picked range", () => {
    const props = {
      resource: "web",
      deployId: "dep-1",
      startTime: "2026-07-14T00:00:00Z",
      endTime: "2026-07-14T00:05:00Z",
      hasPreDeploy: false,
      followBuild: false,
    };
    const { rerender } = render(<DeployLogPanel {...props} />);
    // The seventh argument of useDeployLogs is the deploy id.
    expect(useDeployLogsMock.mock.lastCall?.[6]).toBe("dep-1");
    rerender(<DeployLogPanel {...props} range="1h" onRangeChange={vi.fn()} />);
    expect(useDeployLogsMock.mock.lastCall?.[6]).toBeUndefined();
  });

  it("leaves full screen on Escape, but lets Escape close an open menu first", async () => {
    const user = userEvent.setup();
    logState.lines = [line("hello", "app")];
    render(
      <DeployLogPanel
        resource="web"
        deployId="dep-1"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:05:00Z"
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Maximize" }));
    expect(
      screen.getByRole("button", { name: "Exit full screen" }),
    ).toBeInTheDocument();

    // Escape inside the open options menu closes the menu only.
    await user.click(screen.getByRole("button", { name: "Log options" }));
    expect(await screen.findByRole("menu")).toBeInTheDocument();
    // A deploy's own options come first; Theme Settings ends the menu as on
    // every explorer (w3/m528).
    expect(screen.getAllByRole("menuitem").at(-1)).toHaveAttribute(
      "href",
      "/settings#appearance",
    );
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
    expect(
      screen.getByRole("button", { name: "Exit full screen" }),
    ).toBeInTheDocument();

    await user.keyboard("{Escape}");
    expect(
      screen.getByRole("button", { name: "Maximize" }),
    ).toBeInTheDocument();
  });

  // Render offers Clear logs only on a live tail (`onClearLogs`, w3/092); a
  // deploy's log, even following its build, has none.
  it("lists no Clear logs in Options, even while it follows a live build", async () => {
    const user = userEvent.setup();
    logState.lines = [line("building", "build")];
    logState.buildLiveStatus = "open";
    render(
      <DeployLogPanel
        resource="web"
        deployId="dep-1"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild
      />,
    );
    await user.click(screen.getByRole("button", { name: "Log options" }));
    expect(screen.getByRole("menuitem", { name: /Copy logs/ })).toBeVisible();
    expect(screen.queryByRole("menuitem", { name: /Clear logs/ })).toBeNull();
  });

  it("states a capped build and loads older lines on request (w4/m136)", async () => {
    logState.lines = [line("==> step 9", "build")];
    logState.hasMore = true;
    logState.loadOlder = vi.fn();
    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:05:00Z"
        hasPreDeploy={false}
        followBuild={false}
      />,
    );

    expect(screen.getByRole("status")).toHaveTextContent(PARTIAL);
    await userEvent.click(screen.getByRole("button", { name: "Load older" }));
    expect(logState.loadOlder).toHaveBeenCalledTimes(1);
  });

  it("says only part of the range is loaded, not how many lines match (w4/261)", async () => {
    logState.lines = [
      line("==> step 9", "build"),
      line("server listening", "app"),
    ];
    logState.hasMore = true;
    logState.loadOlder = vi.fn();
    const props = {
      resource: "web",
      startTime: "2026-07-14T00:00:00Z",
      endTime: "2026-07-14T00:05:00Z",
      hasPreDeploy: false,
      followBuild: false,
    };
    const view = render(<DeployLogPanel {...props} />);
    const user = userEvent.setup();

    searchResult = ({ text }) => (text === "nowhere" ? [] : logState.lines);
    await user.type(screen.getByPlaceholderText("Search logs"), "nowhere");
    await user.keyboard("{Enter}");
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent(/keep searching/),
    );
    expect(screen.queryByText("No matching logs")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Load older" }));
    expect(logState.loadOlder).toHaveBeenCalledTimes(1);

    // Only a complete search can report a miss.
    logState.hasMore = false;
    view.rerender(<DeployLogPanel {...props} />);
    expect(screen.queryByText(PARTIAL)).toBeNull();
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
  });

  it("shows no truncation notice when the deploy's logs are complete", () => {
    logState.lines = [line("==> Build queued", "build")];
    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:05:00Z"
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    expect(screen.queryByText(PARTIAL)).toBeNull();
  });

  it("renders the explanatory log-store state on a build-log 503", () => {
    logState.buildStoreUnavailable = true;

    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );

    expect(
      screen.getByText("Historical build logs are unavailable"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "This dashboard isn't connected to durable log storage. Application logs can still appear for this deploy.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("No logs to show")).not.toBeInTheDocument();
    expect(screen.getByPlaceholderText("Search logs")).toBeInTheDocument();
  });

  it("keeps a successful empty range distinct from a store outage", () => {
    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:01:00Z"
        hasPreDeploy={false}
        followBuild={false}
      />,
    );

    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText("No logs were found in the selected time range."),
    ).toBeInTheDocument();
    expect(
      screen.queryByText("Historical build logs are unavailable"),
    ).not.toBeInTheDocument();
  });

  // Render's deploy page is its log explorer on the deploy's window, so an
  // empty log says whether more can come (w3-routine/258).
  it("says an open deploy's new lines will appear, then that a finished one has none", () => {
    const props = {
      resource: "web",
      deployId: "dep-1",
      startTime: "2026-07-14T00:00:00Z",
      hasPreDeploy: false,
      followBuild: false,
    };
    const live =
      "New log entries that match your search parameters will appear here.";
    const ended = "No logs were found in the selected time range.";
    const view = render(<DeployLogPanel {...props} endTime={undefined} />);
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(screen.getByText(live)).toBeInTheDocument();
    expect(screen.queryByText("No logs in this time range")).toBeNull();
    // An open deploy cannot be past the plan's window.
    expect(new Set(retention.asked)).toEqual(new Set([""]));

    view.rerender(<DeployLogPanel {...props} endTime="2026-07-14T00:05:00Z" />);
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(screen.getByText(ended)).toBeInTheDocument();
    expect(screen.queryByText(live)).toBeNull();
  });

  it("says a deploy that ended before the plan's window is past its log retention", () => {
    retention.bound = { maxSpanSeconds: 7 * 24 * 60 * 60 };
    render(
      <DeployLogPanel
        resource="web"
        startTime="2020-07-14T00:00:00Z"
        endTime="2020-07-14T00:05:00Z"
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    expect(retention.asked).toContain("web");
    expect(
      screen.getByRole("link", { name: "log retention period." }),
    ).toBeInTheDocument();
  });

  it("renders a query failure instead of an empty state", () => {
    logState.error = new Error("logs query unavailable");

    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );

    // Render's explorer's state, as every log view reads it (w4/821).
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Something went wrong while loading your logs",
    );
    expect(
      screen.getByText("Refresh the page to try again."),
    ).toBeInTheDocument();
    expect(screen.queryByText("logs query unavailable")).toBeNull();
    expect(screen.queryByText("No logs to show")).not.toBeInTheDocument();
  });

  // w5/m125: the panel's empty states are the shared LogEmptyState. A search
  // that matches none of the deploy's lines says so; with no lines at all, a
  // search still finds "no logs", not "no match".
  it("tells a search that matched nothing from a deploy with no logs", async () => {
    logState.lines = [line("compiling", "build")];
    const view = render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    const user = userEvent.setup();
    searchResult = ({ text }) => (text === "nowhere" ? [] : logState.lines);
    await user.type(screen.getByPlaceholderText("Search logs"), "nowhere");
    await user.keyboard("{Enter}");

    expect(await screen.findByText("No matching logs")).toBeInTheDocument();
    expect(
      screen.getByText("No logs match these filters."),
    ).toBeInTheDocument();

    logState.lines = [];
    await user.clear(screen.getByPlaceholderText("Search logs"));
    await user.keyboard("{Enter}");
    view.rerender(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    expect(await screen.findByText("No logs to show")).toBeInTheDocument();
    expect(screen.queryByText("No matching logs")).not.toBeInTheDocument();
  });

  it("filters to build or application lines via Render's type selector (w1/029)", async () => {
    const line = (key: string, message: string, type: string): LogLine => ({
      key,
      timestamp: "2026-07-17T20:16:14Z",
      instance: "",
      message,
      spans: null,
      resource: "",
      type,
      level: "",
      method: "",
      statusCode: "",
      host: "",
      path: "",
    });
    logState.lines = [
      line("1", "==> Build queued", "build"),
      line("2", "running migration", "predeploy"),
      line("3", "server listening", "app"),
    ];

    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy
        followBuild={false}
      />,
    );
    const user = userEvent.setup();

    // Default: All logs — everything interleaved.
    expect(screen.getByText("==> Build queued")).toBeInTheDocument();
    expect(screen.getByText("server listening")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Log type" }));
    await user.click(screen.getByRole("menuitemradio", { name: "Build logs" }));
    expect(screen.getByText("==> Build queued")).toBeInTheDocument();
    expect(screen.queryByText("server listening")).not.toBeInTheDocument();
    expect(screen.queryByText("running migration")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Log type" }));
    await user.click(
      screen.getByRole("menuitemradio", { name: "Application logs" }),
    );
    // Application = app + pre-deploy, matching Render's two-bucket split.
    expect(screen.queryByText("==> Build queued")).not.toBeInTheDocument();
    expect(screen.getByText("server listening")).toBeInTheDocument();
    expect(screen.getByText("running migration")).toBeInTheDocument();
  });

  // Render's deploy page leaves a build line's time blank in the second
  // before's, under its Build logs type only (`Logs-*.js`, w4/m887).
  it("blanks a repeated second's time under Build logs, and under no other type", async () => {
    logState.lines = [
      {
        ...line("==> Cloning", "build"),
        timestamp: "2026-07-14T00:01:00.100Z",
      },
      {
        ...line("==> Building", "build"),
        timestamp: "2026-07-14T00:01:00.600Z",
      },
      { ...line("listening", "app"), timestamp: "2026-07-14T00:01:00.800Z" },
    ];
    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:05:00Z"
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    const blank = () =>
      [...document.querySelectorAll("time")].map((time) =>
        time.hasAttribute("data-omitted"),
      );
    expect(blank()).toEqual([false, false, false]);
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Log type" }));
    await user.click(screen.getByRole("menuitemradio", { name: "Build logs" }));
    expect(blank()).toEqual([false, true]);
  });

  // w4/m216 (a743): the panel lowercased with JavaScript, which folds a final
  // Σ to ς, so "QA_A743 οσ" lost the uppercase ΟΣ line and "QA_A743 ος" wrongly
  // gained it. It now folds like the server's log search (Go, per rune).
  it.each([
    ["QA_A743 οσ", ["QA_A743 ΟΣ", "QA_A743 οσ"]],
    ["QA_A743 ος", ["QA_A743 ος"]],
    ["qa_a743 alpha", ["QA_A743 Alpha"]],
  ])("search %s finds the lines the server would", async (term, want) => {
    const all = ["QA_A743 ΟΣ", "QA_A743 οσ", "QA_A743 ος", "QA_A743 Alpha"];
    logState.lines = all.map((message) => line(message, "app"));
    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    const user = userEvent.setup();
    searchResult = ({ text }) =>
      text === term
        ? want.map((message) => line(message, "app"))
        : logState.lines;
    await user.type(screen.getByPlaceholderText("Search logs"), term);
    await user.keyboard("{Enter}");
    await waitFor(() => {
      for (const message of all.filter((m) => !want.includes(m))) {
        expect(screen.queryByText(message)).not.toBeInTheDocument();
      }
    });
    for (const message of want) {
      expect(screen.getByText(message)).toBeInTheDocument();
    }
  });

  it("searches the displayed text, not the raw ANSI bytes", async () => {
    const esc = "\u001b";
    const line = (key: string, message: string): LogLine => ({
      key,
      timestamp: "2026-07-17T20:16:14Z",
      instance: "",
      message,
      spans: needsAnsiParse(message) ? parseAnsi(message) : null,
      resource: "",
      type: "build",
      level: "",
      method: "",
      statusCode: "",
      host: "",
      path: "",
    });
    // A colorized build line: the needle straddles the escape, so matching the
    // wire bytes would drop this row from its own search.
    logState.lines = [
      line(
        "1",
        `${esc}[2mmin-height: var(--feed-${esc}[33mreserve${esc}[39m);`,
      ),
      line("2", "unrelated line"),
    ];

    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    const user = userEvent.setup();

    searchResult = ({ text }) =>
      text === "feed-reserve" ? logState.lines.slice(0, 1) : logState.lines;
    await user.type(screen.getByPlaceholderText("Search logs"), "feed-reserve");
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(screen.queryByText("unrelated line")).not.toBeInTheDocument();
    });
    expect(screen.getByText("reserve")).toBeInTheDocument();
    expect(screen.queryByText("No logs to show")).not.toBeInTheDocument();
  });

  // Render's log API returns its `==>` lines coloured, and bex writes the same
  // bytes (w32/m576): the pane draws each with the words it showed before, the
  // marker in its colour, and finds it by those words. A rollout's lines are
  // app lines (w6/m1166).
  it("draws Render's coloured `==>` lines with their words and finds them by those words", async () => {
    const esc = "\u001b";
    const colored = (key: string, message: string): LogLine => ({
      ...line(message, "app"),
      key,
      spans: parseAnsi(message),
    });
    logState.lines = [
      colored(
        "1",
        `${esc}[0;34m${esc}[1m==> ${esc}[0m${esc}[1mDeploying...${esc}[0m`,
      ),
      colored(
        "2",
        `${esc}[32m${esc}[1m==>${esc}(B${esc}[m ${esc}[1mRunning 'node main.js'${esc}(B${esc}[m`,
      ),
      colored(
        "3",
        `${esc}[0;32m${esc}[1m==> ${esc}[0m${esc}[1mYour service is live 🎉${esc}[0m`,
      ),
    ];

    const { container } = render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    const shown = container.textContent ?? "";
    for (const words of [
      "==> Deploying...",
      "==> Running 'node main.js'",
      "==> Your service is live 🎉",
    ]) {
      expect(shown).toContain(words);
    }
    expect(shown).not.toContain(esc);
    expect(shown).not.toContain("(B");
    const markers = screen.getAllByText("==>");
    expect(markers.map((m) => m.className.includes("text-blue-700"))).toEqual([
      true,
      false,
      false,
    ]);
    expect(
      markers.slice(1).every((m) => m.className.includes("text-green-700")),
    ).toBe(true);
    expect(screen.getByText("Deploying...").className).toContain(
      "font-semibold",
    );

    const user = userEvent.setup();
    searchResult = ({ text }) =>
      text === "==> Deploying" ? logState.lines.slice(0, 1) : logState.lines;
    await user.type(
      screen.getByPlaceholderText("Search logs"),
      "==> Deploying{Enter}",
    );
    await waitFor(() => {
      expect(
        screen.queryByText("Running 'node main.js'"),
      ).not.toBeInTheDocument();
    });
    expect(screen.getByText("Deploying...")).toBeInTheDocument();
  });

  it("shows a short clickable instance and exposes its removable exact filter", async () => {
    const selectedInstance = "eden-cms-v2-6f7d8f9c4b-bv612";
    logState.lines = [
      {
        key: "selected",
        timestamp: "2026-07-17T20:16:14Z",
        instance: selectedInstance,
        message: "selected instance",
        spans: null,
        resource: "",
        type: "app",
        level: "",
        method: "",
        statusCode: "",
        host: "",
        path: "",
      },
      {
        key: "other",
        timestamp: "2026-07-17T20:16:15Z",
        instance: "eden-cms-v2-6f7d8f9c4b-r9x2p",
        message: "other instance",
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

    render(
      <DeployLogPanel
        resource="eden-cms-v2"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    const user = userEvent.setup();

    const instance = screen.getByRole("button", {
      name: `Filter logs by instance ${selectedInstance}`,
    });
    expect(instance).toHaveTextContent("[bv612]");
    expect(instance).toHaveAttribute("title", selectedInstance);

    searchResult = ({ instance }) =>
      instance === selectedInstance ? [logState.lines[0]] : logState.lines;
    await user.click(instance);
    expect(screen.getByText("selected instance")).toBeInTheDocument();
    expect(screen.queryByText("other instance")).not.toBeInTheDocument();
    // The pick is the search box's `instance:` chip, by its slug (w4/825).
    expect(
      screen.getByRole("button", { name: "instance: bv612" }),
    ).toHaveAttribute("title", `instance: ${selectedInstance}`);

    await user.click(
      screen.getByRole("button", { name: "Remove instance filter" }),
    );
    expect(screen.getByText("other instance")).toBeInTheDocument();
  });

  // Render's deploy log passes the deploy's start to each line's time card
  // (w4/716): From previous on every line but the first, then From start.
  it("puts From start on a line's time card, after From previous", async () => {
    logState.lines = [
      line("first", "build"),
      { ...line("second", "app"), timestamp: "2026-07-14T00:01:01.5Z" },
    ];
    const user = userEvent.setup();
    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:05:00Z"
        startedAt="2026-07-14T00:00:00Z"
        hasPreDeploy={false}
        followBuild={false}
      />,
    );
    const row = screen
      .getByText("second")
      .closest<HTMLElement>("[data-index]")!;
    await user.hover(row.querySelector("time")!);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip).toHaveTextContent(
      "Timestamp:1783987261500From previous:1.5sFrom start:1m 2s",
    );
  });

  it("reports a refused live build stream instead of leaving an empty pane unexplained", () => {
    logState.buildLiveStatus = "error";

    render(
      <DeployLogPanel
        resource="web"
        startTime="2026-07-14T00:00:00Z"
        endTime={undefined}
        hasPreDeploy={false}
        followBuild
      />,
    );

    expect(
      screen.getByText("Live tail disconnected — reconnecting…"),
    ).toBeInTheDocument();
  });
});

// w4/826: Render gives a deploy the log types `static ? [build] :
// isImageBacked ? [app] : [app, build]` (`log-filters-*.js`), draws no type
// dropdown for a single type, and blanks a repeated second when build is the
// only type (`Logs-*.js`).
describe("DeployLogPanel with one log type (w4/826)", () => {
  const blank = () =>
    [...document.querySelectorAll("time")].map((time) =>
      time.hasAttribute("data-omitted"),
    );
  const offered = async (user: ReturnType<typeof userEvent.setup>) => {
    await user.click(screen.getByRole("textbox", { name: "Search logs" }));
    return within(screen.getByRole("listbox", { name: "Add a filter" }))
      .getAllByRole("option")
      .map((option) => option.textContent?.split(":")[0]);
  };
  const panel = (logTypes: readonly ("app" | "build")[]) => (
    <DeployLogPanel
      resource="static"
      startTime="2026-07-14T00:00:00Z"
      endTime="2026-07-14T00:05:00Z"
      hasPreDeploy={false}
      followBuild={false}
      logTypes={logTypes}
    />
  );
  beforeEach(() => {
    logState.lines = [
      {
        ...line("==> Cloning", "build"),
        timestamp: "2026-07-14T00:01:00.100Z",
      },
      {
        ...line("==> Uploading build", "build"),
        timestamp: "2026-07-14T00:01:00.600Z",
      },
      { ...line("listening", "app"), timestamp: "2026-07-14T00:01:00.800Z" },
    ];
  });

  it("shows a static site's deploy as Build logs from the first view, with no Log type button", async () => {
    render(panel(["build"]));
    expect(
      screen.queryByRole("button", { name: "Log type" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("==> Cloning")).toBeInTheDocument();
    expect(screen.queryByText("listening")).not.toBeInTheDocument();
    // The second line's second is the first's: its time is blank.
    expect(blank()).toEqual([false, true]);
    expect(await offered(userEvent.setup())).toEqual(["level"]);
  });

  it("shows a prebuilt image's deploy as Application logs, with no Log type button", async () => {
    render(panel(["app"]));
    expect(
      screen.queryByRole("button", { name: "Log type" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("listening")).toBeInTheDocument();
    expect(screen.queryByText("==> Cloning")).not.toBeInTheDocument();
    expect(blank()).toEqual([false]);
    expect(await offered(userEvent.setup())).toEqual(["level", "instance"]);
  });

  it("says a one-type deploy with no lines of its type has none, offering nothing to clear", () => {
    logState.lines = [line("listening", "app")];
    render(panel(["build"]));
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(screen.queryByText("No matching logs")).not.toBeInTheDocument();
  });
});

// w4/825: a deploy's log searches with Render's box, as its Logs tab does.
// Render's deploy explorer names each line's instance and carries the
// deploy's types (`DeployContainer-*.js`, read 2026-12-09), so Add a filter
// offers `level:` and `instance:` under All and Application logs and
// `level:` alone under Build logs (`log-filters-*.js`).
describe("DeployLogPanel search box (w4/825)", () => {
  const search = () => screen.getByRole("textbox", { name: "Search logs" });
  const offered = () =>
    within(screen.getByRole("listbox", { name: "Add a filter" }))
      .getAllByRole("option")
      .map((option) => option.textContent?.split(":")[0]);
  const leveled = (message: string, type: string, level: string) => ({
    ...line(message, type),
    level,
  });
  const panel = () => (
    <DeployLogPanel
      resource="web"
      startTime="2026-07-14T00:00:00Z"
      endTime="2026-07-14T00:05:00Z"
      hasPreDeploy={false}
      followBuild={false}
    />
  );

  it("offers level: and instance: under All and Application logs, and level: alone under Build logs", async () => {
    const user = userEvent.setup();
    logState.lines = [line("compiling", "build"), line("listening", "app")];
    render(panel());

    await user.click(search());
    expect(offered()).toEqual(["level", "instance"]);
    expect(screen.getByRole("link", { name: "Syntax tips" })).toBeVisible();

    await pickType(user, "Application logs");
    await user.click(search());
    expect(offered()).toEqual(["level", "instance"]);

    await pickType(user, "Build logs");
    await user.click(search());
    expect(offered()).toEqual(["level"]);
  });

  it("makes level:error a chip that leaves only error lines", async () => {
    const user = userEvent.setup();
    logState.lines = [
      leveled("listening on 10000", "app", "info"),
      leveled("connection refused", "app", "error"),
      line("==> Build successful", "build"),
    ];
    render(panel());

    await user.click(search());
    searchResult = ({ level }) =>
      level === "error" ? [logState.lines[1]] : logState.lines;
    await user.keyboard("level:error{Enter}");
    expect(screen.getByRole("button", { name: "level: error" })).toBeVisible();
    expect(screen.getByText("connection refused")).toBeInTheDocument();
    expect(screen.queryByText("listening on 10000")).not.toBeInTheDocument();
    expect(screen.queryByText("==> Build successful")).not.toBeInTheDocument();

    // Its ✕ shows every line again.
    await user.click(
      screen.getByRole("button", { name: "Remove level filter" }),
    );
    expect(screen.getByText("listening on 10000")).toBeInTheDocument();
    expect(screen.getByText("==> Build successful")).toBeInTheDocument();
  });

  it("lists the levels and instances the lines carry as Common filter values", async () => {
    const user = userEvent.setup();
    logState.lines = [
      { ...leveled("one", "app", "info"), instance: "srv-web-bv612" },
      { ...leveled("two", "app", "unknown"), instance: "srv-web-r9x2p" },
    ];
    searchResult = ({ instance }) =>
      instance === "srv-web-r9x2p" ? logState.lines.slice(1) : logState.lines;
    render(panel());
    const values = () =>
      within(screen.getByRole("listbox", { name: "Common filter values" }))
        .getAllByRole("option")
        .map((option) => option.textContent);

    await user.click(search());
    await user.keyboard("level:");
    expect(values()).toEqual([
      "debug",
      "info",
      "notice",
      "warning",
      "error",
      "critical",
      "alert",
      "emergency",
      "unknown",
    ]);
    await user.keyboard("{Escape}");

    await user.keyboard("instance:");
    // An instance reads as its slug, as on a line.
    expect(values()).toEqual(["bv612", "r9x2p"]);
    await user.keyboard("{ArrowDown}{ArrowDown}{Enter}");
    expect(
      screen.getByRole("button", { name: "instance: r9x2p" }),
    ).toBeVisible();
    expect(screen.getByText("two")).toBeInTheDocument();
    expect(screen.queryByText("one")).not.toBeInTheDocument();
  });

  // w3-routine/240: the slug a line shows in brackets, typed, filters as the
  // same chip picked from Common filter values does. Each sends the id the
  // slug names, since Render's reads refuse a bare slug (w6/353).
  it.each([
    ["pasted into the box", "paste"],
    ["typed into the chip and Entered", "instance:r9x2p{Enter}"],
    [
      "picked from Common filter values",
      "instance:{ArrowDown}{ArrowDown}{Enter}",
    ],
  ])("leaves one instance's lines by its slug %s", async (_, keys) => {
    const user = userEvent.setup();
    logState.lines = [
      { ...leveled("one", "app", "info"), instance: "web-bv612" },
      { ...leveled("two", "app", "info"), instance: "web-r9x2p" },
      { ...leveled("three", "app", "info"), instance: "web-r9x2p" },
    ];
    searchResult = ({ instance }) =>
      instance === "web-r9x2p" ? logState.lines.slice(1) : logState.lines;
    render(panel());

    if (keys === "paste") {
      fireEvent.change(search(), { target: { value: "instance:r9x2p" } });
      fireEvent.keyDown(search(), { key: "Enter" });
    } else {
      await user.click(search());
      await user.keyboard(keys);
    }
    expect(
      screen.getByRole("button", { name: "instance: r9x2p" }),
    ).toBeVisible();
    expect(screen.getByText("two")).toBeInTheDocument();
    expect(screen.getByText("three")).toBeInTheDocument();
    expect(screen.queryByText("one")).not.toBeInTheDocument();
  });

  it("lifts a pasted level: out of the text on Enter, leaving the words to search", async () => {
    logState.lines = [
      leveled("worker boot failed", "app", "error"),
      leveled("worker boot ok", "app", "info"),
      leveled("database unreachable", "app", "error"),
    ];
    render(panel());
    searchResult = ({ text, level }) =>
      text === "boot" && level === "error"
        ? [logState.lines[0]]
        : logState.lines;
    fireEvent.change(search(), { target: { value: "level:error boot" } });
    fireEvent.keyDown(search(), { key: "Enter" });

    expect(search()).toHaveValue("boot");
    expect(screen.getByRole("button", { name: "level: error" })).toBeVisible();
    expect(screen.getByText("worker boot failed")).toBeInTheDocument();
    expect(screen.queryByText("worker boot ok")).not.toBeInTheDocument();
    expect(screen.queryByText("database unreachable")).not.toBeInTheDocument();
  });

  it("keeps instance: as text under Build logs, which offers no such filter", async () => {
    const user = userEvent.setup();
    logState.lines = [line("instance:abc in a build", "build")];
    render(panel());
    await pickType(user, "Build logs");
    fireEvent.change(search(), { target: { value: "instance:abc" } });
    fireEvent.keyDown(search(), { key: "Enter" });

    expect(search()).toHaveValue("instance:abc");
    expect(
      screen.queryByRole("button", { name: /^instance:/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("instance:abc in a build")).toBeInTheDocument();
  });

  // Render's search takes wildcards and regular expressions (its logging
  // docs, bex-api's filterpattern.go): the deploy's lines filter by them as
  // a Logs tab's read does.
  it.each([
    ["a wildcard", "npm*added", ["npm WARN added 12 packages"]],
    ["a regular expression", "/^Step \\d+\\/\\d+/", ["Step 2/9 : RUN"]],
    ["a literal, not a pattern", "step 2/9", ["Step 2/9 : RUN"]],
  ])("searches with %s", async (_, term, want) => {
    const all = ["npm WARN added 12 packages", "Step 2/9 : RUN", "added later"];
    logState.lines = all.map((message) => line(message, "build"));
    render(panel());
    searchResult = ({ text }) =>
      text === term
        ? want.map((message) => line(message, "build"))
        : logState.lines;
    fireEvent.change(search(), { target: { value: term } });
    fireEvent.keyDown(search(), { key: "Enter" });

    for (const message of all) {
      if (want.includes(message)) {
        expect(screen.getByText(message)).toBeInTheDocument();
      } else {
        expect(screen.queryByText(message)).not.toBeInTheDocument();
      }
    }
  });
});

// w4/m219 (a838): text typed into the server-rendered deploy log search before
// handlers attach is wiped by hydration.
it("keeps the deploy log search uneditable until hydration (w4/m219)", async () => {
  logState.lines = [line("==> step 1", "build")];
  const { hydrate, getByPlaceholderText } = serverRendered(
    <DeployLogPanel
      resource="web"
      startTime="2026-07-14T00:00:00Z"
      endTime="2026-07-14T00:05:00Z"
      hasPreDeploy={false}
      followBuild={false}
    />,
  );
  const search = () => getByPlaceholderText<HTMLInputElement>("Search logs");
  expect(search().disabled).toBe(true);
  await hydrate();
  expect(search().disabled).toBe(false);
  await userEvent.type(search(), "step");
  expect(search().value).toBe("step");
});

// Log Explorer Theme (w3/m531): a deploy's log keeps its own theme, in its
// high-contrast twin under High Contrast Mode.
describe("DeployLogPanel under Log Explorer Theme (w3/m531)", () => {
  it.each(LOG_THEME_CASES)(
    "%s with High Contrast Mode %s puts %j on its root",
    (logTheme, highContrast, classes) => {
      const { container } = render(
        <LogThemeContext logTheme={logTheme} highContrast={highContrast}>
          <DeployLogPanel
            resource="web"
            deployId="dep-1"
            startTime="2026-07-14T00:00:00Z"
            endTime="2026-07-14T00:05:00Z"
            hasPreDeploy={false}
            followBuild={false}
          />
        </LogThemeContext>,
      );
      expect(explorerThemeClasses(container)).toEqual(classes);
    },
  );
});

// Render's deploy page offers Download logs under Copy logs (w4/m885): the
// item stays open and says how the download went, and past the plan's window
// it is disabled with Render's reason.
describe("DeployLogPanel Download logs (w4/m885)", () => {
  const target: LogDownloadTarget = {
    retentionResource: "web",
    start: "2026-07-13T23:59:00.000Z",
    end: "2026-07-14T00:06:00.000Z",
    fileName: "web-deploy-abc1234-2026-07-14-0000.log",
    legs: [{ resource: "web", type: "app" }],
  };

  function renderPanel(download?: LogDownloadTarget) {
    logState.lines = [line("hello", "app")];
    return render(
      <DeployLogPanel
        resource="web"
        deployId="dep-1"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:05:00Z"
        hasPreDeploy={false}
        followBuild={false}
        download={download}
      />,
    );
  }

  it("lists Download logs right under Copy logs, and keeps the menu open on a click", async () => {
    const user = userEvent.setup();
    const download = vi.fn();
    vi.mocked(useDownloadLogs).mockReturnValue({
      state: "idle",
      expiredAfterDays: null,
      download,
    });
    renderPanel(target);
    expect(vi.mocked(useDownloadLogs).mock.lastCall?.[0]).toBe(target);
    await user.click(screen.getByRole("button", { name: "Log options" }));
    const items = screen.getAllByRole("menuitem").map((i) => i.textContent);
    const copy = items.findIndex((text) => text?.startsWith("Copy logs"));
    expect(items[copy + 1]).toBe("Download logs");
    await user.click(screen.getByRole("menuitem", { name: "Download logs" }));
    expect(download).toHaveBeenCalledOnce();
    expect(screen.getByRole("menu")).toBeInTheDocument();
  });

  it.each([
    ["downloading", "Download logs", true],
    ["downloaded", "Downloaded logs", false],
    ["empty", "No logs to download", false],
    ["failed", "Failed to download", false],
  ] as const)("reads Render's %s state as %s", async (state, title, busy) => {
    const user = userEvent.setup();
    vi.mocked(useDownloadLogs).mockReturnValue({
      state,
      expiredAfterDays: null,
      download: vi.fn(),
    });
    renderPanel(target);
    await user.click(screen.getByRole("button", { name: "Log options" }));
    const item = screen.getByRole("menuitem", { name: title });
    if (busy) expect(item).toHaveAttribute("aria-disabled", "true");
    else expect(item).not.toHaveAttribute("aria-disabled");
  });

  it("is disabled with Logs expire after N days past the plan's window", async () => {
    const user = userEvent.setup();
    const download = vi.fn();
    vi.mocked(useDownloadLogs).mockReturnValue({
      state: "idle",
      expiredAfterDays: 7,
      download,
    });
    renderPanel(target);
    await user.click(screen.getByRole("button", { name: "Log options" }));
    const item = screen.getByRole("menuitem", { name: "Download logs" });
    expect(item).toHaveAttribute("aria-disabled", "true");
    expect(item).toHaveAccessibleDescription("Logs expire after 7 days");
    await user.click(item);
    expect(download).not.toHaveBeenCalled();
  });

  it("offers no Download logs without a deploy to download", async () => {
    const user = userEvent.setup();
    renderPanel(undefined);
    await user.click(screen.getByRole("button", { name: "Log options" }));
    expect(
      screen.queryByRole("menuitem", { name: /Download logs/ }),
    ).toBeNull();
  });
});

// w35/m935: Render's CronJobDeployContainer passes
// `shouldDisplayInstanceId: false`, so cron deploy log panes show no
// `[instance]` tags and offer `level:` alone under every log type.
describe("DeployLogPanel without instance IDs (w35/m935)", () => {
  it("hides [instance] tags, offers level: alone, and keeps typed instance: as text when displayInstanceId is false", async () => {
    const user = userEvent.setup();
    logState.lines = [
      {
        ...line("cron tick", "app"),
        instance: "srv-cron-bv612",
      },
      {
        ...line("instance:bv612 in output", "app"),
        instance: "srv-cron-r9x2p",
      },
    ];
    render(
      <DeployLogPanel
        resource="cron"
        deployId="dep-1"
        startTime="2026-07-14T00:00:00Z"
        endTime="2026-07-14T00:05:00Z"
        hasPreDeploy={false}
        followBuild={false}
        displayInstanceId={false}
      />,
    );

    expect(screen.getByText("cron tick")).toBeInTheDocument();
    expect(screen.queryByText("[bv612]")).not.toBeInTheDocument();
    expect(screen.queryByText("[r9x2p]")).not.toBeInTheDocument();

    const search = screen.getByPlaceholderText("Search logs");
    await user.click(search);
    expect(screen.getByRole("option", { name: /^level:/ })).toBeInTheDocument();
    expect(
      screen.queryByRole("option", { name: /^instance:/ }),
    ).not.toBeInTheDocument();

    searchResult = ({ text }) =>
      text === "instance:bv612" ? [logState.lines[1]] : logState.lines;
    fireEvent.change(search, { target: { value: "instance:bv612" } });
    fireEvent.keyDown(search, { key: "Enter" });
    expect(search).toHaveValue("instance:bv612");
    expect(
      screen.queryByRole("button", { name: /^instance:/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("instance:bv612 in output")).toBeInTheDocument();
    expect(screen.queryByText("cron tick")).not.toBeInTheDocument();
  });
});

describe("deploy log row context", () => {
  const props = {
    resource: "srv-web",
    deployId: "dep-first",
    startTime: "2026-07-14T00:00:00Z",
    endTime: undefined,
    hasPreDeploy: false,
    followBuild: false,
  };
  const record = fromRenderLog({
    id: "abc:4",
    message: "example",
    timestamp: "2026-07-14T00:01:00.123456Z",
    labels: [{ name: "type", value: "build" }],
  });
  function panel(
    base: "/services" | "/static",
    cron = false,
    relative = false,
  ) {
    return render(
      <ServiceBaseProvider value={base}>
        <DeployLogPanel
          {...props}
          range={relative ? "1h" : undefined}
          displayInstanceId={!cron}
          logTypes={base === "/static" ? ["build"] : undefined}
        />
      </ServiceBaseProvider>,
    );
  }
  async function menu(user: ReturnType<typeof userEvent.setup>) {
    fireEvent.pointerEnter(document.querySelector("[data-index]")!);
    await user.click(screen.getByRole("button", { name: "Log line options" }));
    return screen.queryByRole("menuitem", { name: "View in context" });
  }
  it.each(["service", "static", "cron"] as const)(
    "links the %s match with only the fixed window, exact ID, center and mode",
    async (kind) => {
      const user = userEvent.setup();
      logState.lines = [record];
      const base = kind === "static" ? "/static" : "/services";
      panel(base, kind === "cron", kind === "cron");
      expect(await menu(user)).toBeNull();
      await user.keyboard("{Escape}");
      await user.click(screen.getByRole("button", { name: "Maximize" }));
      if (kind === "service") {
        await pickType(user, "Build logs");
      } else {
        await user.type(
          screen.getByRole("textbox", { name: "Search logs" }),
          kind === "cron" ? "level:info{Enter}" : "example{Enter}",
        );
      }
      const item = await menu(user);
      expect(item).toHaveAttribute("target", "_blank");
      const url = new URL(item!.getAttribute("href")!, location.origin);
      expect(url.pathname).toBe(base + "/srv-web/deploys/dep-first");
      expect(Object.fromEntries(url.searchParams)).toEqual({
        c: "abc:4",
        p: "2026-07-14T00:01:00.123Z",
        r: "2026-07-13@23:51:00~2026-07-14@00:11:00",
        m: "max",
        ...(kind === "cron" ? { scope: "service" } : {}),
      });
    },
  );
  it.each(["", record.timestamp])(
    "never puts a fallback message key in the URL and requires time (%s)",
    async (timestamp) => {
      const user = userEvent.setup();
      logState.lines = [fromRenderLog({ message: "example", timestamp })];
      panel("/services");
      await user.type(
        screen.getByRole("textbox", { name: "Search logs" }),
        "example{Enter}",
      );
      const item = await menu(user);
      if (!timestamp) expect(item).toBeNull();
      else {
        const url = new URL(item!.getAttribute("href")!, location.origin);
        expect([...url.searchParams.keys()].sort()).toEqual(["p", "r"]);
        expect(url.search).not.toContain("example");
      }
    },
  );
});
