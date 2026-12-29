import { LogSession } from "../log-session";
import { classifyLogError } from "../sse-parser";
import {
  LogApiError,
  type LogFilters,
  type LogHistoryPage,
  type LogLine,
  type LogTailCallbacks,
  type LogTailFilters,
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
  subscriptions: LogTailFilters[] = [];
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
    filters: LogTailFilters,
    callbacks: LogTailCallbacks,
  ): Promise<{ close: () => void }> {
    this.subscriptions.push(filters);
    this.callbacks = callbacks;
    return { close: () => (this.closed += 1) };
  }
}

/**
 * bex-api with its own clock over the lines it has `stored`: a read with no
 * end reads up to that clock, a read with no start the 7 days before, and an
 * empty page's cursor names that start to the second (renderWindow,
 * pageCursors). A window that ends before it starts is a 400, and so is a tail
 * start ahead of that clock once the request is out (checkWindowShape,
 * w6/338).
 */
class ClockedTransport extends FakeTransport {
  stored: LogLine[] = [];

  constructor(public apiNow: number) {
    super();
  }

  override async history(filters: LogFilters): Promise<LogHistoryPage> {
    await super.history(filters);
    const { startTime, endTime } = filters;
    if (startTime && endTime && Date.parse(startTime) >= Date.parse(endTime))
      throw classifyLogError(400, "start time must be before end time");
    const end = Math.min(endTime ? Date.parse(endTime) : Infinity, this.apiNow);
    const start = startTime ? Date.parse(startTime) : end - 7 * 86_400_000;
    const at = ({ timestamp }: LogLine) => Date.parse(timestamp);
    return {
      hasMore: false,
      nextStartTime: new Date(start).toISOString().replace(".000Z", "Z"),
      nextEndTime: new Date(end).toISOString(),
      logs: this.stored
        .filter((line) => at(line) >= start && at(line) <= end)
        .reverse(),
    };
  }

  override async subscribe(
    filters: LogTailFilters,
    callbacks: LogTailCallbacks,
  ): Promise<{ close: () => void }> {
    const connection = await super.subscribe(filters, callbacks);
    if (filters.startTime && Date.parse(filters.startTime) > this.apiNow) {
      const refusal = "start time must not be in the future";
      setTimeout(() => callbacks.onError(classifyLogError(400, refusal)), 0);
    }
    return connection;
  }
}

const MINUTE = 60_000;

/**
 * bex-api's tail of request lines. It goes back to the stream's start or, when
 * `requestsFrom` is later, to that, but at least a minute. It sends the last
 * hour of that and names the span before (newRequestTailState,
 * missedRequestsEntry).
 */
class RequestTransport extends ClockedTransport {
  whileReading?: () => void;
  private following = false;

  override async history(filters: LogFilters): Promise<LogHistoryPage> {
    const page = await super.history(filters);
    this.whileReading?.();
    return page;
  }

  override async subscribe(
    filters: LogTailFilters,
    callbacks: LogTailCallbacks,
  ): Promise<{ close: () => void }> {
    const connection = await super.subscribe(filters, callbacks);
    const { apiNow } = this;
    const asked = Math.max(
      Date.parse(filters.startTime ?? ""),
      filters.requestsFrom
        ? Math.min(apiNow - MINUTE, Date.parse(filters.requestsFrom))
        : -Infinity,
    );
    const from = Math.max(asked, apiNow - 60 * MINUTE);
    const lines = this.stored.filter(
      ({ timestamp }) => Date.parse(timestamp) >= from,
    );
    if (asked < from)
      lines.unshift({
        id: "left-out",
        message: "==> This live tail leaves out request logs",
        timestamp: new Date(from).toISOString(),
        labels: [],
      });
    this.following = true;
    setTimeout(() => lines.forEach(callbacks.onLine), 0);
    return connection;
  }

  pass(ms: number): void {
    this.apiNow += ms;
  }

  /** A request now. */
  request(id: string): void {
    const timestamp = new Date(this.apiNow).toISOString();
    const line: LogLine = { id, message: id, timestamp, labels: [] };
    this.stored.push(line);
    if (this.following) this.callbacks?.onLine(line);
  }

  drop(): void {
    this.following = false;
    this.callbacks?.onClose();
  }
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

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

