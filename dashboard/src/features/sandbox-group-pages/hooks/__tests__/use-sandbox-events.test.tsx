import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { finalize } from "rxjs";
import { MockLink } from "@apollo/client/testing";
import { SandboxEventsDocument } from "@/graphql/definitions";
import { useSandboxEvents } from "../use-group-pages";

const SANDBOX = "sbx-0000000000000000000a";
const OWNER = "tea-a";
const VARIABLES = { sandboxId: SANDBOX, ownerId: OWNER, limit: 50 };

function lifecycle(id: string, type: string, timestamp: string) {
  return {
    __typename: "SandboxLifecycleEvent",
    id,
    timestamp,
    outcome: "SUCCESS",
    label: type,
    lifecycleType: type,
    trigger: "DASHBOARD",
    userEmail: null,
    user: null,
    apiKeyId: null,
    creationSource: null,
    resumed: false,
  };
}

const CREATED = lifecycle("evt-1", "CREATED", "2026-11-26T10:00:00Z");
const TERMINATED = lifecycle("evt-2", "TERMINATED", "2026-11-26T10:05:00Z");

function answer(events: unknown[], hasMore = false, variables = VARIABLES) {
  return {
    request: { query: SandboxEventsDocument, variables },
    result: { data: { sandboxEvents: { hasMore, events } } },
  };
}

describe("useSandboxEvents (w1/m658 t009)", () => {
  // On production the Terminated event stayed missing until a reload: the
  // newest page polls only while the sandbox runs, so the poll stopped with
  // the status change that the event records.
  it("reads the newest page again when the sandbox's status changes", async () => {
    const client = new ApolloClient({
      cache: new InMemoryCache(),
      link: new MockLink([answer([CREATED]), answer([TERMINATED, CREATED])]),
    });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    );
    const { result, rerender } = renderHook(
      ({ status }: { status: string }) =>
        useSandboxEvents(SANDBOX, OWNER, status),
      { wrapper, initialProps: { status: "running" } },
    );
    await waitFor(() =>
      expect(result.current.events.map((e) => e.id)).toEqual(["evt-1"]),
    );

    rerender({ status: "terminated" });
    await waitFor(() =>
      expect(result.current.events.map((e) => e.id)).toEqual([
        "evt-2",
        "evt-1",
      ]),
    );
  });

  // w8-routine/m996: the Events panel asks on every scroll near its top,
  // and bex polls the newest page where Render's drawer merges live events.
  it("reads the page before the oldest event one at a time, and keeps it under a newer event", async () => {
    const at = (n: number) =>
      lifecycle(`evt-${n}`, "READY", `2026-11-26T10:00:0${n}Z`);
    const client = new ApolloClient({
      cache: new InMemoryCache(),
      link: new MockLink([
        answer([at(3), at(2)], true),
        answer([at(1)], false, {
          ...VARIABLES,
          before: at(2).timestamp,
          beforeId: "evt-2",
        } as typeof VARIABLES),
        answer([at(4), at(3)], true),
      ]),
    });
    const query = vi.spyOn(client, "query");
    const wrapper = ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    );
    const { result, rerender } = renderHook(
      ({ status }: { status: string }) =>
        useSandboxEvents(SANDBOX, OWNER, status),
      { wrapper, initialProps: { status: "running" } },
    );
    await waitFor(() => expect(result.current.hasMore).toBe(true));

    let landed: (boolean | undefined)[] = [];
    await act(async () => {
      const first = result.current.loadEarlier();
      const second = await result.current.loadEarlier();
      landed = [await first, second];
    });
    // The second was not asked: the first was loading.
    expect(landed).toEqual([true, undefined]);
    expect(query).toHaveBeenCalledTimes(1);
    expect(result.current.events.map((e) => e.id)).toEqual([
      "evt-3",
      "evt-2",
      "evt-1",
    ]);
    expect(result.current.hasMore).toBe(false);

    // A newer event moves the newest page's oldest row up to evt-3.
    rerender({ status: "suspended" });
    await waitFor(() =>
      expect(result.current.events.map((e) => e.id)).toEqual([
        "evt-4",
        "evt-3",
        "evt-2",
        "evt-1",
      ]),
    );
  });

  // w8-routine/514: the panel sizes its pages as Render's does, and learns
  // from a failed one not to ask again on its own.
  it("reads as many earlier events as the panel asks for, and says when the read failed", async () => {
    const at = (n: number) =>
      lifecycle(`evt-${n}`, "READY", `2026-11-26T10:00:0${n}Z`);
    const earlier = {
      ...VARIABLES,
      before: at(2).timestamp,
      beforeId: "evt-2",
      limit: 150,
    } as typeof VARIABLES;
    const client = new ApolloClient({
      cache: new InMemoryCache(),
      link: new MockLink([
        answer([at(3), at(2)], true),
        {
          request: { query: SandboxEventsDocument, variables: earlier },
          error: new Error("down"),
        },
        answer([at(1)], false, earlier),
      ]),
    });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    );
    const { result } = renderHook(
      () => useSandboxEvents(SANDBOX, OWNER, "terminated"),
      { wrapper },
    );
    await waitFor(() => expect(result.current.hasMore).toBe(true));

    let landed: boolean | undefined;
    await act(async () => {
      landed = await result.current.loadEarlier(150);
    });
    expect(landed).toBe(false);
    expect(result.current.events.map((e) => e.id)).toEqual(["evt-3", "evt-2"]);

    await act(async () => {
      landed = await result.current.loadEarlier(150);
    });
    expect(landed).toBe(true);
    expect(result.current.events.map((e) => e.id)).toEqual([
      "evt-3",
      "evt-2",
      "evt-1",
    ]);
  });
});

