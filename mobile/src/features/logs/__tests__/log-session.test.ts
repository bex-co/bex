import { LogSession } from "../log-session";
import {
  LogApiError,
  type LogFilters,
  type LogHistoryPage,
  type LogLine,
  type LogTailCallbacks,
  type LogTransport,
} from "../types";

const boundary = "2026-08-02T10:00:00.000Z";
const historyLine: LogLine = {
  id: "same",
  message: "history",
  timestamp: boundary,
  labels: [],
};

class FakeTransport implements LogTransport {
  historyFilters?: LogFilters;
  /** Answers for the next reads, before `page`. */
  pages: LogHistoryPage[] = [];
  histories = 0;
  subscriptions: LogFilters[] = [];
  callbacks?: LogTailCallbacks;
  closed = 0;
  page: LogHistoryPage = {
    hasMore: false,
    nextStartTime: boundary,
    nextEndTime: boundary,
    logs: [historyLine],
  };

  async history(filters: LogFilters): Promise<LogHistoryPage> {
    this.historyFilters = filters;
    this.histories += 1;
    return this.pages.shift() ?? this.page;
  }

  async subscribe(
    filters: LogFilters,
    callbacks: LogTailCallbacks,
  ): Promise<{ close: () => void }> {
    this.subscriptions.push(filters);
    this.callbacks = callbacks;
    return { close: () => (this.closed += 1) };
  }
}