  /** Pre-deploy lines, which have no stream: `poll` runs the next read. */
  const predeploy: LogFilters = { resource: "srv-1", types: ["predeploy"] };
  const polling = async (page: LogHistoryPage) => {
    const transport = new FakeTransport();
    transport.page = page;
    let next: (() => void) | undefined;
    const subject = new LogSession(
      transport,
      5,
      () => new Date(boundary),
      (callback, delayMs) => {
        expect(delayMs).toBe(5_000);
        next = callback;
        return () => (next = undefined);
      },
    );
    await subject.start(predeploy);
    const poll = async () => {
      const due = next;
      next = undefined;
      due?.();
      await settle();
    };
    return { transport, subject, poll, waiting: () => next !== undefined };
  };

  it("reads the lines that have no stream every 5 seconds", async () => {
    const { transport, subject, poll } = await polling(pageOf([]));
    const { phase, results } = subject.snapshot();
    expect(phase).toBe("polling");
    await poll();
    expect(shown(subject)).toEqual([]);

    transport.page = pageOf([numbered(41), numbered(40)]);
    await poll();
    expect(shown(subject)).toEqual([40, 41]);

    subject.setPaused(true);
    transport.pages = [pageOf([numbered(43), numbered(42)], true)];
    await poll();
    // From before the newest line, up to bex-api's own clock.
    expect(transport.historyFilters?.startTime).toBe("next-start");
    expect(subject.snapshot().unseen).toBe(2);
    subject.setPaused(false);
    expect(shown(subject)).toEqual([40, 41, 42, 43]);
    await poll();
    expect(transport.historyFilters?.startTime).toBe(numbered(13).timestamp);
    expect(transport.historyFilters?.endTime).toBe(undefined);
    expect(subject.snapshot().phase).toBe("polling");
    expect(subject.snapshot().results).toBe(results);
    expect(transport.subscriptions).toEqual([]);
  });

  it("keeps the lines while a read fails, and stops at a refusal", async () => {
    const { transport, subject, poll, waiting } = await polling(
      pageOf([numbered(1)]),
    );
    const read = transport.history.bind(transport);
    const failWith = (code: LogApiError["code"]) => {
      transport.history = async () => {
        throw new LogApiError(code, code);
      };
    };
    failWith("network");
    await poll();
    expect(subject.snapshot().error?.code).toBe("network");
    expect(shown(subject)).toEqual([1]);

    transport.history = read;
    await poll();
    expect(subject.snapshot().error).toBe(undefined);

    failWith("forbidden");
    await poll();
    expect(subject.snapshot().phase).toBe("error");
    expect(waiting()).toBe(false);
  });

  it("stops reading when the screen leaves, also during a read", async () => {
    const { transport, subject, poll, waiting } = await polling(
      pageOf([numbered(1)]),
    );
    subject.stop();
    expect(waiting()).toBe(false);

    await subject.start(predeploy);
    let answer: (page: LogHistoryPage) => void = () => {};
    transport.history = () => new Promise((resolve) => (answer = resolve));
    await poll();
    subject.stop(true);
    answer(pageOf([numbered(2)]));
    await settle();
    expect(shown(subject)).toEqual([]);
    expect(waiting()).toBe(false);
  });

  it("reads on past bex-api's line for a removed container, which has no time", async () => {
    const gone = { ...numbered(0), id: "line-99", timestamp: "" };
    const { transport, subject, poll } = await polling(
      pageOf([gone, numbered(50)]),
    );
    await poll();
    expect(subject.snapshot().error).toBe(undefined);
    expect(transport.historyFilters?.startTime).toBe(numbered(20).timestamp);
    expect(shown(subject)).toEqual([50, 99]);
  });

  /** The Build view. `after(ms)` runs what waits that long. */
  const building = async () => {
    const transport = new FakeTransport();
    transport.page = pageOf([numbered(1)]);
    const waiting = new Map<number, () => void>();
    const subject = new LogSession(
      transport,
      50,
      () => new Date(boundary),
      (callback, delayMs) => {
        expect(waiting.has(delayMs)).toBe(false);
        waiting.set(delayMs, callback);
        return () => waiting.delete(delayMs);
      },
    );
    const phases: string[] = [];
    subject.subscribe(({ phase, error }) => {
      const shown = error ? `${phase}: ${error.code}` : phase;
      if (phases.at(-1) !== shown) phases.push(shown);
    });
    await subject.start({ resource: "srv-1", types: ["build"] });
    const after = async (delayMs: number) => {
      const due = waiting.get(delayMs);
      waiting.delete(delayMs);
      due?.();
      await settle();
    };
    const refuse = (code: LogApiError["code"]) =>
      transport.callbacks?.onError(new LogApiError(code, code));
    /** Reads, asks for the stream, and hears that no build runs. */
    const poll = async () => {
      await after(5_000);
      refuse("no_build");
    };
    const open = () => transport.subscriptions.length - transport.closed;
    return { transport, subject, waiting, phases, after, refuse, poll, open };
  };

