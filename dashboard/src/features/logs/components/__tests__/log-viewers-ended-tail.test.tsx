import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { FakeEventSource } from "@/test/mocks/event-source";
import { DatastoreLogViewer } from "../datastore-log-viewer";
import { LogViewer } from "../log-viewer";
import { ProjectLogViewer } from "../project-log-viewer";
import { LIVE_TAIL } from "../../lib/log-range";
import type { LogLine } from "../../types";

// A live tail bex-api ended, in the three viewers over the real tail hook
// (w4/875). Only the stream, the refused subscription's answer and the history
// read are fakes.
vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
vi.mock("../../hooks/use-log-history", () => ({
  useLogHistory: () => ({
    lines: [],
    loading: false,
    error: undefined,
    storeUnavailable: false,
    hasMore: false,
    loadingOlder: false,
    loadOlder: () => undefined,
    resources: undefined,
  }),
}));
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
  useRequestLogsLocked: () => false,
}));
vi.mock("../../hooks/use-most-recent-log", () => ({
  useMostRecentLog: () => ({ status: "none" }),
}));
vi.mock("../../hooks/use-log-label-values", () => ({
  useLogLabelValues: () => [],
  useProjectLogLabelDiscovery: () => ({ values: [], status: "ready" }),
}));
vi.mock("../log-filter-bar", () => ({ LogFilterBar: () => null }));
// Every line the list was given: jsdom's rows are virtualized.
let shown: string[] = [];
vi.mock("../log-line-list", () => ({
  LogLineList: ({ lines }: { lines: LogLine[] }) => {
    shown = lines.map((line) => line.message);
    return null;
  },
}));

let streams: FakeEventSource[];
const open = (url: string) => {
  const stream = new FakeEventSource(url);
  streams.push(stream);
  return stream;
};
const last = () => streams[streams.length - 1];

const viewers: [string, () => ReactNode][] = [
  [
    "service",
    () => (
      <LogViewer
        resource="srv-web"
        range={LIVE_TAIL}
        createEventSource={open}
      />
    ),
  ],
  [
    "project",
    () => (
      <ProjectLogViewer
        scope={{
          project: "prj-shop",
          filterDocument: { filters: [], version: 1 },
        }}
        logType="app"
        range={LIVE_TAIL}
        onRangeChange={() => undefined}
        createEventSource={open}
      />
    ),
  ],
  [
    "datastore",
    () => (
      <DatastoreLogViewer
        resource="dpg-main"
        kind="databases"
        range={LIVE_TAIL}
        createEventSource={open}
      />
    ),
  ],
];

const START = Date.parse("2026-12-25T10:00:00.000Z");
const send = (message: string) =>
  act(() => {
    last().open();
    last().frame({
      id: message,
      message,
      timestamp: new Date(Date.now()).toISOString(),
      labels: [{ name: "type", value: "app" }],
    });
    vi.advanceTimersByTime(100);
  });
const wait = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

describe.each(viewers)(
  "the %s viewer's ended live tail (w4/875)",
  (_, view) => {
    const fetchMock = vi.fn();
    beforeEach(() => {
      vi.useFakeTimers();
      vi.setSystemTime(START);
      streams = [];
      shown = [];
      fetchMock.mockReset();
      vi.stubGlobal("fetch", fetchMock);
    });
    afterEach(() => {
      vi.useRealTimers();
      vi.unstubAllGlobals();
    });

    it("reopens after a passing error, keeps the lines and clears the banner", async () => {
      render(view());
      send("before");
      act(() => last().terminate("internal error"));
      expect(screen.getByText(/reconnecting/)).toBeInTheDocument();

      await wait(1000);
      expect(streams).toHaveLength(2);
      expect(
        new URL(last().url, "http://localhost").searchParams.get(
          "replayRequests",
        ),
      ).toBe(new Date(START - 60_000).toISOString());
      send("after");
      expect(shown).toEqual(["before", "after"]);
      expect(
        screen.queryByText(/Live tail (disconnected|stopped)/),
      ).not.toBeInTheDocument();
    });

    it("says why a lasting refusal stopped it, and opens no more streams", async () => {
      render(view());
      send("before");
      act(() => last().terminate("forbidden"));
      await wait(1000);
      fetchMock.mockResolvedValue(
        Response.json({ message: "forbidden" }, { status: 403 }),
      );
      act(() => last().refuse());
      await wait(10 * 60_000);

      expect(
        screen.getByText(
          "Live tail stopped: You don't have permission to view these logs.",
        ),
      ).toBeInTheDocument();
      expect(streams).toHaveLength(2);
      expect(fetchMock).toHaveBeenCalledTimes(1);
      expect(shown).toEqual(["before"]);
    });
  },
);
