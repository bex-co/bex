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
  });
});
