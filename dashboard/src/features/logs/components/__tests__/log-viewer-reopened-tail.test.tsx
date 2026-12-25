import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render } from "@testing-library/react";
import { FakeEventSource } from "@/test/mocks/event-source";
import type { RenderLog } from "../../lib/map";
import { DEFAULT_LOG_RANGE, LIVE_TAIL } from "../../lib/log-range";
import { EMPTY_LOG_FILTERS, LOG_PAGE_SIZE, type LogLine } from "../../types";
import { LogViewer } from "../log-viewer";

// Live tail left and picked again, with the real history and tail hooks over
// one store of request lines (w4/872). Only the transports are fakes.
const store: RenderLog[] = [];
const within = (from: number, to: number) =>
  store.filter((log) => {
    const at = Date.parse(log.timestamp ?? "");
    return at >= from && at <= to;
  });

// bex-api's logs read: the newest page of the window, newest first.
vi.mock("@apollo/client/react", async (importOriginal) => {
  const { useMemo } = await import("react");
  return {
    ...(await importOriginal<typeof import("@apollo/client/react")>()),
    useApolloClient: () => ({}),
    useQuery: (
      _query: unknown,
      {
        variables,
      }: { variables?: { startTime?: string; endTime?: string } } = {},
    ) => {
      const { startTime = "", endTime = "" } = variables ?? {};
      const data = useMemo(() => {
        const all = within(Date.parse(startTime), Date.parse(endTime));
        return {
          logs: {
            logs: all.slice(-LOG_PAGE_SIZE).reverse(),
            hasMore: all.length > LOG_PAGE_SIZE,
            nextStartTime: startTime,
            nextEndTime: all.at(-LOG_PAGE_SIZE)?.timestamp ?? startTime,
            resources: null,
          },
        };
      }, [startTime, endTime]);
      return { data, loading: false, error: undefined };
    },
  };
});
vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
vi.mock("../../hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
  useRequestLogsLocked: () => false,
}));
vi.mock("../../hooks/use-most-recent-log", () => ({
  useMostRecentLog: () => undefined,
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

const START = Date.parse("2026-12-25T10:00:00.000Z");
const MINUTE = 60_000;

/** One request a second, from START through `seconds`. */
function serve(seconds: number) {
  for (let i = store.length; i <= seconds; i++) {
    store.push({
      id: `req-${i}`,
      timestamp: new Date(START + i * 1000).toISOString(),
      message: `GET /${i}`,
      labels: [{ name: "type", value: "request" }],
    } as RenderLog);
  }
}

// bex-api's request tail: a minute back, or from the time it is given.
let tail: FakeEventSource;
function openTail(url: string) {
  tail = new FakeEventSource(url);
  return tail;
}
function streamStored() {
  const from = new URL(tail.url, "http://localhost").searchParams.get(
    "replayRequests",
  );
  const back = Date.now() - MINUTE;
  act(() => {
    tail.open();
    within(
      from === "false" ? back : Math.min(back, Date.parse(from!)),
      Date.now(),
    ).forEach((log) => tail.frame(log));
    vi.advanceTimersByTime(100);
  });
}

const viewer = (live: boolean) => (
  <LogViewer
    resource="srv-web"
    range={live ? LIVE_TAIL : DEFAULT_LOG_RANGE}
    urlFilters={{ ...EMPTY_LOG_FILTERS, type: "request" }}
    createEventSource={openTail}
  />
);

describe("LogViewer's tail reopened after more than a page of requests (w4/872)", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(START);
    store.length = 0;
    shown = [];
  });
  afterEach(() => vi.useRealTimers());

  it.each([
    ["a pause", () => undefined],
    [
      "a stream that ended on an error",
      () => tail.terminate("the log store is unavailable"),
    ],
  ])("shows each request line of the gap once after %s", (_, end) => {
    serve(5);
    vi.setSystemTime(START + 5_000);
    const { rerender } = render(viewer(true));
    streamStored();
    expect(shown).toHaveLength(6);

    act(end);
    rerender(viewer(false));
    // Five minutes: 300 lines, of which the history read holds the newest 100.
    serve(305);
    vi.setSystemTime(START + 305_000);
    rerender(viewer(true));
    streamStored();
    expect(shown).toEqual(store.map((log) => log.message));
  });
});