// w8-routine/519: Render's list keeps as many events as it loaded, its
// oldest dropped as newer ones arrive (`lC`); bex polls the newest page,
// and the cache answers a page with no news with the rows it held.
describe("useSandboxEvents' list cap (w8-routine/519)", () => {
  const at = (n: number) =>
    lifecycle(
      `evt-${n}`,
      "READY",
      new Date(Date.parse("2026-11-26T10:00:00Z") + n * 1000).toISOString(),
    );
  const range = (from: number, to: number) =>
    Array.from({ length: from - to + 1 }, (_, i) => at(from - i));
  const before = (n: number) =>
    ({
      ...VARIABLES,
      before: at(n).timestamp,
      beforeId: `evt-${n}`,
    }) as typeof VARIABLES;

  /** The hook over bex-api's `answers`, in order; each change of status
   *  reads the newest page again. */
  function renderEvents(answers: ReturnType<typeof answer>[]) {
    const reads = { done: 0 };
    const client = new ApolloClient({
      cache: new InMemoryCache(),
      link: new ApolloLink((operation, forward) =>
        forward(operation).pipe(finalize(() => (reads.done += 1))),
      ).concat(new MockLink(answers)),
    });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <ApolloProvider client={client}>{children}</ApolloProvider>
    );
    const { result, rerender } = renderHook(
      ({ status }: { status: string }) =>
        useSandboxEvents(SANDBOX, OWNER, status),
      { wrapper, initialProps: { status: "suspended" } },
    );
    let status = 0;
    const statuses = ["terminated", "errored", "suspended"];
    return {
      reads,
      /** How many events show, the newest and oldest, and hasMore. */
      shown: () => {
        const ids = result.current.events.map((e) => Number(e.id.slice(4)));
        return [ids.length, ids[0], ids.at(-1), result.current.hasMore];
      },
      loadEarlier: () =>
        act(async () => {
          await result.current.loadEarlier();
        }),
      readNewest: () =>
        rerender({ status: statuses[status++ % statuses.length] }),
    };
  }

  it("keeps as many events as it loaded as newer ones arrive, and no fewer on a read with no news", async () => {
    const events = renderEvents([
      answer(range(100, 51), true),
      answer(range(50, 1), false, before(51)),
      answer(range(101, 52), true),
      answer([at(1)], false, before(2)),
      answer(range(101, 52), true),
      answer(range(102, 53), true),
    ]);
    await waitFor(() => expect(events.shown()).toEqual([50, 100, 51, true]));
    await events.loadEarlier();
    expect(events.shown()).toEqual([100, 100, 1, false]);

    // A newer event: the list keeps its 100, evt-1 dropped.
    events.readNewest();
    await waitFor(() => expect(events.shown()).toEqual([100, 101, 2, true]));
    // The page that lands next after a cut does not raise the count ...
    await events.loadEarlier();
    expect(events.shown()).toEqual([101, 101, 1, false]);
    // ... which a read with no news leaves as it is ...
    events.readNewest();
    await waitFor(() => expect(events.reads.done).toBe(5));
    await act(async () => {});
    expect(events.shown()).toEqual([101, 101, 1, false]);
    // ... and the next newer event cuts to.
    events.readNewest();
    await waitFor(() => expect(events.shown()).toEqual([100, 102, 3, true]));
  });

  it("keeps the newest 50 when a newer event came before any earlier page landed", async () => {
    const events = renderEvents([
      answer(range(100, 51), true),
      answer(range(101, 52), true),
      answer(range(51, 2), true, before(52)),
      answer(range(102, 53), true),
    ]);
    await waitFor(() => expect(events.shown()).toEqual([50, 100, 51, true]));
    events.readNewest();
    await waitFor(() => expect(events.shown()).toEqual([50, 101, 52, true]));
    await events.loadEarlier();
    expect(events.shown()).toEqual([100, 101, 2, true]);

    // The panel opened on 50 events, and a newer event cut them before the
    // page landed: the page left the count at 50.
    events.readNewest();
    await waitFor(() => expect(events.shown()).toEqual([50, 102, 53, true]));
  });
});
