import { getEventListeners } from "node:events";
import { mock } from "node:test";

import { RestLogTransport } from "../rest-transport";
import { LogApiError } from "../types";
import { installAccessCheck } from "../../../common/apollo/access-link";
import { LostConnectionError } from "../../../common/request";

let removeAccessCheck: () => void;
beforeEach(() => {
  removeAccessCheck = installAccessCheck(() => true);
});
afterEach(() => removeAccessCheck());

// A minimal XMLHttpRequest stand-in: node has no XHR, and the live-tail path
// under test only needs open/setRequestHeader/send/abort and the three events.
// Like React Native's, it keeps responseText after the end, until abort().
class FakeXHR {
  static last: FakeXHR | undefined;
  url: string | undefined;
  onprogress: (() => void) | undefined;
  onload: (() => void) | undefined;
  onerror: (() => void) | undefined;
  status = 0;
  responseText = "";
  private aborted = false;
  open(_method: string, url: string) {
    this.url = url;
  }
  setRequestHeader() {}
  send() {
    FakeXHR.last = this;
  }
  abort() {
    this.aborted = true;
    this.responseText = "";
  }
  get isAborted() {
    return this.aborted;
  }
  deliver(chunk: string) {
    this.responseText += chunk;
    this.onprogress?.();
  }
}

const emptyPage = {
  hasMore: false,
  nextStartTime: "2026-08-02T00:00:00Z",
  nextEndTime: "2026-08-02T00:00:00Z",
  logs: [],
};

describe("RestLogTransport history", () => {
  it("rechecks access after waiting for credentials before dispatch", async () => {
    let resolveToken!: (token: string) => void;
    let allowed = true;
    removeAccessCheck();
    removeAccessCheck = installAccessCheck(() => allowed);
    let requests = 0;
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: () =>
          new Promise((resolve) => {
            resolveToken = resolve;
          }),
        forceRefresh: async () => undefined,
      },
      (async () => {
        requests++;
        return new Response(JSON.stringify(emptyPage));
      }) as typeof fetch,
    );
    const result = transport
      .history({ resource: "srv-1" }, new AbortController().signal)
      .then(
        () => "sent",
        () => "blocked",
      );
    allowed = false;
    resolveToken("synthetic-token");
    expect(await result).toBe("blocked");
    expect(requests).toBe(0);
  });

  it("uses the bearer token and refreshes once after a 401", async () => {
    const requests: Array<{ url: string; authorization?: string }> = [];
    const responses = [
      new Response(JSON.stringify({ message: "expired" }), { status: 401 }),
      new Response(JSON.stringify(emptyPage), { status: 200 }),
    ];
    let token = "old-token";
    let refreshes = 0;
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: async () => token,
        forceRefresh: async () => {
          refreshes += 1;
          token = "new-token";
        },
      },
      (async (input, init) => {
        requests.push({
          url: String(input),
          authorization: (init?.headers as Record<string, string>)
            .Authorization,
        });
        const response = responses.shift();
        if (!response) throw new Error("unexpected request");
        return response;
      }) as typeof fetch,
    );

    const page = await transport.history(
      { resource: "srv-1", types: ["app"] },
      new AbortController().signal,
    );
    expect(page).toEqual(emptyPage);
    expect(refreshes).toBe(1);
    expect(requests.map(({ authorization }) => authorization)).toEqual([
      "Bearer old-token",
      "Bearer new-token",
    ]);
    expect(requests[0].url).toBe(
      "https://api.bex.co/v1/logs?resource=srv-1&ownerId=tea-a&type=app",
    );
  });

  it("forwards textMode=display on history and live subscribe when searching", async () => {
    const urls: string[] = [];
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: async () => "token",
        forceRefresh: async () => undefined,
      },
      (async (input) => {
        urls.push(String(input));
        return new Response(JSON.stringify(emptyPage), { status: 200 });
      }) as typeof fetch,
    );
    await transport.history(
      { resource: "srv-1", text: "==> Deploying...", textMode: "display" },
      new AbortController().signal,
    );
    expect(new URL(urls[0]).searchParams.get("text")).toBe("==> Deploying...");
    expect(new URL(urls[0]).searchParams.get("textMode")).toBe("display");

    FakeXHR.last = undefined;
    (globalThis as { XMLHttpRequest?: unknown }).XMLHttpRequest =
      FakeXHR as unknown;
    const connection = await transport.subscribe(
      { resource: "srv-1", text: "==> Deploying...", textMode: "display" },
      {
        onLine: () => undefined,
        onError: () => undefined,
        onClose: () => undefined,
      },
      new AbortController().signal,
    );
    const subUrl = new URL(FakeXHR.last!.url!);
    expect(subUrl.pathname).toBe("/v1/logs/subscribe");
    expect(subUrl.searchParams.get("ownerId")).toBe("tea-a");
    expect(subUrl.searchParams.get("text")).toBe("==> Deploying...");
    expect(subUrl.searchParams.get("textMode")).toBe("display");
    connection.close();
  });

  it("names where the request lines begin to the live stream alone", async () => {
    let read = "";
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: async () => "token",
        forceRefresh: async () => undefined,
      },
      (async (input) => {
        read = String(input);
        return new Response(JSON.stringify(emptyPage), { status: 200 });
      }) as typeof fetch,
    );
    (globalThis as { XMLHttpRequest?: unknown }).XMLHttpRequest =
      FakeXHR as unknown;
    const { signal } = new AbortController();
    const callbacks = {
      onLine: () => undefined,
      onError: () => undefined,
      onClose: () => undefined,
    };
    // A build's stream hands its filters on to the reads between streams.
    const filters = {
      resource: "srv-1",
      requestsFrom: "2026-08-02T09:55:00.000Z",
    };
    await transport.subscribe(filters, callbacks, signal);
    expect(new URL(FakeXHR.last!.url!).searchParams.get("replayRequests")).toBe(
      filters.requestsFrom,
    );
    await transport.history(filters, signal);
    expect(read).toBe(
      "https://api.bex.co/v1/logs?resource=srv-1&ownerId=tea-a",
    );
  });

  it("does not collapse a store-only 503 into a generic network error", async () => {
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: async () => "token",
        forceRefresh: async () => undefined,
      },
      (async () =>
        new Response(
          JSON.stringify({
            message:
              "request logs and structured log filters require the durable log store",
          }),
          { status: 503 },
        )) as typeof fetch,
    );
    let caught: unknown;
    try {
      await transport.history(
        { resource: "srv-1", statusCode: ["5xx"] },
        new AbortController().signal,
      );
    } catch (error) {
      caught = error;
    }
    expect(caught instanceof LogApiError).toBe(true);
    if (caught instanceof LogApiError) {
      expect(caught.code).toBe("store_unavailable");
      expect(caught.status).toBe(503);
    }
  });
});

