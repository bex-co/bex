import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

import { useDatabaseEvents } from "@/features/metrics/hooks/use-database-events";
import type { DatabaseEventsQuery } from "@/graphql/definitions";

type Page = DatabaseEventsQuery["databaseEvents"];

function event(id: string, timestamp: string): Page["events"][number] {
  return {
    __typename: "ServiceEvent",
    id,
    type: "postgres_restarted",
    timestamp,
    details: null,
  };
}

function page(
  events: Page["events"],
  hasMore: boolean,
  cursor: string | null = null,
): { databaseEvents: Page } {
  return {
    databaseEvents: {
      __typename: "DatabaseEventsPage",
      cursor,
      hasMore,
      events,
    },
  };
}

const window = {
  startTime: "2026-12-10T00:00:00.000Z",
  endTime: "2026-12-10T12:00:00.000Z",
};

/** useQuery's answer, its data replaced by each fetchMore's updateQuery. */
function serve(
  first: { databaseEvents: Page },
  more: { databaseEvents: Page }[],
) {
  let data = first;
  const fetchMore = vi.fn(
    async ({
      updateQuery,
    }: {
      updateQuery: (
        previous: typeof data,
        input: { fetchMoreResult: typeof data },
      ) => typeof data;
    }) => {
      const next = more.shift();
      if (!next) throw new Error("no page left");
      data = updateQuery(data, { fetchMoreResult: next });
      return { data: next };
    },
  );
  mockUseQuery.mockImplementation(() => ({
    data,
    loading: false,
    error: undefined,
    fetchMore,
  }));
  return fetchMore;
}

beforeEach(() => {
  mockUseQuery.mockReset();
});

