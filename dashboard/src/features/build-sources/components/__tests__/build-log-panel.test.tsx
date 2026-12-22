import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { BuildLogPanel } from "../build-log-panel";
import type { UseBuildLogsResult } from "../../hooks/use-build-logs";
import type { LogFilters, LogLine } from "@/features/logs/types";
import { setupVirtualGeometry } from "@/test/virtual-geometry";

const logState: UseBuildLogsResult = {
  lines: [],
  loading: false,
  error: undefined,
  buildStoreUnavailable: false,
  buildLiveStatus: "idle",
  hasMore: false,
  loadingOlder: false,
  loadOlder: () => undefined,
};
let searchResult: (filters: LogFilters) => LogLine[];
vi.mock("../../hooks/use-build-logs", () => ({
  useBuildLogs: ({ filters }: { filters: LogFilters }) => ({
    ...logState,
    lines: searchResult(filters),
  }),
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

// The virtualized LogLineList mounts no rows without jsdom layout geometry.
setupVirtualGeometry();

beforeEach(() => {
  logState.lines = [];
  searchResult = () => logState.lines;
});

// A build line carries Render's `level: info` since w4/833.
function line(message: string, level = "info"): LogLine {
  return {
    key: message,
    timestamp: "2026-11-24T02:00:05Z",
    instance: "",
    message,
    spans: null,
    resource: "bds-git-1",
    type: "build",
    level,
    method: "",
    statusCode: "",
    host: "",
    path: "",
  };
}

const panel = () => (
  <BuildLogPanel
    buildSourceId="bds-git-1"
    buildId="bld-1"
    startTime="2026-11-24T02:00:00Z"
    endTime="2026-11-24T02:01:30Z"
    followBuild={false}
  />
);
const search = () => screen.getByRole("textbox", { name: "Search logs" });
const submit = (value: string) => {
  fireEvent.change(search(), { target: { value } });
  fireEvent.keyDown(search(), { key: "Enter" });
};
const expectShown = (all: string[], want: string[]) => {
  for (const message of all) {
    if (want.includes(message)) {
      expect(screen.getByText(message)).toBeInTheDocument();
    } else {
      expect(screen.queryByText(message)).not.toBeInTheDocument();
    }
  }
};

// Render's Build Source build drawer is the log explorer with the one
// `build` type and `shouldDisplayInstanceId: false` (`ArtifactDrawer-*.js`),
// so its box offers `level:` alone (`log-filters-*.js`).
describe("BuildLogPanel search box (w4/834)", () => {
  it("offers level: alone in Add a filter, with Syntax tips", async () => {
    const user = userEvent.setup();
    logState.lines = [line("==> Cloning from https://github.com/acme/api")];
    render(panel());

    await user.click(search());
    const offered = within(
      screen.getByRole("listbox", { name: "Add a filter" }),
    )
      .getAllByRole("option")
      .map((option) => option.textContent?.split(":")[0]);
    expect(offered).toEqual(["level"]);
    expect(screen.getByRole("link", { name: "Syntax tips" })).toBeVisible();
  });

  it.each([
    ["a wildcard", "npm*added", ["npm WARN added 12 packages"]],
    ["a regular expression", "/^Step \\d+\\/\\d+/", ["Step 2/9 : RUN"]],
    ["a literal, not a pattern", "step 2/9", ["Step 2/9 : RUN"]],
  ])("keeps only the lines %s matches", async (_, term, want) => {
    const all = ["npm WARN added 12 packages", "Step 2/9 : RUN", "added later"];
    logState.lines = all.map((message) => line(message));
    render(panel());
    searchResult = ({ text }) =>
      text === term ? want.map((message) => line(message)) : logState.lines;
    submit(term);

    expectShown(all, want);
  });

  it("makes level: a chip that filters the build's lines by their level", async () => {
    const user = userEvent.setup();
    const all = ["go build ./...", "build failed: exit status 1"];
    logState.lines = [line(all[0]), line(all[1], "error")];
    render(panel());

    await user.click(search());
    searchResult = ({ level }) =>
      level === "error" ? [logState.lines[1]] : logState.lines;
    await user.keyboard("level:error{Enter}");
    expect(screen.getByRole("button", { name: "level: error" })).toBeVisible();
    expectShown(all, [all[1]]);

    await user.click(
      screen.getByRole("button", { name: "Remove level filter" }),
    );
    expectShown(all, all);
  });

  it("lists Render's levels as Common filter values once a line names one", async () => {
    const user = userEvent.setup();
    logState.lines = [line("go build ./...")];
    render(panel());

    await user.click(search());
    await user.keyboard("level:");
    const values = within(
      screen.getByRole("listbox", { name: "Common filter values" }),
    )
      .getAllByRole("option")
      .map((option) => option.textContent);
    expect(values).toEqual([
      "debug",
      "info",
      "notice",
      "warning",
      "error",
      "critical",
      "alert",
      "emergency",
    ]);
  });

  it("lifts a pasted level: out of the text, and keeps instance:, which it does not offer, as text", async () => {
    const all = ["boot ok", "boot failed", "instance:abc in a build"];
    logState.lines = [line(all[0]), line(all[1], "error"), line(all[2])];
    render(panel());

    searchResult = ({ level, text }) =>
      level === "error" && text === "boot"
        ? [logState.lines[1]]
        : logState.lines;
    submit("level:error boot");
    expect(search()).toHaveValue("boot");
    expect(screen.getByRole("button", { name: "level: error" })).toBeVisible();
    expectShown(all, [all[1]]);

    fireEvent.click(
      screen.getByRole("button", { name: "Remove level filter" }),
    );
    searchResult = ({ text }) =>
      text === "instance:abc" ? [logState.lines[2]] : logState.lines;
    submit("instance:abc");
    expect(search()).toHaveValue("instance:abc");
    expect(
      screen.queryByRole("button", { name: /^instance:/ }),
    ).not.toBeInTheDocument();
    expectShown(all, [all[2]]);
  });

  it("tells a search that matched nothing from a build with no logs", async () => {
    logState.lines = [line("go build ./...")];
    const view = render(panel());
    searchResult = ({ text }) => (text === "nowhere" ? [] : logState.lines);
    submit("nowhere");
    expect(screen.getByText("No matching logs")).toBeInTheDocument();

    logState.lines = [];
    submit("");
    view.rerender(panel());
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText("No logs were found in the selected time range."),
    ).toBeInTheDocument();
    expect(screen.queryByText("No matching logs")).not.toBeInTheDocument();
  });

  // The build drawer is Render's explorer on the build's window
  // (w3-routine/258).
  it("says an open build's new lines will appear", () => {
    render(
      <BuildLogPanel
        buildSourceId="bds-git-1"
        buildId="bld-1"
        startTime="2026-11-24T02:00:00Z"
        endTime={undefined}
        followBuild
      />,
    );
    expect(screen.getByText("No logs to show")).toBeInTheDocument();
    expect(
      screen.getByText(
        "New log entries that match your search parameters will appear here.",
      ),
    ).toBeInTheDocument();
  });
});