describe("LogSession", () => {
  it("starts the tail before the end of history and shows a repeated line once", async () => {
    const transport = new FakeTransport();
    const subject = new LogSession(transport, 5, () => new Date(boundary));
    await subject.start({ resource: "srv-1", types: ["app"] });

    expect(transport.historyFilters?.endTime).toBe(boundary);
    expect(transport.historyFilters?.limit).toBe(100);
    expect(transport.subscriptions[0].startTime).toBe(
      "2026-08-02T09:59:30.000Z",
    );
    transport.callbacks?.onLine(historyLine);
    transport.callbacks?.onLine({
      ...historyLine,
      id: "live",
      message: "live",
      timestamp: "2026-08-02T10:00:01.000Z",
    });
    expect(subject.snapshot().lines.map(({ id }) => id)).toEqual([
      "same",
      "live",
    ]);
  });

  it("shows a backward history page oldest first, under the live tail (w8/m116)", async () => {
    const transport = new FakeTransport();
    const line = (id: string, second: number): LogLine => ({
      id,
      message: id,
      timestamp: `2026-08-02T09:59:5${second}.000Z`,
      labels: [],
    });
    // Backward (the default) lists the most recent line first.
    transport.page = {
      ...transport.page,
      logs: [line("c", 3), line("b", 2), line("a", 1)],
    };
    const subject = new LogSession(transport, 5, () => new Date(boundary));
    await subject.start({ resource: "srv-1", types: ["app"] });
    transport.callbacks?.onLine({
      ...historyLine,
      id: "live",
      message: "live",
    });
    expect(subject.snapshot().lines.map(({ id }) => id)).toEqual([
      "a",
      "b",
      "c",
      "live",
    ]);

    transport.page = { ...transport.page, logs: [line("a", 1), line("b", 2)] };
    await subject.start({
      resource: "srv-1",
      types: ["app"],
      direction: "forward",
    });
    expect(subject.snapshot().lines.map(({ id }) => id)).toEqual(["a", "b"]);
  });

  it("keeps a store-only filter as explicit history-only state", async () => {
    const transport = new FakeTransport();
    const subject = new LogSession(transport, 5, () => new Date(boundary));
    await subject.start({ resource: "srv-1", statusCode: ["5xx"] });
    expect(subject.snapshot().phase).toBe("history_only");
    expect(subject.snapshot().tailBlockedByStoreOnlyFilters).toBe(true);
    expect(transport.subscriptions.length).toBe(0);
  });

  it("reconnects from before the newest retained line through an injectable scheduler", async () => {
    const transport = new FakeTransport();
    let reconnect: (() => void) | undefined;
    let delay = 0;
    const subject = new LogSession(
      transport,
      5,
      () => new Date(boundary),
      (callback, delayMs) => {
        reconnect = callback;
        delay = delayMs;
        return () => {
          reconnect = undefined;
        };
      },
    );
    await subject.start({ resource: "srv-1", types: ["app"] });
    transport.callbacks?.onLine({
      ...historyLine,
      id: "new",
      timestamp: "2026-08-02T10:00:02.000Z",
    });
    transport.callbacks?.onError(new LogApiError("network", "disconnected"));
    expect(subject.snapshot().phase).toBe("reconnecting");
    expect(delay).toBe(1000);
    reconnect?.();
    await Promise.resolve();
    expect(transport.subscriptions.length).toBe(2);
    expect(transport.subscriptions[1].startTime).toBe(
      "2026-08-02T09:59:32.000Z",
    );
  });

  it("cancels a pending reconnect when the screen leaves", async () => {
    const transport = new FakeTransport();
    let reconnect: (() => void) | undefined;
    const subject = new LogSession(
      transport,
      5,
      () => new Date(boundary),
      (callback) => {
        reconnect = callback;
        return () => {
          reconnect = undefined;
        };
      },
    );
    await subject.start({ resource: "srv-1" });
    transport.callbacks?.onClose();
    subject.stop();
    expect(reconnect).toBe(undefined);
    expect(subject.snapshot().phase).toBe("idle");
  });

  const numbered = (second: number): LogLine => ({
    id: `line-${second}`,
    message: `line ${second}`,
    timestamp: new Date(
      Date.parse(boundary) + (second - 60) * 1_000,
    ).toISOString(),
    labels: [],
  });
  const newestFirst = (from: number, to: number): LogLine[] =>
    Array.from({ length: from - to + 1 }, (_, index) => numbered(from - index));
  const shown = (subject: LogSession) =>
    subject.snapshot().lines.map(({ id }) => Number(id.split("-")[1]));
  const pageOf = (logs: LogLine[], hasMore = false): LogHistoryPage => ({
    hasMore,
    nextStartTime: "next-start",
    nextEndTime: "next-end",
    logs,
  });

  it("shows a line that reached the store after the history read", async () => {
    const transport = new FakeTransport();
    // Line 59 was written before the read and is not in it.
    transport.page = pageOf([numbered(58), numbered(57)]);
    const subject = new LogSession(transport, 5, () => new Date(boundary));
    await subject.start({ resource: "srv-1" });
    for (const second of [57, 58, 60, 59, 60])
      transport.callbacks?.onLine(numbered(second));
    expect(shown(subject)).toEqual([57, 58, 59, 60]);
  });

  it("tails from the newest history line when it is older than the overlap", async () => {
    const transport = new FakeTransport();
    transport.page = pageOf([numbered(10)]);
    const subject = new LogSession(transport, 5, () => new Date(boundary));
    await subject.start({ resource: "srv-1" });
    expect(transport.subscriptions[0].startTime).toBe(numbered(10).timestamp);
  });

  it("does not ask for lines from before a full buffer", async () => {
    const transport = new FakeTransport();
    transport.page = pageOf(newestFirst(59, 55));
    const subject = new LogSession(transport, 5, () => new Date(boundary));
    await subject.start({ resource: "srv-1" });
    expect(transport.subscriptions[0].startTime).toBe(numbered(55).timestamp);
  });

  it("keeps backing off from a stream that only repeats lines", async () => {
    const transport = new FakeTransport();
    const delays: number[] = [];
    let reconnect = () => {};
    const subject = new LogSession(
      transport,
      5,
      () => new Date(boundary),
      (callback, delayMs) => {
        reconnect = callback;
        delays.push(delayMs);
        return () => {};
      },
    );
    await subject.start({ resource: "srv-1" });
    let updates = -1;
    subject.subscribe(() => (updates += 1));
    transport.callbacks?.onLine(historyLine);
    expect(updates).toBe(0);
    for (const line of [historyLine, historyLine, numbered(61)]) {
      transport.callbacks?.onLine(line);
      transport.callbacks?.onClose();
      reconnect();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    expect(delays).toEqual([1000, 2000, 1000]);
  });

  it("keeps its lines and its pause when it resumes, and loads what it missed", async () => {
    const transport = new FakeTransport();
    const filters: LogFilters = { resource: "srv-1", text: "line" };
    transport.page = pageOf(newestFirst(12, 10));
    const subject = new LogSession(transport, 50, () => new Date(boundary));
    await subject.start(filters);
    subject.setPaused(true);
    subject.stop();
    expect(shown(subject)).toEqual([10, 11, 12]);

    transport.pages = [
      pageOf(newestFirst(17, 15), true),
      pageOf(newestFirst(14, 12)),
    ];
    const resumed = subject.start(filters);
    expect(shown(subject)).toEqual([10, 11, 12]);
    await resumed;
    expect(shown(subject)).toEqual([10, 11, 12, 13, 14, 15, 16, 17]);
    expect(subject.snapshot().paused).toBe(true);
    expect(subject.snapshot().unseen).toBe(5);
    expect(transport.historyFilters?.startTime).toBe("next-start");
    expect(transport.historyFilters?.endTime).toBe("next-end");
    expect(transport.historyFilters?.text).toBe("line");
  });

  it("drops the old lines when it missed more than it can hold", async () => {
    const transport = new FakeTransport();
    const filters: LogFilters = { resource: "srv-1" };
    transport.page = pageOf(newestFirst(3, 1));
    const subject = new LogSession(transport, 4, () => new Date(boundary));
    await subject.start(filters);
    subject.stop();
    transport.histories = 0;
    transport.pages = [
      pageOf(newestFirst(40, 38), true),
      pageOf(newestFirst(37, 35), true),
    ];
    await subject.start(filters);
    expect(transport.histories).toBe(2);
    expect(shown(subject)).toEqual([37, 38, 39, 40]);
  });

  it("starts over for other filters, and after its lines were cleared", async () => {
    const transport = new FakeTransport();
    const filters: LogFilters = { resource: "srv-1" };
    transport.page = pageOf([numbered(1)]);
    const subject = new LogSession(transport, 5, () => new Date(boundary));
    await subject.start(filters);
    transport.page = pageOf([numbered(2)]);
    await subject.start({ ...filters, text: "2" });
    expect(shown(subject)).toEqual([2]);
    subject.stop(true);
    expect(shown(subject)).toEqual([]);
  });
});