describe("useDatabaseEvents", () => {
  it("reads the window newest first, then each page before the last one's cursor, dropping the ids it repeats", async () => {
    const fetchMore = serve(
      page(
        [
          event("evt-3", "2026-12-10T11:00:00Z"),
          event("evt-2", "2026-12-10T10:00:00Z"),
        ],
        true,
        "2026-12-10T10:00:00.5Z",
      ),
      [
        page(
          [
            event("evt-2", "2026-12-10T10:00:00Z"),
            event("evt-1", "2026-12-10T09:00:00Z"),
          ],
          false,
        ),
      ],
    );

    const { result, rerender } = renderHook(() =>
      useDatabaseEvents("dpg-abc", window),
    );
    await waitFor(() => expect(fetchMore).toHaveBeenCalledTimes(1));
    rerender();

    const [, options] = mockUseQuery.mock.calls[0] as [
      unknown,
      { variables: Record<string, unknown>; skip: boolean },
    ];
    expect(options.variables).toEqual({
      databaseId: "dpg-abc",
      after: window.startTime,
      before: window.endTime,
      limit: 100,
    });
    expect(fetchMore).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: { before: "2026-12-10T10:00:00.5Z" },
      }),
    );
    expect(result.current.events.map((e) => e.id)).toEqual([
      "evt-3",
      "evt-2",
      "evt-1",
    ]);
    rerender();
    expect(fetchMore).toHaveBeenCalledTimes(1);
  });

  it("ends the read on a page that adds no event, whatever it says is left", async () => {
    const repeated = event("evt-1", "2026-12-10T09:00:00Z");
    const fetchMore = serve(page([repeated], true, "2026-12-10T09:00:00Z"), [
      page([repeated], true, "2026-12-10T09:00:00Z"),
    ]);

    const { result, rerender } = renderHook(() =>
      useDatabaseEvents("dpg-abc", window),
    );
    await waitFor(() => expect(fetchMore).toHaveBeenCalledTimes(1));
    rerender();
    rerender();

    expect(fetchMore).toHaveBeenCalledTimes(1);
    expect(result.current.events.map((e) => e.id)).toEqual(["evt-1"]);
  });

  it("reads the types include names, and says the read settled once every page is in", async () => {
    const fetchMore = serve(
      page(
        [event("evt-2", "2026-12-10T10:00:00Z")],
        true,
        "2026-12-10T10:00:00Z",
      ),
      [page([event("evt-1", "2026-12-10T09:00:00Z")], false)],
    );

    const { result, rerender } = renderHook(() =>
      useDatabaseEvents("dpg-abc", {
        ...window,
        include: ["postgres_restarted"],
      }),
    );
    const [, options] = mockUseQuery.mock.calls[0] as [
      unknown,
      { variables: Record<string, unknown> },
    ];
    expect(options.variables.include).toEqual(["postgres_restarted"]);
    // A page is left: older events are not loaded yet.
    expect(result.current.settled).toBe(false);
    expect(result.current.loadedFrom).toBe(Date.parse("2026-12-10T10:00:00Z"));

    await waitFor(() => expect(fetchMore).toHaveBeenCalledTimes(1));
    rerender();
    expect(result.current.settled).toBe(true);
    expect(result.current.loadedFrom).toBeUndefined();
  });

  it("drops a page in flight for a pick the panel has left", async () => {
    let resolvePage: (() => void) | undefined;
    let data = page(
      [event("evt-2", "2026-12-10T10:00:00Z")],
      true,
      "2026-12-10T10:00:00Z",
    );
    const fetchMore = vi.fn(
      ({
        updateQuery,
      }: {
        updateQuery: (
          previous: typeof data,
          input: { fetchMoreResult: typeof data },
        ) => typeof data;
      }) =>
        new Promise<void>((resolve) => {
          resolvePage = () => {
            data = updateQuery(data, {
              fetchMoreResult: page(
                [event("evt-old", "2026-12-10T09:00:00Z")],
                false,
              ),
            });
            resolve();
          };
        }),
    );
    // Apollo answers each pick's read apart: the new one has nothing yet.
    mockUseQuery.mockImplementation(
      (
        _document: unknown,
        { variables }: { variables: { include?: string[] } },
      ) =>
        variables.include?.[0] === "postgres_restarted"
          ? { data, loading: false, error: undefined, fetchMore }
          : { data: undefined, loading: true, error: undefined, fetchMore },
    );

    const { result, rerender } = renderHook(
      ({ include }: { include?: string[] }) =>
        useDatabaseEvents("dpg-abc", { ...window, include }),
      { initialProps: { include: ["postgres_restarted"] } },
    );
    await waitFor(() => expect(fetchMore).toHaveBeenCalledTimes(1));
    // The pick changes while the older page is on its way.
    rerender({ include: ["plan_changed"] });
    expect(result.current).toMatchObject({
      events: [],
      loading: true,
      settled: false,
    });
    resolvePage?.();
    rerender({ include: ["postgres_restarted"] });

    expect(result.current.events.map((e) => e.id)).toEqual(["evt-2"]);
  });

  it("stops at Render's 2,000 events and says where the loaded ones start", () => {
    const many = Array.from({ length: 2000 }, (_, i) =>
      event(
        `evt-${i}`,
        new Date(Date.parse(window.endTime) - i * 1000).toISOString(),
      ),
    );
    const fetchMore = serve(page(many, true, "2026-12-10T00:00:01Z"), []);

    const { result } = renderHook(() => useDatabaseEvents("dpg-abc", window));

    expect(fetchMore).not.toHaveBeenCalled();
    expect(result.current.settled).toBe(true);
    expect(result.current.loadedFrom).toBe(Date.parse(many[1999].timestamp!));
  });

  it("reads nothing when skipped", () => {
    serve(page([event("evt-1", "2026-12-10T09:00:00Z")], true, "x"), []);

    const { result } = renderHook(() =>
      useDatabaseEvents("red-abc", { ...window, skip: true }),
    );

    const [, options] = mockUseQuery.mock.calls[0] as [
      unknown,
      { skip: boolean },
    ];
    expect(options.skip).toBe(true);
    expect(result.current.events).toEqual([]);
    expect(result.current).toMatchObject({ loading: false, settled: true });
    expect(result.current.loadedFrom).toBeUndefined();
  });
});
