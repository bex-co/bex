import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { renderHook, act } from "@testing-library/react";
import {
  useLiveLogs,
  useNewLogsWatch,
  type UseLiveLogsOptions,
  type UseNewLogsWatchOptions,
} from "../use-live-logs";
import { FakeEventSource } from "@/test/mocks/event-source";
import { fromRenderLog, type RenderLog } from "../../lib/map";

const workspace = vi.hoisted(() => ({ id: "tea-test" as string | null }));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspace.id }),
}));
// The last stream the factory handed out — the effect creates it internally.
let last: FakeEventSource | null = null;
const factory = (url: string) => {
  last = new FakeEventSource(url);
  return last;
};

const renderLog = (
  message: string,
  instance = "bv1",
  timestamp = `2026-07-05T10:36:${message.padStart(2, "0")}.000Z`,
) => ({
  message,
  timestamp,
  labels: [
    { name: "type", value: "app" },
    { name: "instance", value: instance },
  ],
});

const baseOpts = (
  over: Partial<UseLiveLogsOptions> = {},
): UseLiveLogsOptions => ({
  resource: "web",
  enabled: true,
  type: "all",
  text: "",
  instance: "",
  createEventSource: factory,
  ...over,
});

// The hook batches incoming frames and flushes them to state on a 100ms
// timer, so a test drives the clock to observe the flushed buffer.
const flush = () => {
  act(() => vi.advanceTimersByTime(100));
};

