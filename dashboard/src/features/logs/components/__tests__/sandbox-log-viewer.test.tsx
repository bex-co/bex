import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import type { UseLogHistoryResult } from "../../hooks/use-log-history";
import { SandboxLogViewer } from "../datastore-log-viewer";
import { useMostRecentLog } from "../../hooks/use-most-recent-log";
import userEvent from "@testing-library/user-event";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  LOG_READ_FAILURE_TITLE,
  LOG_READ_FAILURES,
} from "@/test/log-read-failures";
import type { LogLine } from "../../types";
import { FakeEventSource } from "@/test/mocks/event-source";
import { setupVirtualGeometry } from "@/test/virtual-geometry";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { LIVE_TAIL } from "../../lib/log-range";
import {
  LOGS_REASON,
  contributorCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
// A sandbox's Logs tab (w1/m757): the explorer over the sandbox's group
// narrowed to the sandbox, Render's `resource=<sbg-…>&sandbox=<sbx-…>`.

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
// The plan's log window: unbounded, unless a test sets one (w4/819).
const retention: {
  bound: { maxSpanSeconds: number; upgradePlan?: string } | undefined;
} = { bound: undefined };
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: () => retention.bound,
}));
const labelValues = vi.fn((..._args: unknown[]) => [] as string[]);
vi.mock("../../hooks/use-log-label-values", () => ({
  useLogLabelValues: (...args: unknown[]) => labelValues(...args),
}));

setupVirtualGeometry();

const GROUP = "sbg-dc44tha9086ovmjtv6c0";
const SANDBOX = "sbx-0000000000000000000a";

function line(i: number): LogLine {
  return {
    key: `line-${i}`,
    timestamp: `2026-12-03T12:00:${String(i).padStart(2, "0")}Z`,
    instance: "",
    message: `step ${i}: built ${i * 3} of 120 modules`,
    spans: null,
    resource: GROUP,
    type: "sandbox",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
  };
}

beforeEach(() => {
  state.lines = [];
  state.loading = false;
  state.error = undefined;
  useHistorySpy.mockReset();
  retention.bound = undefined;
  labelValues.mockClear();
  vi.mocked(useCapabilities).mockReturnValue(contributorCapabilities());
});

