import type { ReactNode } from "react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useServiceWindowEvents } from "@/features/events/hooks/use-service-window-events";
import { useDatabaseEvents } from "@/features/metrics/hooks/use-database-events";

const WINDOW = {
  startTime: "2026-12-10T00:00:00.000Z",
  endTime: "2026-12-10T12:00:00.000Z",
  windowKey: "12h",
};

const event = (id: string, timestamp: string, cursor?: string) => ({
  __typename: "ServiceEvent",
  id,
  type: "postgres_restarted",
  timestamp,
  details: null,
  ...(cursor ? { cursor } : {}),
});

/** A client whose link answers each request with `answer`, and what it sent. */
function serve(
  answer: (variables: Record<string, unknown>) => Record<string, unknown>,
) {
  const sent: Record<string, unknown>[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable((observer) => {
          sent.push({ ...operation.variables });
          void Promise.resolve().then(() => {
            observer.next({ data: answer(operation.variables) });
            observer.complete();
          });
        }),
    ),
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return { client, sent, wrapper };
}

const databasePage = (
  events: ReturnType<typeof event>[],
  cursor: string | null = null,
) => ({
  databaseEvents: {
    __typename: "DatabaseEventsPage",
    cursor,
    hasMore: cursor !== null,
    events,
  },
});

describe("useDatabaseEvents", () => {
  it("reads the picked types newest first, then each page before the last one's cursor, outside the cache", async () => {
    const { client, sent, wrapper } = serve(({ before }) =>
      before === WINDOW.endTime
        ? databasePage(
            [
              event("evt-3", "2026-12-10T11:00:00Z"),
              event("evt-2", "2026-12-10T10:00:00Z"),
            ],
            "2026-12-10T10:00:00.5Z",
          )
        : databasePage([
            event("evt-2", "2026-12-10T10:00:00Z"),
            event("evt-1", "2026-12-10T09:00:00Z"),
          ]),
    );
    const { result } = renderHook(
      () =>
        useDatabaseEvents("dpg-abc", {
          ...WINDOW,
          include: ["postgres_restarted"],
        }),
      { wrapper },
    );
    expect(result.current).toMatchObject({ loading: true, settled: false });
    await waitFor(() => expect(result.current.settled).toBe(true));
    expect(result.current.events.map((e) => e.id)).toEqual([
      "evt-3",
      "evt-2",
      "evt-1",
    ]);
    const request = {
      databaseId: "dpg-abc",
      after: WINDOW.startTime,
      limit: 100,
      include: ["postgres_restarted"],
    };
    expect(sent).toEqual([
      { ...request, before: WINDOW.endTime },
      { ...request, before: "2026-12-10T10:00:00.5Z" },
    ]);
    expect(client.cache.extract()).toEqual({});
  });

  it("starts another pick with nothing, and drops the page in flight for the one it left", async () => {
    const { result, rerender } = (() => {
      const { wrapper } = serve(({ include }) =>
        databasePage([
          event(String((include as string[])[0]), "2026-12-10T10:00:00Z"),
        ]),
      );
      return renderHook(
        ({ include }: { include: string[] }) =>
          useDatabaseEvents("dpg-abc", { ...WINDOW, include }),
        { wrapper, initialProps: { include: ["postgres_restarted"] } },
      );
    })();
    rerender({ include: ["plan_changed"] });
    expect(result.current).toMatchObject({ events: [], loading: true });
    await waitFor(() => expect(result.current.settled).toBe(true));
    expect(result.current.events.map((e) => e.id)).toEqual(["plan_changed"]);
  });

  it("reads nothing when skipped", () => {
    const { sent, wrapper } = serve(() => databasePage([]));
    const { result } = renderHook(
      () => useDatabaseEvents("red-abc", { ...WINDOW, skip: true }),
      { wrapper },
    );
    expect(result.current).toEqual({
      events: [],
      loading: false,
      settled: true,
    });
    expect(sent).toEqual([]);
  });
});

describe("useServiceWindowEvents", () => {
  it("pages by the last event's cursor while a page is full, with the type filter", async () => {
    const at = (i: number) =>
      new Date(Date.parse(WINDOW.endTime) - i * 60_000).toISOString();
    const { client, sent, wrapper } = serve(({ cursor }) => ({
      serviceEvents: cursor
        ? [event("evt-100", at(100), "c-100")]
        : Array.from({ length: 100 }, (_, i) =>
            event(`evt-${i}`, at(i), `c-${i}`),
          ),
    }));
    const { result } = renderHook(
      () =>
        useServiceWindowEvents("srv-web", { ...WINDOW, type: "deploy_ended" }),
      { wrapper },
    );
    await waitFor(() => expect(result.current.settled).toBe(true));
    expect(result.current.events).toHaveLength(101);
    expect(sent.map((v) => [v.type, v.limit, v.cursor])).toEqual([
      ["deploy_ended", 100, undefined],
      ["deploy_ended", 100, "c-99"],
    ]);
    expect(client.cache.extract()).toEqual({});
  });
});