describe("useLiveLogs", () => {
  beforeEach(() => {
    last = null;
    workspace.id = "tea-test";
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("stays idle and opens no stream when disabled", () => {
    const { result } = renderHook(() =>
      useLiveLogs(baseOpts({ enabled: false })),
    );
    expect(result.current.status).toBe("idle");
    expect(last).toBeNull();
  });

  it("connects, then reports open, and appends streamed lines", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    expect(result.current.status).toBe("connecting");
    expect(last?.url).toContain("/v1/logs/subscribe?resource=web");
    expect(
      new URL(last!.url, "http://localhost").searchParams.get("ownerId"),
    ).toBe("tea-test");

    act(() => last!.open());
    expect(result.current.status).toBe("open");

    act(() => last!.frame(renderLog("01")));
    act(() => last!.frame(renderLog("02")));
    flush();
    expect(result.current.lines.map((l) => l.message)).toEqual(["01", "02"]);
  });

  it("waits for the workspace and reconnects when it changes", () => {
    workspace.id = null;
    const { rerender } = renderHook(() => useLiveLogs(baseOpts()));
    expect(last).toBeNull();

    workspace.id = "tea-a";
    rerender();
    const first = last;
    expect(first?.url).toContain("ownerId=tea-a");

    workspace.id = "tea-b";
    rerender();
    expect(first?.closed).toBe(true);
    expect(last?.url).toContain("ownerId=tea-b");
  });

  it("batches a burst of frames into one state flush", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    act(() => {
      last!.frame(renderLog("01"));
      last!.frame(renderLog("02"));
      last!.frame(renderLog("03"));
    });
    // Nothing rendered yet — the burst is buffered until the flush timer fires.
    expect(result.current.lines).toHaveLength(0);
    flush();
    expect(result.current.lines.map((l) => l.message)).toEqual([
      "01",
      "02",
      "03",
    ]);
  });

  it("dedupes identical frames within the stream", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    act(() => last!.frame(renderLog("01")));
    flush();
    act(() => last!.frame(renderLog("01"))); // exact duplicate (reconnect replay)
    flush();
    expect(result.current.lines).toHaveLength(1);
  });

  // w9/053: a transport drop makes the browser's EventSource reconnect, and
  // bex-api replays the pod log from offset 0 (the follow has no resume
  // cursor). A replayed record whose timestamp lost its nanoseconds in transit
  // is the same line — it must not append a second copy.
  it("dedupes a reconnect replay whose timestamp lost sub-millisecond precision", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    act(() =>
      last!.frame(renderLog("01", "bv1", "2026-08-20T20:51:50.123456789Z")),
    );
    flush();
    expect(result.current.lines).toHaveLength(1);

    act(() => last!.drop()); // transport drop → EventSource auto-reconnects
    act(() => last!.open());
    act(() => last!.frame(renderLog("01", "bv1", "2026-08-20T20:51:50.123Z")));
    flush();
    expect(result.current.lines).toHaveLength(1);
  });

  // w4/m217 (a872): two different identified records in one millisecond, one
  // stamped exactly on it, are two lines; the same id redelivered is one.
  it("keeps distinct identified records that share a millisecond", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    const frame = (timestamp: string) => ({
      ...renderLog("same", "bv1", timestamp),
      id: `bv1-${timestamp}-1a2b3c4d`,
    });
    act(() => last!.frame(frame("2026-10-17T09:10:19.863264187Z")));
    act(() => last!.frame(frame("2026-10-17T09:10:19.863Z")));
    act(() => last!.frame(frame("2026-10-17T09:10:19.863Z")));
    flush();
    expect(result.current.lines).toHaveLength(2);
  });

  it("ignores a malformed frame without tearing down the tail", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    act(() => last!.raw("{not json"));
    act(() => last!.frame(renderLog("01")));
    flush();
    expect(result.current.lines.map((l) => l.message)).toEqual(["01"]);
  });

  it("caps the ring buffer, dropping the oldest lines", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts({ maxLines: 3 })));
    act(() => {
      for (let i = 1; i <= 5; i++) last!.frame(renderLog(String(i)));
    });
    flush();
    expect(result.current.lines.map((l) => l.message)).toEqual(["3", "4", "5"]);
  });

  it("keeps the newest lines when a reopened stream sends the window again", () => {
    const { result } = renderHook(() =>
      useLiveLogs(baseOpts({ maxLines: 3, retryDelayMs: 5000 })),
    );
    const send = (...messages: string[]) => {
      act(() => messages.forEach((m) => last!.frame(renderLog(m))));
      flush();
      return result.current.lines.map((l) => l.message);
    };
    expect(send("1", "2", "3", "4", "5")).toEqual(["3", "4", "5"]);
    act(() => last!.terminate("internal error"));
    act(() => vi.advanceTimersByTime(5000));
    expect(send("1", "2", "3", "4", "5")).toEqual(["3", "4", "5"]);
    // The same in several batches, and the tail goes on.
    act(() => last!.terminate("internal error"));
    act(() => vi.advanceTimersByTime(5000));
    const before = result.current.lines;
    expect(send("1", "2")).toEqual(["3", "4", "5"]);
    expect(result.current.lines).toBe(before); // nothing to draw again
    expect(send("3", "4", "5", "6")).toEqual(["4", "5", "6"]);
  });

  it("takes lines older than its first until it is full", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts({ maxLines: 4 })));
    const send = (...messages: string[]) => {
      act(() => messages.forEach((m) => last!.frame(renderLog(m))));
      flush();
      return result.current.lines.map((l) => l.message);
    };
    // Another instance's lines, sent after the first one's.
    expect(send("5", "7")).toEqual(["5", "7"]);
    expect(send("4", "6")).toEqual(["4", "5", "6", "7"]);
    expect(send("3")).toEqual(["4", "5", "6", "7"]);
    // A late line that is not the oldest still finds its place.
    expect(send("9", "8")).toEqual(["6", "7", "8", "9"]);
  });

  it("drops a line without a time with the line before it", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts({ maxLines: 3 })));
    const send = (...frames: ReturnType<typeof renderLog>[]) => {
      act(() => frames.forEach((frame) => last!.frame(frame)));
      flush();
      return result.current.lines.map((l) => l.message);
    };
    const untimed = renderLog("untimed", "bv1", "");
    expect(
      send(renderLog("1"), untimed, renderLog("2"), renderLog("3")),
    ).toEqual(["untimed", "2", "3"]);
    expect(send(renderLog("1"))).toEqual(["2", "3"]);
  });

  describe("with more text than it keeps", () => {
    const MIB = 1024 * 1024;
    /** `id` is the line's second, and its text `mib` long. */
    const send = (id: string, mib: number, path = "") =>
      last!.frame({
        ...renderLog(id),
        id,
        message: "x".repeat(mib * MIB),
        labels: [{ name: "path", value: path }],
      });
    const kept = ({ lines }: { lines: { key: string }[] }) =>
      lines.map(({ key }) => key.replace("id:", ""));

    it("keeps the newest lines that fit, and always the last", () => {
      const { result } = renderHook(() => useLiveLogs(baseOpts()));
      act(() => {
        for (const id of ["1", "2", "3", "4"]) send(id, 4);
      });
      flush();
      expect(kept(result.current)).toEqual(["1", "2", "3", "4"]); // 16 MiB, the limit
      act(() => send("5", 0, "/a"));
      flush();
      expect(kept(result.current)).toEqual(["2", "3", "4", "5"]);
      act(() => send("6", 17));
      flush();
      expect(kept(result.current)).toEqual(["6"]);
      act(() => send("7", 1));
      flush();
      expect(kept(result.current)).toEqual(["7"]);
    });

    it("keeps them when a reopened stream sends the window again", () => {
      const { result } = renderHook(() =>
        useLiveLogs(baseOpts({ retryDelayMs: 5000 })),
      );
      const sendWindow = () => {
        act(() => send("1", 0));
        flush();
        act(() => {
          for (const id of ["2", "3", "4", "5"]) send(id, 5);
        });
        flush();
      };
      sendWindow();
      expect(kept(result.current)).toEqual(["3", "4", "5"]);
      act(() => last!.terminate("internal error"));
      act(() => vi.advanceTimersByTime(5000));
      // "1" fits beside them, but "2" would be missing after it.
      act(() => send("1", 0));
      flush();
      expect(kept(result.current)).toEqual(["3", "4", "5"]);
      sendWindow();
      expect(kept(result.current)).toEqual(["3", "4", "5"]);
    });
  });

  it("surfaces a transport drop as error but leaves the stream to reconnect", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    act(() => last!.drop());
    expect(result.current.status).toBe("error");
    expect(last!.closed).toBe(false); // bare drop → EventSource auto-reconnects
  });

  it("closes on a terminal error frame (server-sent reason)", () => {
    const { result } = renderHook(() => useLiveLogs(baseOpts()));
    act(() => last!.terminate("logs source not configured"));
    expect(result.current.status).toBe("error");
    expect(last!.closed).toBe(true);
  });

  it("reopens after a terminal error when retryDelayMs is set, keeping the buffer", () => {
    const { result } = renderHook(() =>
      useLiveLogs(baseOpts({ retryDelayMs: 5000 })),
    );
    act(() => last!.frame(renderLog("01")));
    flush();
    const first = last!;
    // The build-tail race: the server terminates because the pod isn't up yet.
    act(() => first.terminate("no running build is available to follow"));
    expect(first.closed).toBe(true);
    expect(result.current.status).toBe("error");

    act(() => vi.advanceTimersByTime(5000));
    expect(last).not.toBe(first); // a fresh subscription opened
    expect(result.current.lines).toHaveLength(1); // buffer survived the retry

    act(() => last!.open());
    act(() => last!.frame(renderLog("02")));
    flush();
    expect(result.current.status).toBe("open");
    expect(result.current.lines.map((l) => l.message)).toEqual(["01", "02"]);
  });

  // w4/875: the seconds from each end to the next stream.
  const secondsToReopen = () => {
    const ended = last;
    let seconds = 0;
    while (last === ended && seconds < 60) {
      act(() => vi.advanceTimersByTime(1000));
      seconds += 1;
    }
    return seconds;
  };

  it("waits longer before each reopen, and starts over once a stream lasts", () => {
    renderHook(() => useLiveLogs(baseOpts()));
    const waits = Array.from({ length: 7 }, () => {
      act(() => last!.open());
      act(() => last!.terminate("internal error"));
      return secondsToReopen();
    });
    expect(waits).toEqual([1, 2, 4, 8, 16, 30, 30]);

    act(() => last!.open());
    act(() => vi.advanceTimersByTime(30_000));
    act(() => last!.terminate("internal error"));
    expect(secondsToReopen()).toBe(1);
  });

  describe("a subscription answered with no stream", () => {
    const answer = vi.fn();
    beforeEach(() => {
      answer.mockReset();
      vi.stubGlobal("fetch", answer);
    });
    afterEach(() => vi.unstubAllGlobals());
    const refuse = () =>
      act(async () => {
        last!.refuse();
        await vi.advanceTimersByTimeAsync(0);
      });

    it.each([
      ["a 503", () => Promise.resolve(new Response("", { status: 503 }))],
      ["a 429", () => Promise.resolve(new Response("", { status: 429 }))],
      ["a stream after all", () => Promise.resolve(new Response("data"))],
      ["no answer", () => Promise.reject(new TypeError("Failed to fetch"))],
    ])("opens again after %s", async (_, reply) => {
      answer.mockImplementation(reply);
      const { result } = renderHook(() => useLiveLogs(baseOpts()));
      const first = last;
      await refuse();
      expect(result.current.refusal).toBeUndefined();
      act(() => vi.advanceTimersByTime(1000));
      expect(last).not.toBe(first);
    });

    it("stops with the server's words, until Live tail is picked again", async () => {
      answer.mockImplementation(() =>
        Promise.resolve(Response.json({ message: "why" }, { status: 400 })),
      );
      const { result, rerender } = renderHook((props) => useLiveLogs(props), {
        initialProps: baseOpts(),
      });
      const first = last!;
      await refuse();
      expect(answer).toHaveBeenCalledWith(
        first.url,
        expect.objectContaining({ credentials: "include" }),
      );
      expect(result.current.refusal).toEqual({ status: 400, message: "why" });
      act(() => vi.advanceTimersByTime(60_000));
      expect(last).toBe(first);

      rerender(baseOpts({ enabled: false }));
      rerender(baseOpts());
      expect(last).not.toBe(first);
      expect(result.current).toMatchObject({
        status: "connecting",
        refusal: undefined,
      });
    });

    it("says a refusal at once, in the grace for the source's end too", async () => {
      answer.mockResolvedValue(Response.json({}, { status: 403 }));
      const { result } = renderHook(() =>
        useLiveLogs(baseOpts({ endGraceMs: 10_000 })),
      );
      act(() => last!.open());
      await refuse();
      expect(result.current).toMatchObject({
        status: "error",
        refusal: { status: 403 },
      });
    });

    it("drops the answer when the reader has moved on", async () => {
      let settle: (response: Response) => void = () => undefined;
      answer.mockReturnValue(new Promise((resolve) => (settle = resolve)));
      const { result, rerender } = renderHook((props) => useLiveLogs(props), {
        initialProps: baseOpts(),
      });
      await refuse();
      rerender(baseOpts({ text: "error" }));
      await act(async () => settle(new Response("{}", { status: 403 })));
      expect(result.current.refusal).toBeUndefined();
    });
  });

  // w3-routine/314: a build's tail ends with its build.
  describe("a tail with a grace for its source's own end", () => {
    const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms));
    const follow = (over: Partial<UseLiveLogsOptions> = {}) => {
      const { result } = renderHook(() =>
        useLiveLogs(baseOpts({ endGraceMs: 10_000, ...over })),
      );
      return () => result.current.status;
    };
    /** One stream that opens and ends `openFor` ms later. */
    const cycle = (openFor: number) => {
      act(() => last!.open());
      wait(openFor);
      act(() => last!.drop());
    };

    it("keeps connecting until the grace is over", () => {
      const status = follow();
      cycle(500);
      expect(status()).toBe("connecting");
      wait(9_999);
      expect(status()).toBe("connecting");
      wait(1);
      expect(status()).toBe("error");
      act(() => last!.open());
      expect(status()).toBe("open");
    });

    it("has failed as soon as one does not open", () => {
      const status = follow();
      cycle(500);
      act(() => last!.drop());
      expect(status()).toBe("error");
    });

    it("has failed when the next stream does not open either", () => {
      const status = follow({ retryDelayMs: 5000 });
      act(() => last!.open());
      act(() => last!.terminate("internal error"));
      wait(5000);
      expect(status()).toBe("connecting");
      act(() => last!.drop());
      expect(status()).toBe("error");
    });

    it("has one grace while streams only open to end again", () => {
      const status = follow();
      cycle(500);
      for (let i = 0; i < 3; i++) {
        wait(2_900);
        cycle(0);
        expect(status()).toBe("connecting");
      }
      wait(2_900);
      cycle(0);
      expect(status()).toBe("error");
      wait(2_900);
      cycle(0);
      expect(status()).toBe("error");
      // One that lasts is a working tail again, and may end as one.
      cycle(10_000);
      expect(status()).toBe("connecting");
    });

    it("starts the grace over when a hidden tab is shown again", () => {
      let hidden = false;
      const spy = vi
        .spyOn(document, "hidden", "get")
        .mockImplementation(() => hidden);
      const show = (shown: boolean) =>
        act(() => {
          hidden = !shown;
          document.dispatchEvent(new Event("visibilitychange"));
        });
      try {
        const status = follow();
        cycle(500);
        wait(9_000);
        show(false);
        wait(60_000);
        cycle(0);
        expect(status()).toBe("connecting");
        show(true);
        wait(9_999);
        expect(status()).toBe("connecting");
        wait(1);
        expect(status()).toBe("error");
      } finally {
        spy.mockRestore();
      }
    });

    it("is not given to a tail that asks for none", () => {
      const status = follow({ endGraceMs: undefined });
      cycle(60_000);
      expect(status()).toBe("error");
    });
  });

  it("flushes the trailing batch into the surviving buffer on a retry", () => {
    const { result } = renderHook(() =>
      useLiveLogs(baseOpts({ retryDelayMs: 5000 })),
    );
    // A frame still pending (no flush yet) when the server terminates the tail.
    act(() => last!.frame(renderLog("01")));
    act(() => last!.terminate("no running build is available to follow"));

    act(() => vi.advanceTimersByTime(5000));
    expect(result.current.lines.map((l) => l.message)).toEqual(["01"]);
  });

  it("cancels a pending retry when the tail is disabled", () => {
    const { rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts({ retryDelayMs: 5000 }),
    });
    const first = last!;
    act(() => first.terminate("no running build is available to follow"));

    rerender(baseOpts({ retryDelayMs: 5000, enabled: false }));
    act(() => vi.advanceTimersByTime(10000));
    expect(last).toBe(first); // no new stream after the pause
  });

  it("drops a stale tail's pending batch when the filter changes", () => {
    const { result, rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts(),
    });
    // A frame still pending (no flush yet) at the moment the filter switches.
    act(() => last!.frame(renderLog("01")));

    rerender(baseOpts({ text: "error" }));
    flush();
    // The old filter's trailing batch must not resurrect in the fresh buffer.
    expect(result.current.lines).toHaveLength(0);
    expect(last!.url).toContain("text=error");
  });

  it("resets the buffer and reopens when the filter changes", () => {
    const { result, rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts(),
    });
    act(() => last!.frame(renderLog("01")));
    flush();
    expect(result.current.lines).toHaveLength(1);
    const first = last!;

    rerender(baseOpts({ text: "error" }));
    expect(first.closed).toBe(true); // old stream torn down
    expect(result.current.lines).toHaveLength(0); // buffer cleared
    expect(last!.url).toContain("text=error");
  });

  // w4/m192: a user pause closes the transport but keeps the rows the reader
  // already shows.
  it("keeps streamed lines through a pause and dedupes the resumed replay", () => {
    const { result, rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts(),
    });
    act(() => last!.open());
    act(() => {
      last!.frame(renderLog("01"));
      last!.frame(renderLog("02"));
    });
    flush();
    const first = last!;

    rerender(baseOpts({ enabled: false }));
    expect(first.closed).toBe(true);
    expect(result.current.status).toBe("idle");
    expect(result.current.lines.map((l) => l.message)).toEqual(["01", "02"]);

    rerender(baseOpts());
    expect(last).not.toBe(first);
    expect(result.current.status).toBe("connecting");
    // The resumed tail replays from the window edge: known rows stay single.
    act(() => {
      last!.frame(renderLog("01"));
      last!.frame(renderLog("02"));
      last!.frame(renderLog("03"));
    });
    flush();
    expect(result.current.lines.map((l) => l.message)).toEqual([
      "01",
      "02",
      "03",
    ]);
  });

  it("lands a batch still pending at the moment of a pause", () => {
    const { result, rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts(),
    });
    act(() => last!.frame(renderLog("01")));
    rerender(baseOpts({ enabled: false }));
    flush();
    expect(result.current.lines.map((l) => l.message)).toEqual(["01"]);
  });

  // A store-only filter disables the tail rather than narrowing it; its
  // readerKey change must clear unfiltered lines instead of retaining them as
  // if they matched the new query — including a batch still pending.
  it("clears the buffer when the reader key changes, dropping a pending batch", () => {
    const { result, rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts({ readerKey: "" }),
    });
    act(() => last!.frame(renderLog("01")));
    flush();
    act(() => last!.frame(renderLog("02")));

    rerender(baseOpts({ enabled: false, readerKey: "level=error" }));
    flush();
    expect(result.current.lines).toHaveLength(0);
  });

  it("resets dedupe across a reader round trip back to the same filters", () => {
    const { result, rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts(),
    });
    act(() => last!.frame(renderLog("01")));
    flush();

    rerender(baseOpts({ text: "boom" }));
    rerender(baseOpts());
    expect(result.current.lines).toHaveLength(0);
    // The buffer was reset, so the dedupe set reset with it: the reopened
    // stream's replay of the same frame re-appends.
    act(() => last!.frame(renderLog("01")));
    flush();
    expect(result.current.lines.map((l) => l.message)).toEqual(["01"]);
  });

  it("closes the stream on unmount", () => {
    const { unmount } = renderHook(() => useLiveLogs(baseOpts()));
    const es = last!;
    unmount();
    expect(es.closed).toBe(true);
  });

  // The subscribe URL is relative in tests (empty apiBaseUrl), so parse it
  // against a throwaway base to read its query.
  const params = (url: string) => new URL(url, "http://test").searchParams;

  // w6/m111: the tail follows the pod from the selected window's start, so the
  // first connect can't replay lines older than the range from kubelet offset 0.
  it("sends the window start as the subscribe startTime", () => {
    renderHook(() =>
      useLiveLogs(baseOpts({ startTime: "2026-08-27T01:00:00.000Z" })),
    );
    expect(params(last!.url).get("startTime")).toBe("2026-08-27T01:00:00.000Z");
  });

  // The view beside the tail reads the window's history itself (w4/868).
  it("asks for no replay of the window's request lines", () => {
    renderHook(() => useLiveLogs(baseOpts({ type: "request" })));
    expect(params(last!.url).get("replayRequests")).toBe("false");
  });

  // w4/872: a new EventSource has no Last-Event-ID, so the reopened stream
  // names where the reader's request lines stopped.
  describe("reopened for the same reader", () => {
    const START = "2026-12-25T10:00:00.000Z";
    const replayed = () => params(last!.url).get("replayRequests");
    const at = (seconds: number) =>
      new Date(Date.parse(START) + seconds * 1000).toISOString();
    const requestLine = (seconds: number) => ({
      ...renderLog(`GET /${seconds}`, "", at(seconds)),
      labels: [{ name: "type", value: "request" }],
    });

    beforeEach(() => vi.setSystemTime(START));

    it("asks again from a minute before the last request line", () => {
      const { rerender } = renderHook((props) => useLiveLogs(props), {
        initialProps: baseOpts(),
      });
      act(() => {
        last!.frame(requestLine(100));
        // Another instance's late line, and an app line, move nothing.
        last!.frame(requestLine(95));
        last!.frame(renderLog("app", "bv1", at(200)));
      });
      rerender(baseOpts({ enabled: false }));
      rerender(baseOpts());
      expect(replayed()).toBe(at(40));
    });

    it("asks again from its first opening while no request line came", () => {
      const { rerender } = renderHook((props) => useLiveLogs(props), {
        initialProps: baseOpts(),
      });
      rerender(baseOpts({ enabled: false }));
      act(() => vi.advanceTimersByTime(600_000));
      rerender(baseOpts());
      expect(replayed()).toBe(at(-60));
    });

    it("fills the gap of a stream that ended on an error, each line once", () => {
      const { result } = renderHook(() =>
        useLiveLogs(baseOpts({ type: "request", retryDelayMs: 180_000 })),
      );
      act(() => last!.frame(requestLine(1)));
      act(() => last!.terminate("the log store is unavailable"));
      act(() => vi.advanceTimersByTime(180_000));
      expect(replayed()).toBe(at(-59));
      act(() => {
        for (const seconds of [1, 60, 120, 180])
          last!.frame(requestLine(seconds));
      });
      flush();
      expect(result.current.lines.map((l) => l.message)).toEqual([
        "GET /1",
        "GET /60",
        "GET /120",
        "GET /180",
      ]);
    });

    it("starts fresh for a changed filter, and for one changed back", () => {
      const { rerender } = renderHook((props) => useLiveLogs(props), {
        initialProps: baseOpts(),
      });
      act(() => last!.frame(requestLine(1)));
      rerender(baseOpts({ text: "boom" }));
      expect(replayed()).toBe("false");
      rerender(baseOpts());
      expect(replayed()).toBe("false");
    });
  });

  it("sends an opted-in display textMode only alongside text (w4/m189)", () => {
    renderHook(() =>
      useLiveLogs(
        baseOpts({ text: "QA_A31_ANSI_red_end", textMode: "display" }),
      ),
    );
    expect(params(last!.url).get("textMode")).toBe("display");
    renderHook(() => useLiveLogs(baseOpts({ textMode: "display" })));
    expect(params(last!.url).has("textMode")).toBe(false);
    renderHook(() => useLiveLogs(baseOpts({ text: "red" })));
    expect(params(last!.url).has("textMode")).toBe(false);
  });

  it("reopens a fresh tail when only the text mode changes", () => {
    const { rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts({ text: "red" }),
    });
    const raw = last!;
    rerender(baseOpts({ text: "red", textMode: "display" }));
    expect(raw.closed).toBe(true);
    expect(last).not.toBe(raw);
    expect(params(last!.url).get("textMode")).toBe("display");
  });

  it("omits startTime entirely when no window is given (the build tail)", () => {
    renderHook(() => useLiveLogs(baseOpts()));
    expect(params(last!.url).has("startTime")).toBe(false);
  });

  // w4/m237: the structured request filters ride the subscription so the
  // store poll narrows streamed request lines exactly like history; empty
  // values are omitted, never sent as blank params.
  it("sends the structured request filters on the subscribe URL", () => {
    renderHook(() =>
      useLiveLogs(
        baseOpts({
          type: "request",
          requestFilters: {
            level: "",
            method: "GET",
            statusCode: "500",
            path: "/api",
            host: "",
          },
        }),
      ),
    );
    expect(params(last!.url).get("type")).toBe("request");
    expect(params(last!.url).get("method")).toBe("GET");
    expect(params(last!.url).get("statusCode")).toBe("500");
    expect(params(last!.url).get("path")).toBe("/api");
    expect(params(last!.url).has("level")).toBe(false);
    renderHook(() => useLiveLogs(baseOpts({ type: "request" })));
    expect(params(last!.url).has("statusCode")).toBe(false);
  });

  // The window slides forward every resolution tick — a new startTime value on
  // every render. Rebinding the stream on each would reopen the SSE connection
  // constantly, so a bare slide must leave the established tail untouched.
  it("does not reopen the stream when only the window start slides", () => {
    const { rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts({ startTime: "2026-08-27T01:00:00.000Z" }),
    });
    const first = last!;
    rerender(baseOpts({ startTime: "2026-08-27T01:00:30.000Z" }));
    expect(first.closed).toBe(false);
    expect(last).toBe(first); // no new EventSource
  });

  // A real subscription change (a filter edit) does reopen — and must pick up
  // the CURRENT window start, not the value captured at first mount.
  it("re-subscribes with the current window start on a filter change", () => {
    const { rerender } = renderHook((props) => useLiveLogs(props), {
      initialProps: baseOpts({ startTime: "2026-08-27T01:00:00.000Z" }),
    });
    rerender(baseOpts({ startTime: "2026-08-27T02:00:00.000Z", text: "boom" }));
    expect(params(last!.url).get("startTime")).toBe("2026-08-27T02:00:00.000Z");
    expect(params(last!.url).get("text")).toBe("boom");
  });
});