  it("reads a build's lines on while no build runs, with no error and never live", async () => {
    const { transport, subject, phases, refuse, poll, open, waiting } =
      await building();
    // The platform's lines come before the answer.
    transport.callbacks?.onLine(numbered(1));
    transport.callbacks?.onLine(numbered(2));
    refuse("no_build");
    for (const second of [3, 4, 5]) {
      transport.page = pageOf([numbered(second)]);
      await poll();
      expect(open()).toBe(0);
    }
    expect(shown(subject)).toEqual([1, 2, 3, 4, 5]);
    expect(transport.subscriptions.length).toBe(4);
    expect(phases).toEqual(["idle", "catching_up", "connecting", "polling"]);
    expect([...waiting.keys()]).toEqual([5_000]);
  });

  it("follows a build that starts while the view is open, and reads on when it ends", async () => {
    const { transport, subject, phases, after, refuse, poll, open } =
      await building();
    refuse("no_build");
    await poll();
    phases.length = 0;

    await after(5_000);
    expect(transport.subscriptions.at(-1)?.startTime).toBe(
      numbered(-29).timestamp,
    );
    transport.callbacks?.onLine(numbered(2));
    expect(shown(subject)).toEqual([1, 2]);
    await after(4_000);
    expect(open()).toBe(1);
    expect(phases).toEqual(["polling", "live"]);

    transport.callbacks?.onClose();
    expect(open()).toBe(0);
    transport.page = pageOf([numbered(3)]);
    await poll();
    expect(shown(subject)).toEqual([1, 2, 3]);
    expect(phases).toEqual(["polling", "live", "polling"]);
  });

  it("says that a build's stream was refused or lost, as for other lines", async () => {
    for (const code of ["invalid_filter", "not_found"] as const) {
      const refused = await building();
      refused.refuse(code);
      expect(refused.phases.at(-1)).toBe(`error: ${code}`);
      expect(refused.waiting.size).toBe(0);
    }

    const { phases, after, refuse, open } = await building();
    await after(4_000);
    refuse("network");
    await after(1_000);
    expect(open()).toBe(1);
    await after(4_000);
    expect(phases.slice(3)).toEqual([
      "live",
      "reconnecting: network",
      "connecting",
      "live",
    ]);
  });

  it("reads a build's lines on when only the stream fails, and says when the reads do", async () => {
    const { transport, phases, after, refuse } = await building();
    refuse("no_build");
    phases.length = 0;
    for (const code of ["unknown", "network", "invalid_filter"] as const) {
      await after(5_000);
      refuse(code);
    }
    expect(phases).toEqual([]);

    const streams = transport.subscriptions.length;
    const read = transport.history.bind(transport);
    transport.history = async () => {
      throw new LogApiError("network", "lost");
    };
    await after(5_000);
    expect(phases).toEqual(["polling: network"]);
    expect(transport.subscriptions.length).toBe(streams);
    transport.history = read;
    await after(5_000);
    expect(phases).toEqual(["polling: network", "polling"]);
    expect(transport.subscriptions.length).toBe(streams + 1);
  });