describe("RestLogTransport on a network that passes nothing", () => {
  beforeEach(() => mock.timers.enable({ apis: ["setTimeout"] }));
  afterEach(() => mock.timers.reset());

  const settle = () => new Promise((resolve) => setImmediate(resolve));
  /** Reads history over `fetchImpl`, and tells how that has ended so far. */
  async function read(fetchImpl: typeof fetch, signal: AbortSignal) {
    let result: unknown;
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: async () => "synthetic-token",
        forceRefresh: async () => undefined,
      },
      fetchImpl,
    );
    void transport.history({ resource: "srv-1" }, signal).then(
      (page) => (result = page),
      (error) => (result = error),
    );
    await settle();
    return async (ms: number) => {
      mock.timers.tick(ms);
      await settle();
      return result;
    };
  }

  it("ends a read that gets no answer, or no end of one, as a lost connection", async () => {
    for (const body of [undefined, new ReadableStream()]) {
      const caller = new AbortController();
      let sent: AbortSignal | null | undefined;
      const after = await read((_input, init) => {
        sent = init?.signal;
        return body
          ? Promise.resolve(new Response(body))
          : new Promise(() => undefined);
      }, caller.signal);
      // A search may take bex-api 18 s, and it answers all within 28 s.
      expect(await after(28_000)).toBe(undefined);
      const error = await after(2_000);
      expect(error instanceof LogApiError).toBe(true);
      expect((error as LogApiError).code).toBe("network");
      expect(sent?.aborted).toBe(true);
      expect(getEventListeners(caller.signal, "abort").length).toBe(0);
    }
  });

  it("reads an answer that breaks off as a lost connection", async () => {
    const answer = Object.assign(new Response(), {
      json: () => Promise.reject(new LostConnectionError()),
    });
    const after = await read(async () => answer, new AbortController().signal);
    expect(((await after(0)) as LogApiError).code).toBe("network");
  });

  it("counts a slow answer, and still ends with its caller", async () => {
    let answer!: (response: Response) => void;
    const slow = await read(
      () => new Promise((resolve) => (answer = resolve)),
      new AbortController().signal,
    );
    expect(await slow(28_000)).toBe(undefined);
    answer(new Response(JSON.stringify(emptyPage)));
    expect(await slow(0)).toEqual(emptyPage);

    const caller = new AbortController();
    const canceled = await read(
      (_input, init) =>
        new Promise((_, reject) =>
          init?.signal?.addEventListener("abort", () =>
            reject(new Error("aborted")),
          ),
        ),
      caller.signal,
    );
    caller.abort();
    const error = await canceled(0);
    expect(error instanceof LogApiError).toBe(false);
    expect((error as Error).message).toBe("aborted");
  });
});

