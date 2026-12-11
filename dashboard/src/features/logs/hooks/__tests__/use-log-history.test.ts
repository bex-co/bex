import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { useLogHistory } from "../use-log-history";
import { EMPTY_LOG_FILTERS, type LogFilters } from "../../types";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";

const mockUseQuery = vi.fn();
const mockClientQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
  useApolloClient: () => ({ query: mockClientQuery }),
}));

const entry = (timestamp: string, message: string) => ({
  __typename: "LogEntry",
  timestamp,
  message,
  type: "app",
  instance: "pod-1",
  level: null,
  method: null,
  statusCode: null,
});

function envelope(
  logs: ReturnType<typeof entry>[],
  hasMore: boolean,
  nextEndTime = "",
) {
  return {
    logs: {
      __typename: "LogList",
      hasMore,
      nextStartTime: "2026-09-26T00:00:00Z",
      nextEndTime,
      logs,
    },
  };
}

const WINDOW = {
  startTime: "2026-09-26T00:00:00Z",
  endTime: "2026-09-26T01:00:00Z",
};

// The first page, stable per test the way Apollo's cache hands it back.
let firstPage: ReturnType<typeof envelope> | undefined;

beforeEach(() => {
  mockUseQuery.mockReset();
  mockClientQuery.mockReset();
  firstPage = envelope(
    [entry("2026-09-26T00:50:00Z", "b"), entry("2026-09-26T00:51:00Z", "c")],
    true,
    "2026-09-26T00:50:00Z",
  );
  mockUseQuery.mockImplementation(() => ({
    data: firstPage,
    loading: false,
    error: undefined,
  }));
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

describe("useLogHistory paging (w4/m107, w4/m136)", () => {
  it("sends only window/text/instance for a datastore's filters", () => {
    const filters: LogFilters = {
      ...EMPTY_LOG_FILTERS,
      text: "restart",
      instance: "red-x-0",
    };
    renderHook(() => useLogHistory("red-x", filters, WINDOW));
    const variables = mockUseQuery.mock.calls.at(-1)?.[1].variables;
    // No service-only filter reaches a red-/dpg- resource: every one is absent.
    expect(
      Object.fromEntries(
        Object.entries(variables).filter(([, v]) => v !== undefined),
      ),
    ).toEqual({
      resource: "red-x",
      text: "restart",
      instance: ["red-x-0"],
      ...WINDOW,
      limit: 100,
    });
  });

  it("sends an opted-in display textMode with text, on the first and older pages (w4/m189)", async () => {
    mockClientQuery.mockResolvedValueOnce({ data: envelope([], false) });
    const filters = { ...EMPTY_LOG_FILTERS, text: "QA_A31_ANSI_red_end" };
    const { result } = renderHook(() =>
      useLogHistory("srv-x", filters, WINDOW, undefined, "display"),
    );
    expect(mockUseQuery.mock.calls.at(-1)?.[1].variables).toMatchObject({
      text: "QA_A31_ANSI_red_end",
      textMode: "display",
    });
    await act(async () => result.current.loadOlder());
    expect(mockClientQuery.mock.calls[0][0].variables).toMatchObject({
      text: "QA_A31_ANSI_red_end",
      textMode: "display",
    });
  });

  it("omits textMode without text or without the opt-in (raw default)", () => {
    renderHook(() =>
      useLogHistory("srv-x", EMPTY_LOG_FILTERS, WINDOW, undefined, "display"),
    );
    expect(mockUseQuery.mock.calls.at(-1)?.[1].variables.textMode).toBe(
      undefined,
    );
    renderHook(() =>
      useLogHistory("srv-x", { ...EMPTY_LOG_FILTERS, text: "red" }, WINDOW),
    );
    expect(mockUseQuery.mock.calls.at(-1)?.[1].variables.textMode).toBe(
      undefined,
    );
  });

  it("prepends older pages at the cursor without a seam duplicate, until hasMore is false", async () => {
    // The older page repeats the first page's oldest line at the seam.
    mockClientQuery.mockResolvedValueOnce({
      data: envelope(
        [
          entry("2026-09-26T00:10:00Z", "a"),
          entry("2026-09-26T00:50:00Z", "b"),
        ],
        false,
      ),
    });
    const { result } = renderHook(() =>
      useLogHistory("dpg-x", EMPTY_LOG_FILTERS, WINDOW),
    );
    expect(result.current.hasMore).toBe(true);

    await act(async () => result.current.loadOlder());

    expect(mockClientQuery.mock.calls[0][0].variables).toMatchObject({
      startTime: "2026-09-26T00:00:00Z",
      endTime: "2026-09-26T00:50:00Z",
    });
    expect(result.current.lines.map((l) => l.message)).toEqual(["a", "b", "c"]);
    expect(result.current.hasMore).toBe(false);

    // Exhausted: a further scroll-to-top issues nothing.
    act(() => result.current.loadOlder());
    expect(mockClientQuery).toHaveBeenCalledTimes(1);
  });

  it("shows newest-first pages oldest-first, to the nanosecond (w8/m116)", async () => {
    // Backward pages arrive most recent first, including two lines inside one
    // millisecond; the reader still runs top to bottom in time.
    firstPage = envelope(
      [
        entry("2026-09-26T00:51:00Z", "c"),
        entry("2026-09-26T00:50:00.000789Z", "b2"),
        entry("2026-09-26T00:50:00.000123Z", "b1"),
      ],
      true,
      "2026-09-26T00:50:00.000122Z",
    );
    mockClientQuery.mockResolvedValueOnce({
      data: envelope(
        [
          entry("2026-09-26T00:10:00.5Z", "a2"),
          entry("2026-09-26T00:10:00.49Z", "a1"),
        ],
        false,
      ),
    });
    const { result } = renderHook(() =>
      useLogHistory("dpg-x", EMPTY_LOG_FILTERS, WINDOW),
    );
    expect(result.current.lines.map((l) => l.message)).toEqual([
      "b1",
      "b2",
      "c",
    ]);

    await act(async () => result.current.loadOlder());

    expect(result.current.lines.map((l) => l.message)).toEqual([
      "a1",
      "a2",
      "b1",
      "b2",
      "c",
    ]);
  });

  it("drops older pages and discards an in-flight one when the filters change", async () => {
    const pending = deferred<unknown>();
    mockClientQuery.mockReturnValueOnce(pending.promise);
    const { result, rerender } = renderHook(
      ({ text }) =>
        useLogHistory("dpg-x", { ...EMPTY_LOG_FILTERS, text }, WINDOW),
      { initialProps: { text: "" } },
    );

    act(() => result.current.loadOlder());
    expect(result.current.loadingOlder).toBe(true);

    firstPage = envelope([entry("2026-09-26T00:55:00Z", "match")], false);
    rerender({ text: "match" });
    await act(async () => {
      pending.resolve({
        data: envelope([entry("2026-09-26T00:01:00Z", "stale")], true, "x"),
      });
    });

    expect(result.current.lines.map((l) => l.message)).toEqual(["match"]);
    expect(result.current.hasMore).toBe(false);
    expect(result.current.loadingOlder).toBe(false);
  });

  it("keeps its older cursor when the first page is re-fetched after paging back", async () => {
    mockClientQuery.mockResolvedValueOnce({
      data: envelope(
        [entry("2026-09-26T00:20:00Z", "a")],
        true,
        "2026-09-26T00:20:00Z",
      ),
    });
    const { result, rerender } = renderHook(() =>
      useLogHistory("dpg-x", EMPTY_LOG_FILTERS, WINDOW),
    );
    await act(async () => result.current.loadOlder());

    // A poll/cache refresh hands back a new first-page object.
    firstPage = envelope(
      [entry("2026-09-26T00:51:00Z", "c")],
      true,
      "2026-09-26T00:51:00Z",
    );
    rerender();

    mockClientQuery.mockResolvedValueOnce({ data: envelope([], false) });
    await act(async () => result.current.loadOlder());
    expect(mockClientQuery.mock.calls[1][0].variables.endTime).toBe(
      "2026-09-26T00:20:00Z",
    );
  });
});

// Render's log list gives way to its error state for the logs query's own
// failure only: a page it fetches more of, and its Live tail, keep the lines
// and say nothing (its dashboard bundle's `Logs-*.js`, read 2026-12-10;
// w4/830).
describe("useLogHistory failures over lines already read (w4/830)", () => {
  const messages = (lines: { message: string }[]) =>
    lines.map((line) => line.message);
  const failWith = (error: Error) =>
    mockUseQuery.mockImplementation(() => ({
      data: undefined,
      loading: false,
      error,
    }));

  it.each([
    [
      "a network failure",
      () => mockClientQuery.mockRejectedValueOnce(new Error("network")),
    ],
    [
      "a timed-out search",
      () =>
        mockClientQuery.mockResolvedValueOnce({
          data: undefined,
          error: codedGraphQLError("QUERY_TIMEOUT"),
        }),
    ],
  ])(
    "keeps the lines and reports nothing when an older page meets %s",
    async (_failure, fail) => {
      fail();
      const { result } = renderHook(() =>
        useLogHistory("srv-x", EMPTY_LOG_FILTERS, WINDOW),
      );
      await act(async () => result.current.loadOlder());

      expect(messages(result.current.lines)).toEqual(["b", "c"]);
      expect(result.current.error).toBeUndefined();
      expect(result.current.loadingOlder).toBe(false);
      // The page is still there to ask for again.
      expect(result.current.hasMore).toBe(true);
    },
  );

  it("drops the lines for an older page the server refuses", async () => {
    mockClientQuery.mockResolvedValueOnce({
      data: undefined,
      error: codedGraphQLError("FORBIDDEN"),
    });
    const { result } = renderHook(() =>
      useLogHistory("srv-x", EMPTY_LOG_FILTERS, WINDOW),
    );
    await act(async () => result.current.loadOlder());

    expect(result.current.lines).toEqual([]);
    expect(result.current.error).toBeInstanceOf(Error);
  });

  it("reports a failed read of the window its lines came from", () => {
    const { result, rerender } = renderHook(() =>
      useLogHistory("srv-x", EMPTY_LOG_FILTERS, WINDOW, "1h"),
    );
    expect(messages(result.current.lines)).toEqual(["b", "c"]);

    failWith(codedGraphQLError("QUERY_TIMEOUT"));
    rerender();
    expect(result.current.error).toBeInstanceOf(Error);
  });

  it("keeps a Live tail's lines when its slid window's read fails, until the window has passed them", () => {
    const { result, rerender } = renderHook(
      ({ window }) => useLogHistory("srv-x", EMPTY_LOG_FILTERS, window, "live"),
      { initialProps: { window: WINDOW } },
    );
    expect(messages(result.current.lines)).toEqual(["b", "c"]);

    failWith(new Error("network"));
    rerender({
      window: {
        startTime: "2026-09-26T00:01:00Z",
        endTime: "2026-09-26T01:01:00Z",
      },
    });
    expect(messages(result.current.lines)).toEqual(["b", "c"]);
    expect(result.current.error).toBeUndefined();

    rerender({
      window: {
        startTime: "2026-09-26T00:52:00Z",
        endTime: "2026-09-26T01:52:00Z",
      },
    });
    expect(result.current.lines).toEqual([]);
    expect(result.current.error).toBeInstanceOf(Error);
  });
});

// The Logs tab explains a missing durable store instead of erroring: it reads
// bex-api's code, never the refusal's wording (w5/m128).
describe("useLogHistory without a durable log store", () => {
  const failWith = (error: Error) =>
    mockUseQuery.mockImplementation(() => ({
      data: undefined,
      loading: false,
      error,
    }));

  it("reports the store missing from LOG_STORE_UNAVAILABLE", () => {
    failWith(codedGraphQLError("LOG_STORE_UNAVAILABLE"));
    const { result } = renderHook(() =>
      useLogHistory("srv-x", EMPTY_LOG_FILTERS, WINDOW),
    );
    expect(result.current.storeUnavailable).toBe(true);
  });

  it("does not read the store's absence from the wording", () => {
    failWith(
      uncodedGraphQLError(
        "request logs and structured log filters require the durable log store",
      ),
    );
    const { result } = renderHook(() =>
      useLogHistory("srv-x", EMPTY_LOG_FILTERS, WINDOW),
    );
    expect(result.current.storeUnavailable).toBe(false);
    expect(result.current.error).toBeInstanceOf(Error);
  });
});