  it("closes a build's stream when the screen leaves before its answer", async () => {
    const { subject, after, refuse, open, waiting } = await building();
    refuse("no_build");
    await after(5_000);
    expect(open()).toBe(1);
    subject.stop();
    refuse("no_build");
    expect(open()).toBe(0);
    expect(waiting.size).toBe(0);
    expect(subject.snapshot().phase).toBe("idle");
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

  describe("with bex-api's line for a removed container, which has no time", () => {
    const gone: LogLine = { ...numbered(0), id: "line-99", timestamp: "" };
    const tailed = async (capacity: number, logs: LogLine[]) => {
      const transport = new FakeTransport();
      transport.page = pageOf(logs);
      let reconnect: (() => void) | undefined;
      const subject = new LogSession(
        transport,
        capacity,
        () => new Date(boundary),
        (callback) => {
          reconnect = callback;
          return () => {};
        },
      );
      await subject.start({ resource: "srv-1" });
      const reopen = async () => {
        transport.callbacks?.onClose();
        reconnect?.();
        await settle();
      };
      const starts = () => transport.subscriptions.map((s) => s.startTime);
      return { transport, subject, reopen, starts };
    };

    it("reopens a full buffer's stream from its oldest line that has a time", async () => {
      const { transport, subject, reopen, starts } = await tailed(3, [
        numbered(50),
      ]);
      for (const line of [gone, numbered(61), numbered(62)])
        transport.callbacks?.onLine(line);
      expect(shown(subject)).toEqual([99, 61, 62]);
      await reopen();
      expect(starts()[1]).toBe(numbered(61).timestamp);
      // A line it dropped stays out.
      transport.callbacks?.onLine(numbered(50));
      expect(shown(subject)).toEqual([99, 61, 62]);
    });

    it("tails from the newest line that has a time", async () => {
      const { starts } = await tailed(5, [gone, numbered(10)]);
      expect(starts()).toEqual([numbered(10).timestamp]);
    });

    it("tails from the overlap when no line has a time", async () => {
      const { starts } = await tailed(1, [gone]);
      expect(starts()).toEqual([numbered(30).timestamp]);
    });
  });

  it("does not ask for lines from before those that fit", async () => {
    const transport = new FakeTransport();
    const message = "x".repeat(1024 * 1024);
    transport.page = pageOf(
      newestFirst(59, 50).map((line) => ({ ...line, message })),
    );
    const subject = new LogSession(transport, 500, () => new Date(boundary));
    await subject.start({ resource: "srv-1" });
    expect(shown(subject)).toEqual([57, 58, 59]);
    expect(transport.subscriptions[0].startTime).toBe(numbered(57).timestamp);
  });

  it("tails an empty view from the start bex-api named when the device's clock runs a minute ahead (w6/349)", async () => {
    const transport = new ClockedTransport(Date.parse(boundary));
    let reconnect = () => {};
    const subject = new LogSession(
      transport,
      5,
      () => new Date(Date.parse(boundary) + 60_000),
      (callback) => {
        reconnect = callback;
        return () => {};
      },
    );
    await subject.start({ resource: "srv-1" });
    await settle();
    expect(subject.snapshot().phase).toBe("live");
    expect(subject.snapshot().error).toBe(undefined);
    expect(transport.subscriptions[0].startTime).toBe("2026-07-26T10:00:00Z");

    transport.callbacks?.onClose();
    reconnect();
    await settle();
    expect(transport.subscriptions[1].startTime).toBe("2026-07-26T10:00:00Z");
    transport.callbacks?.onLine(historyLine);
    expect(subject.snapshot().phase).toBe("live");
    expect(subject.snapshot().error).toBe(undefined);
    expect(subject.snapshot().lines.map(({ id }) => id)).toEqual(["same"]);
  });

  describe("with bex-api's tail of request lines", () => {
    const opened = async (
      clockAhead: number,
      setUp?: (api: RequestTransport) => void,
    ) => {
      const api = new RequestTransport(Date.parse(boundary));
      setUp?.(api);
      let reconnect = () => {};
      const subject = new LogSession(
        api,
        50,
        () => new Date(api.apiNow + clockAhead),
        (callback) => {
          reconnect = callback;
          return () => {};
        },
      );
      await subject.start({ resource: "srv-1" });
      await settle();
      /** The stream is down for 10 minutes. */
      const drop = async (meanwhile?: () => void) => {
        api.drop();
        meanwhile?.();
        api.pass(10 * MINUTE);
        reconnect();
        await settle();
        await settle();
        expect(subject.snapshot().phase).toBe("live");
      };
      const ids = () => subject.snapshot().lines.map(({ id }) => id);
      return { api, drop, ids };
    };

    for (const clockAhead of [0, MINUTE, -MINUTE]) {
      const clock = `the device's clock ${clockAhead / 1_000} s ahead`;

      it(`stays empty until there is a request, ${clock}`, async () => {
        const { api, drop, ids } = await opened(clockAhead);
        expect(ids()).toEqual([]);
        await drop();
        expect(ids()).toEqual([]);
        await drop(() => api.request("while down"));
        expect(ids()).toEqual(["while down"]);
        api.request("live");
        await drop();
        expect(ids()).toEqual(["while down", "live"]);
      });

      it(`shows a request from around the history read once, ${clock}`, async () => {
        const { ids } = await opened(clockAhead, (api) => {
          api.pass(-50_000);
          api.request("before");
          api.pass(50_000);
          api.whileReading = () => {
            api.pass(10_000);
            api.request("during");
            api.pass(10_000);
          };
        });
        expect(ids()).toEqual(["before", "during"]);
      });
    }

    it("shows no more than a line of days ago", async () => {
      const { api, drop, ids } = await opened(0, (api) =>
        api.stored.push({
          ...historyLine,
          timestamp: "2026-07-30T10:00:00.000Z",
        }),
      );
      expect(ids()).toEqual([historyLine.id]);
      await drop(() => api.request("while down"));
      expect(ids()).toEqual([historyLine.id, "while down"]);
    });
  });

  it("catches a view up when the device's clock runs a minute behind its newest line (w6/357)", async () => {
    const transport = new ClockedTransport(Date.parse(boundary));
    const subject = new LogSession(
      transport,
      50,
      () => new Date(Date.parse(boundary) - 60_000),
    );
    const filters: LogFilters = { resource: "srv-1" };
    await subject.start(filters);
    transport.callbacks?.onLine(numbered(55));
    subject.stop();

    // Written while the screen was away, by bex-api's clock: the line shown
    // is 5 seconds old, and the device's clock reads 55 seconds before it.
    transport.stored = newestFirst(59, 55).reverse();
    await subject.start(filters);
    expect(subject.snapshot().error).toBe(undefined);
    expect(subject.snapshot().phase).toBe("live");
    expect(shown(subject)).toEqual([55, 56, 57, 58, 59]);
    expect(transport.historyFilters?.startTime).toBe(
      new Date(Date.parse(numbered(55).timestamp) - 30_000).toISOString(),
    );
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
    expect(shown(subject)).toEqual([10, 11, 12]);
    expect(subject.snapshot().paused).toBe(true);
    expect(subject.snapshot().unseen).toBe(5);
    subject.setPaused(false);
    expect(shown(subject)).toEqual([10, 11, 12, 13, 14, 15, 16, 17]);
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

  const searching = async () => {
    const transport = new FakeTransport();
    transport.page = pageOf(newestFirst(3, 1));
    const subject = new LogSession(transport, 50, () => new Date(boundary));
    await subject.start({ resource: "srv-1", types: ["app"] });
    const search: LogFilters = {
      resource: "srv-1",
      types: ["app"],
      text: "x",
      textMode: "display",
    };
    return { transport, subject, search };
  };

  it("shows the old lines, marked, until the results of another text are in", async () => {
    const { transport, subject, search } = await searching();
    transport.page = pageOf([numbered(9)]);
    const started = subject.start(search);
    expect(shown(subject)).toEqual([1, 2, 3]);
    expect(subject.snapshot().updating).toBe(true);
    await started;
    expect(shown(subject)).toEqual([9]);
    expect(subject.snapshot().updating).toBe(false);
  });

  it("keeps the old lines for an operator too, and sends it with history and the stream", async () => {
    const { transport, subject, search } = await searching();
    transport.page = pageOf([numbered(9)]);
    const started = subject.start({
      ...search,
      types: ["app"],
      level: ["error"],
      instance: ["srv-1-18cfc"],
    });
    expect(shown(subject)).toEqual([1, 2, 3]);
    expect(subject.snapshot().updating).toBe(true);
    await started;
    expect(shown(subject)).toEqual([9]);
    for (const sent of [
      transport.historyFilters,
      transport.subscriptions.at(-1),
    ]) {
      expect(sent?.level).toEqual(["error"]);
      expect(sent?.instance).toEqual(["srv-1-18cfc"]);
      expect(sent?.text).toBe("x");
    }
  });

  it("does not mix the old lines into a search that was interrupted", async () => {
    const { transport, subject, search } = await searching();
    const interrupted = subject.start(search);
    subject.stop();
    await interrupted;
    expect(shown(subject)).toEqual([1, 2, 3]);
    transport.page = pageOf([numbered(9)]);
    await subject.start(search);
    expect(transport.historyFilters?.startTime).toBe(undefined);
    expect(shown(subject)).toEqual([9]);
  });

  it("clears the old lines when the new search fails, or for another type or resource", async () => {
    const { transport, subject, search } = await searching();
    transport.history = async () => {
      throw new LogApiError("network", "lost");
    };
    subject.setPaused(true);
    await subject.start(search);
    expect(subject.snapshot().phase).toBe("error");
    expect(subject.snapshot().updating).toBe(false);
    expect(shown(subject)).toEqual([]);

    for (const other of [
      { types: ["build" as const] },
      { resource: "srv-2" },
    ]) {
      const next = await searching();
      void next.subject.start({ ...next.search, ...other });
      expect(shown(next.subject)).toEqual([]);
      expect(next.subject.snapshot().updating).toBe(false);
    }
  });

  it("replaces the held lines with the results of another text, and clears them on reset", async () => {
    const { transport, subject, search } = await searching();
    subject.setPaused(true);
    transport.callbacks?.onLine(numbered(4));
    transport.page = pageOf([numbered(9)]);
    await subject.start(search);
    expect(shown(subject)).toEqual([9]);
    expect(subject.snapshot().unseen).toBe(0);
    transport.callbacks?.onLine(numbered(10));
    subject.stop(true);
    expect(shown(subject)).toEqual([]);
    expect(subject.snapshot().unseen).toBe(0);
  });

  it("resumes the stream from the newest line, not from the held ones", async () => {
    const transport = new FakeTransport();
    let reconnect = () => {};
    const subject = new LogSession(
      transport,
      50,
      () => new Date(boundary),
      (callback) => {
        reconnect = callback;
        return () => {};
      },
    );
    await subject.start({ resource: "srv-1" });
    subject.setPaused(true);
    transport.callbacks?.onLine(numbered(120));
    transport.callbacks?.onClose();
    reconnect();
    expect(transport.subscriptions[1].startTime).toBe(numbered(90).timestamp);
  });

  it("shows the first line at once and a burst at most 10 times a second", async () => {
    for (const capacity of [500, 2_000]) {
      const transport = new FakeTransport();
      transport.page = pageOf([]);
      const subject = new LogSession(
        transport,
        capacity,
        () => new Date(boundary),
      );
      await subject.start({ resource: "srv-1" });
      let latest: number[] = [];
      let updates = -1;
      subject.subscribe(() => {
        updates += 1;
        latest = shown(subject);
      });
      transport.callbacks?.onLine(numbered(1));
      expect(latest).toEqual([1]);
      const from = Date.now();
      for (let second = 2; second <= 1_000; second += 1) {
        transport.callbacks?.onLine(numbered(second));
        if (second % 50 === 0)
          await new Promise((resolve) => setTimeout(resolve, 10));
      }
      await new Promise((resolve) => setTimeout(resolve, 150));
      expect(updates <= 2 + (Date.now() - from) / 100).toBe(true);
      const kept = Math.min(capacity, 1_000);
      expect(latest).toEqual(
        Array.from({ length: kept }, (_, index) => 1_001 - kept + index),
      );
    }
  });

  it("shows a pause, an error and a clear at once during a burst", async () => {
    const { transport, subject } = await searching();
    let latest = subject.snapshot();
    let updates = -1;
    subject.subscribe((snapshot) => {
      latest = snapshot;
      updates += 1;
    });
    transport.callbacks?.onLine(numbered(4));
    transport.callbacks?.onLine(numbered(5));
    expect(updates).toBe(1);
    subject.setPaused(true);
    expect(latest.paused).toBe(true);
    transport.callbacks?.onLine(numbered(6));
    transport.callbacks?.onError(new LogApiError("network", "lost"));
    expect(latest.phase).toBe("reconnecting");
    expect(latest.unseen).toBe(1);
    transport.callbacks?.onLine(numbered(7));
    transport.callbacks?.onLine(numbered(8));
    subject.stop(true);
    expect(latest.lines).toEqual([]);
    const cleared = updates;
    await new Promise((resolve) => setTimeout(resolve, 150));
    expect(updates).toBe(cleared);

    // The next stream does not wait for the burst before it.
    subject.setPaused(false);
    const filters: LogFilters = { resource: "srv-1" };
    await subject.start(filters);
    transport.callbacks?.onLine(numbered(20));
    await subject.start(filters);
    transport.callbacks?.onLine(numbered(21));
    expect(latest.lines.at(-1)?.id).toBe("line-21");
  });
});