// Render's "New logs in Live Tail" for bex's Live switch (w3/m528): a paused
// explorer watches for one line newer than its frozen window.
describe("useNewLogsWatch", () => {
  let streams: FakeEventSource[] = [];
  const watchFactory = (url: string) => {
    const stream = new FakeEventSource(url);
    streams.push(stream);
    return stream;
  };
  const since = "2026-07-05T10:36:30.000Z";
  const opts = (
    over: Partial<UseNewLogsWatchOptions> = {},
  ): UseNewLogsWatchOptions => ({
    enabled: true,
    subscription: {
      resource: "srv-web",
      type: "app",
      text: "boom",
      textMode: undefined,
      instance: "",
      requestFilters: {
        level: "error",
        method: "",
        statusCode: "",
        path: "",
        host: "",
      },
    },
    since,
    lines: [],
    resetKey: "1h",
    createEventSource: watchFactory,
    ...over,
  });
  const shown = (timestamp: string) =>
    fromRenderLog(renderLog("shown", "bv1", timestamp) as RenderLog);
  const startOf = (stream: FakeEventSource) =>
    new URL(stream.url, "http://x").searchParams.get("startTime");
  beforeEach(() => {
    streams = [];
  });

  it("follows the tail's filters, and offers nothing before a line", () => {
    const { result } = renderHook(() => useNewLogsWatch(opts()));
    expect(streams).toHaveLength(1);
    const url = new URL(streams[0].url, "http://x");
    expect(url.searchParams.get("resource")).toBe("srv-web");
    expect(url.searchParams.get("type")).toBe("app");
    expect(url.searchParams.get("text")).toBe("boom");
    expect(url.searchParams.get("level")).toBe("error");
    expect(result.current.available).toBe(false);
  });

  // w6/338: bex-api refuses a start ahead of its clock, as Render's subscribe
  // does, and the frozen end is the browser's clock.
  it("starts its tail at the newest line on screen, or an hour before the frozen end when none is", () => {
    const { rerender } = renderHook(
      (props: Partial<UseNewLogsWatchOptions>) => useNewLogsWatch(opts(props)),
      { initialProps: {} },
    );
    expect(startOf(streams[0])).toBe("2026-07-05T09:36:30.000Z");
    rerender({
      lines: [
        shown("2026-07-05T10:36:20.000Z"),
        shown("2026-07-05T10:36:25.123456Z"),
      ],
    });
    expect(streams).toHaveLength(2);
    expect(streams[0].closed).toBe(true);
    expect(startOf(streams[1])).toBe("2026-07-05T10:36:25.123456Z");
  });

  it("still finds a new line when the browser's clock runs a minute ahead of bex-api's", () => {
    // The frozen end is the browser's clock, a minute past bex-api's.
    const apiNow = Date.parse(since) - 60_000;
    const at = (ms: number) => new Date(ms).toISOString();
    for (const lines of [[], [shown(at(apiNow - 2_000))]]) {
      streams = [];
      const { result, unmount } = renderHook(() =>
        useNewLogsWatch(opts({ lines })),
      );
      // A start bex-api's clock has passed: no 400, which an EventSource
      // would never retry.
      expect(Date.parse(startOf(streams[0]) ?? "")).toBeLessThanOrEqual(apiNow);
      // The replay, and what came before the frozen end, is not new.
      act(() => streams[0].frame(renderLog("old", "bv1", at(apiNow - 2_000))));
      act(() => streams[0].frame(renderLog("soon", "bv1", at(apiNow + 5_000))));
      expect(result.current.available).toBe(false);
      act(() => streams[0].frame(renderLog("new", "bv1", at(apiNow + 61_000))));
      expect(result.current.available).toBe(true);
      unmount();
    }
  });

  it("never offers a line already on screen, even one past the frozen end", () => {
    const after = "2026-07-05T10:36:40.000Z";
    const { result } = renderHook(() =>
      useNewLogsWatch(opts({ lines: [shown(after)] })),
    );
    act(() => streams[0].frame(renderLog("40")));
    expect(result.current.available).toBe(false);
    act(() => streams[0].frame(renderLog("41")));
    expect(result.current.available).toBe(true);
  });

  it("keeps a Dismiss when only the start moves", () => {
    const { result, rerender } = renderHook(
      (props: Partial<UseNewLogsWatchOptions>) => useNewLogsWatch(opts(props)),
      { initialProps: {} },
    );
    act(() => streams[0].frame(renderLog("45")));
    act(() => result.current.dismiss());
    rerender({ lines: [shown("2026-07-05T10:36:20.000Z")] });
    expect(result.current.available).toBe(false);
    expect(streams).toHaveLength(1);
  });

  it("offers Live Tail at the first line newer than the snapshot, and closes the watch", () => {
    const { result } = renderHook(() => useNewLogsWatch(opts()));
    // The tail replays the snapshot's last second: not new.
    act(() => streams[0].frame(renderLog("30")));
    expect(result.current.available).toBe(false);
    expect(streams[0].closed).toBe(false);
    act(() => streams[0].frame(renderLog("31")));
    expect(result.current.available).toBe(true);
    expect(streams[0].closed).toBe(true);
    expect(streams).toHaveLength(1);
  });

  it.each(["123100", "123"])(
    "detects a new line within the frozen end's millisecond (.%s)",
    (fraction) => {
      const stamp = (digits: string) => `2026-12-14T12:00:00.${digits}Z`;
      const { result, rerender } = renderHook(
        (resetKey) =>
          useNewLogsWatch(opts({ since: stamp(fraction), resetKey })),
        { initialProps: "1h" },
      );
      const send = (digits: string) =>
        act(() =>
          streams.at(-1)!.frame(renderLog("busy", "bv1", stamp(digits))),
        );
      send("122999");
      send(fraction + "000");
      expect(result.current.available).toBe(false);
      expect(streams[0].closed).toBe(false);
      send("123900");
      expect(result.current.available).toBe(true);
      expect(streams[0].closed).toBe(true);
      act(() => result.current.dismiss());
      rerender("1h");
      expect(result.current.available).toBe(false);
      expect(streams).toHaveLength(1);
      rerender("4h");
      expect(streams).toHaveLength(2);
      expect(result.current.available).toBe(false);
      send("123900");
      expect(result.current.available).toBe(true);
    },
  );

  it("hides on Dismiss until the range or a filter changes, and never watches while Live is on", () => {
    const { result, rerender } = renderHook(
      (props: Partial<UseNewLogsWatchOptions>) => useNewLogsWatch(opts(props)),
      { initialProps: {} },
    );
    act(() => streams[0].frame(renderLog("45")));
    act(() => result.current.dismiss());
    expect(result.current.available).toBe(false);
    rerender({});
    expect(result.current.available).toBe(false);
    expect(streams).toHaveLength(1);
    // A new range starts over: a fresh watch, nothing shown yet.
    rerender({ resetKey: "4h" });
    expect(streams).toHaveLength(2);
    expect(result.current.available).toBe(false);
    act(() => streams[1].frame(renderLog("50")));
    expect(result.current.available).toBe(true);
    // Live on: no watch, and nothing offered.
    rerender({ resetKey: "4h", enabled: false });
    expect(result.current.available).toBe(false);
    expect(streams).toHaveLength(2);
  });

  describe("a stream the server ended", () => {
    const fetchMock = vi.fn();
    const wait = (ms: number) =>
      act(async () => {
        await vi.advanceTimersByTimeAsync(ms);
      });
    beforeEach(() => {
      vi.useFakeTimers();
      fetchMock.mockReset();
      vi.stubGlobal("fetch", fetchMock);
    });
    afterEach(() => {
      vi.useRealTimers();
      vi.unstubAllGlobals();
    });

    it("opens again after a passing error, and still brings the offer", async () => {
      const { result } = renderHook(() => useNewLogsWatch(opts()));
      act(() => streams[0].terminate("logs unavailable"));
      expect(streams[0].closed).toBe(true);
      await wait(1000);
      expect(streams).toHaveLength(2);
      // The request lines of the gap are asked for: one may be the new line.
      const replay = (stream: FakeEventSource) =>
        new URL(stream.url, "http://x").searchParams.get("replayRequests");
      expect(replay(streams[0])).toBe("false");
      expect(replay(streams[1])).toBe(startOf(streams[1]));

      fetchMock.mockResolvedValue(new Response(null, { status: 503 }));
      act(() => streams[1].refuse());
      await wait(1999);
      expect(streams).toHaveLength(2);
      await wait(1);
      expect(streams).toHaveLength(3);
      act(() => streams[2].frame(renderLog("30")));
      expect(result.current.available).toBe(false);
      act(() => streams[2].frame(renderLog("31")));
      expect(result.current.available).toBe(true);
    });

    it("opens no more after a lasting refusal, until the range changes", async () => {
      const { result, rerender } = renderHook(
        (props: Partial<UseNewLogsWatchOptions>) =>
          useNewLogsWatch(opts(props)),
        { initialProps: {} },
      );
      fetchMock.mockResolvedValue(
        Response.json({ message: "forbidden" }, { status: 403 }),
      );
      act(() => streams[0].refuse());
      await wait(10 * 60_000);
      rerender({ lines: [shown("2026-07-05T10:36:20.000Z")] });
      expect(streams).toHaveLength(1);
      expect(fetchMock).toHaveBeenCalledTimes(1);
      expect(result.current.available).toBe(false);
      rerender({ resetKey: "4h" });
      expect(streams).toHaveLength(2);
    });

    it("keeps a Dismiss across a reopened stream", async () => {
      const { result } = renderHook(() => useNewLogsWatch(opts()));
      act(() => streams[0].terminate("logs unavailable"));
      await wait(1000);
      act(() => streams[1].frame(renderLog("31")));
      act(() => result.current.dismiss());
      await wait(10 * 60_000);
      expect(result.current.available).toBe(false);
      expect(streams).toHaveLength(2);
    });

    it("opens none after a Dismiss or an unmount while it waits", async () => {
      const { result, unmount } = renderHook(() => useNewLogsWatch(opts()));
      act(() => streams[0].terminate("logs unavailable"));
      act(() => result.current.dismiss());
      await wait(10 * 60_000);
      expect(streams).toHaveLength(1);
      unmount();

      const other = renderHook(() => useNewLogsWatch(opts()));
      act(() => streams[1].terminate("logs unavailable"));
      other.unmount();
      await wait(10 * 60_000);
      expect(streams).toHaveLength(2);
    });
  });

  it("survives a missing EventSource", () => {
    const { result } = renderHook(() =>
      useNewLogsWatch(
        opts({
          createEventSource: () => {
            throw new ReferenceError("EventSource is not defined");
          },
        }),
      ),
    );
    expect(result.current.available).toBe(false);
  });
});