describe("RestLogTransport live tail bounds (round-9 #11)", () => {
  beforeEach(() => {
    FakeXHR.last = undefined;
    (globalThis as { XMLHttpRequest?: unknown }).XMLHttpRequest =
      FakeXHR as unknown;
  });

  it("sends the request with React Native's AbortSignal, which has no throwIfAborted", async () => {
    const signals = AbortSignal.prototype as { throwIfAborted?: () => void };
    const { throwIfAborted } = signals;
    delete signals.throwIfAborted;
    let requests = 0;
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: async () => "synthetic",
        forceRefresh: async () => undefined,
      },
      async () => {
        requests += 1;
        return new Response(JSON.stringify({ logs: [], hasMore: false }));
      },
    );
    try {
      const { signal } = new AbortController();
      await transport.history({ resource: "srv-1" }, signal);
    } finally {
      signals.throwIfAborted = throwIfAborted;
    }
    expect(requests).toBe(1);
  });

  it("does not open a stream after its credential wait is canceled", async () => {
    let resolveToken!: (token: string) => void;
    const controller = new AbortController();
    const transport = new RestLogTransport("https://api.bex.co", "tea-a", {
      getAccessToken: () =>
        new Promise((resolve) => {
          resolveToken = resolve;
        }),
      forceRefresh: async () => undefined,
    });
    const result = transport
      .subscribe(
        { resource: "srv-1" },
        {
          onLine: () => undefined,
          onError: () => undefined,
          onClose: () => undefined,
        },
        controller.signal,
      )
      .then(
        () => "opened",
        () => "blocked",
      );
    controller.abort();
    resolveToken("synthetic-token");
    expect(await result).toBe("blocked");
    expect(FakeXHR.last).toBe(undefined);
  });

  it("ignores queued progress after a boundary abort closes the stream", async () => {
    const controller = new AbortController();
    const transport = new RestLogTransport("https://api.bex.co", "tea-a", {
      getAccessToken: async () => "synthetic-token",
      forceRefresh: async () => undefined,
    });
    const lines: unknown[] = [];
    await transport.subscribe(
      { resource: "srv-1" },
      {
        onLine: (line) => lines.push(line),
        onError: () => undefined,
        onClose: () => undefined,
      },
      controller.signal,
    );
    const xhr = FakeXHR.last!;
    controller.abort();
    xhr.deliver(
      'data: {"id":"late","message":"private","timestamp":"2026-08-02T00:00:00Z","labels":[]}\n\n',
    );
    expect(xhr.isAborted).toBe(true);
    expect(lines.length).toBe(0);
  });

  for (const end of ["onload", "onerror"] as const) {
    it(`lets go of a stream that ended with ${end} once it is closed`, async () => {
      const { signal } = new AbortController();
      const transport = new RestLogTransport("https://api.bex.co", "tea-a", {
        getAccessToken: async () => "synthetic-token",
        forceRefresh: async () => undefined,
      });
      const calls: string[] = [];
      const connection = await transport.subscribe(
        { resource: "srv-1" },
        {
          onLine: () => calls.push("line"),
          onError: () => calls.push("error"),
          onClose: () => calls.push("close"),
        },
        signal,
      );
      const xhr = FakeXHR.last!;
      const frame =
        'data: {"id":"a","message":"ok","timestamp":"2026-08-02T00:00:00Z","labels":[]}\n\n';
      xhr.deliver(frame);
      xhr.status = 200;
      xhr[end]?.();
      const ended = ["line", end === "onload" ? "close" : "error"];
      expect(calls).toEqual(ended);

      connection.close();
      expect(xhr.isAborted).toBe(true);
      expect(xhr.responseText).toBe("");
      expect(getEventListeners(signal, "abort").length).toBe(0);

      // Late events after the close reach nobody.
      xhr.deliver(frame);
      xhr.onload?.();
      xhr.onerror?.();
      expect(calls).toEqual(ended);
    });
  }

  it("ends the stream at an error, also for the events that came with it", async () => {
    const { signal } = new AbortController();
    const transport = new RestLogTransport("https://api.bex.co", "tea-a", {
      getAccessToken: async () => "synthetic-token",
      forceRefresh: async () => undefined,
    });
    const frame = (id: string) =>
      `data: {"id":"${id}","message":"ok","timestamp":"2026-08-02T00:00:00Z","labels":[]}\n\n`;
    for (const failure of [
      'event: error\ndata: "invalid filter"\n\n',
      "data: not JSON\n\n",
    ]) {
      const calls: string[] = [];
      await transport.subscribe(
        { resource: "srv-1" },
        {
          onLine: ({ id }) => calls.push(id),
          onError: () => calls.push("error"),
          onClose: () => calls.push("close"),
        },
        signal,
      );
      const xhr = FakeXHR.last!;
      xhr.deliver(frame("before") + failure + frame("after") + failure);
      expect(calls).toEqual(["before", "error"]);
      expect(xhr.isAborted).toBe(true);
      expect(getEventListeners(signal, "abort").length).toBe(0);
    }
  });

  it("delivers nothing more once a line's receiver has closed the stream", async () => {
    const controller = new AbortController();
    const transport = new RestLogTransport("https://api.bex.co", "tea-a", {
      getAccessToken: async () => "synthetic-token",
      forceRefresh: async () => undefined,
    });
    const lines: string[] = [];
    await transport.subscribe(
      { resource: "srv-1" },
      {
        onLine: ({ id }) => {
          lines.push(id);
          controller.abort();
        },
        onError: () => undefined,
        onClose: () => undefined,
      },
      controller.signal,
    );
    FakeXHR.last!.deliver(
      ["a", "b"]
        .map(
          (id) =>
            `data: {"id":"${id}","message":"ok","timestamp":"2026-08-02T00:00:00Z","labels":[]}\n\n`,
        )
        .join(""),
    );
    expect(lines).toEqual(["a"]);
  });

  it("recycles the stream when the cumulative response budget is exceeded", async () => {
    const transport = new RestLogTransport(
      "https://api.bex.co",
      "tea-a",
      {
        getAccessToken: async () => "token",
        forceRefresh: async () => undefined,
      },
      fetch,
      1024, // a tiny budget so one frame trips it
    );
    const errors: LogApiError[] = [];
    const lines: unknown[] = [];
    const connection = await transport.subscribe(
      { resource: "srv-1", types: ["app"] },
      {
        onLine: (line) => lines.push(line),
        onError: (error) => errors.push(error),
        onClose: () => undefined,
      },
      new AbortController().signal,
    );
    const xhr = FakeXHR.last!;
    // A well-formed frame first, so the happy path is proven…
    xhr.deliver(
      'data: {"id":"a","message":"ok","timestamp":"2026-08-02T00:00:00Z","labels":[]}\n\n',
    );
    expect(lines.length).toBe(1);
    // …then more bytes than the budget: the connection must abort and surface
    // a network-class error (which the session turns into reconnect-from-newest),
    // never keep buffering into an unbounded responseText.
    xhr.deliver("x".repeat(2048));
    expect(xhr.isAborted).toBe(true);
    expect(errors.length).toBe(1);
    expect(errors[0].code).toBe("network");
    // The recycled stream is terminal: no further delivery does anything.
    xhr.deliver('data: {"id":"z"');
    expect(lines.length).toBe(1);
    connection.close();
  });
});