describe("SandboxLogViewer", () => {
  it("reads the group's lines for the sandbox alone, with no instance to pick", async () => {
    state.lines = [line(1), line(2)];
    render(
      <SandboxLogViewer
        group={GROUP}
        sandbox={SANDBOX}
        filters={{ text: "", instance: "", level: "" }}
      />,
    );
    expect(screen.getByText("step 1: built 3 of 120 modules")).toBeVisible();
    expect(useHistorySpy).toHaveBeenLastCalledWith(
      GROUP,
      expect.objectContaining({ instance: "" }),
      expect.anything(),
      undefined,
      undefined,
      undefined,
      SANDBOX,
    );
    // The range alone, and Render's search box offering level: alone
    // (w4/824): a sandbox line has no instance to discover.
    expect(screen.getAllByRole("combobox")).toHaveLength(1);
    await userEvent.click(screen.getByRole("textbox", { name: "Search logs" }));
    expect(
      within(screen.getByRole("listbox", { name: "Add a filter" }))
        .getAllByRole("option")
        .map((option) => option.textContent?.split(":")[0]),
    ).toEqual(["level"]);
    expect(labelValues).toHaveBeenCalledWith(GROUP, "instance", {
      skip: true,
    });
  });

  it("says Render's words when the range holds nothing, on a past range and on Live tail", () => {
    const { rerender } = render(
      <SandboxLogViewer group={GROUP} sandbox={SANDBOX} />,
    );
    expect(screen.getByText("No logs to show")).toBeVisible();
    expect(
      screen.getByText("No logs were found in the selected time range."),
    ).toBeVisible();

    rerender(
      <SandboxLogViewer
        group={GROUP}
        sandbox={SANDBOX}
        range={LIVE_TAIL}
        createEventSource={(url) => new FakeEventSource(url)}
      />,
    );
    expect(
      screen.getByText(
        "New log entries that match your search parameters will appear here.",
      ),
    ).toBeVisible();
  });

  // w4/819: Render's sandbox explorer is its shared one, so a custom range
  // reads by where it ends, as every explorer's does.
  it("reads a custom range still running as Live tail, and one before the plan's window as outside the retention period", () => {
    const HOUR_MS = 60 * 60 * 1000;
    const { rerender } = render(
      <SandboxLogViewer
        group={GROUP}
        sandbox={SANDBOX}
        range={{
          id: "custom",
          startTime: new Date(Date.now() - HOUR_MS).toISOString(),
          endTime: new Date(Date.now() + HOUR_MS).toISOString(),
          resolutionSeconds: 30,
        }}
      />,
    );
    expect(
      screen.getByText(
        "New log entries that match your search parameters will appear here.",
      ),
    ).toBeVisible();

    retention.bound = { maxSpanSeconds: 7 * 24 * 60 * 60, upgradePlan: "pro" };
    rerender(
      <SandboxLogViewer
        group={GROUP}
        sandbox={SANDBOX}
        range={{
          id: "custom",
          startTime: new Date(Date.now() - 9 * 24 * HOUR_MS).toISOString(),
          endTime: new Date(Date.now() - 8 * 24 * HOUR_MS).toISOString(),
          resolutionSeconds: 30,
        }}
      />,
    );
    expect(
      screen.getByRole("link", { name: "log retention period." }).parentElement,
    ).toHaveTextContent(
      "The time range is outside your log retention period. Consider upgrading your workspace.",
    );
  });

  // w4/821: the drawer's tab is the same explorer, so it reads every
  // failure as every other tab does, in English and in Chinese.
  it.each(LOG_READ_FAILURES)(
    "reads $name in Render's words",
    ({ error, en }) => {
      state.error = error();
      render(<SandboxLogViewer group={GROUP} sandbox={SANDBOX} />);
      expect(screen.getByRole("alert")).toHaveTextContent(
        LOG_READ_FAILURE_TITLE.en,
      );
      expect(screen.getByText(en)).toBeVisible();
    },
  );

  it.each(LOG_READ_FAILURES)(
    "reads $name in Chinese",
    async ({ error, zh }) => {
      const i18n = (await import("@/i18n/init")).default;
      await i18n.changeLanguage("zh");
      try {
        state.error = error();
        render(<SandboxLogViewer group={GROUP} sandbox={SANDBOX} />);
        expect(screen.getByRole("alert")).toHaveTextContent(
          LOG_READ_FAILURE_TITLE.zh,
        );
        expect(screen.getByText(zh)).toBeVisible();
      } finally {
        await i18n.changeLanguage("en");
      }
    },
  );

  it("names a failed read in Render's words, and a refused one", () => {
    state.error = new Error("boom");
    const { rerender } = render(
      <SandboxLogViewer group={GROUP} sandbox={SANDBOX} />,
    );
    expect(
      screen.getByText("Something went wrong while loading your logs"),
    ).toBeVisible();

    state.error = codedGraphQLError("FORBIDDEN");
    rerender(<SandboxLogViewer group={GROUP} sandbox={SANDBOX} />);
    expect(
      screen.getByText("You don't have permission to view these logs."),
    ).toBeVisible();
  });

  it("holds the panel at the lines' height while they load", () => {
    state.loading = true;
    render(<SandboxLogViewer group={GROUP} sandbox={SANDBOX} />);
    expect(screen.getByRole("status", { name: "Loading logs…" })).toBeVisible();
  });

  it("tails the sandbox on Live tail", () => {
    const streams: string[] = [];
    render(
      <SandboxLogViewer
        group={GROUP}
        sandbox={SANDBOX}
        range={LIVE_TAIL}
        createEventSource={(url) => {
          streams.push(url);
          return new FakeEventSource(url);
        }}
      />,
    );
    act(() => undefined);
    expect(streams).toHaveLength(1);
    const params = new URL(streams[0], "http://x").searchParams;
    expect([params.get("resource"), params.get("sandbox")]).toEqual([
      GROUP,
      SANDBOX,
    ]);
  });

  it("shows a Viewer the role's reason and reads nothing, as a service's logs do", () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    const streams: string[] = [];
    render(
      <SandboxLogViewer
        group={GROUP}
        sandbox={SANDBOX}
        range={LIVE_TAIL}
        createEventSource={(url) => {
          streams.push(url);
          return new FakeEventSource(url);
        }}
      />,
    );
    expect(screen.getByText(LOGS_REASON)).toBeVisible();
    expect(useHistorySpy).not.toHaveBeenCalled();
    expect(streams).toEqual([]);
  });
});

// w4/m884: a sandbox's tab keeps its drawer's own empty words, so it asks
// for no newest line, and a sandbox has no Metrics page to open.
describe("SandboxLogViewer without the newest-log state (w4/m884)", () => {
  it("asks no newest line and offers no Open in metrics", async () => {
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
    render(<SandboxLogViewer group={GROUP} sandbox={SANDBOX} />);
    expect(vi.mocked(useMostRecentLog).mock.calls.at(-1)?.[1]).toMatchObject({
      skip: true,
    });
    const user = userEvent.setup();
    await user.click(screen.getAllByRole("combobox")[0]);
    await user.click(screen.getByRole("option", { name: /Custom/ }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Open in metrics" })).toBeNull();
  });
});
