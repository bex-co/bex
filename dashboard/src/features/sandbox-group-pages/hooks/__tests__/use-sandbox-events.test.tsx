import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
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
