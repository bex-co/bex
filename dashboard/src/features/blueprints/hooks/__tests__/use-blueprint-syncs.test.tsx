import { GraphQLError } from "graphql";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { stubWatches, Watch } from "./blueprint-watch";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { MockLink } from "@apollo/client/testing";
import { BlueprintSyncsDocument } from "@/graphql/definitions";
import {
  BLUEPRINT_SYNCS_PAGE_SIZE,
  useBlueprintSyncs,
} from "../use-blueprint-syncs";

const ID = "exs-db136288mmqc73d4hpug";

function syncs(from: number, count: number) {
  return Array.from({ length: count }, (_, i) => ({
    __typename: "BlueprintSync",
    id: `exe-${String(from - i).padStart(3, "0")}`,
    commitId: "0123456789abcdef",
    commitMessage: "msg",
    state: "success",
    startedAt: "2026-11-26T10:00:00Z",
    completedAt: "2026-11-26T10:01:00Z",
    errorMessage: null,
    note: null,
    failureReason: "",
  }));
}

// w3/m678: Syncs reads its first page, then older ones past the last sync
// shown, as Render's list loads more; the page after the last full one ends
// the list.
describe("useBlueprintSyncs", () => {
  it("appends older pages past the last sync shown", async () => {
    const first = syncs(40, BLUEPRINT_SYNCS_PAGE_SIZE);
    const { result } = renderHistory([
      page(first),
      page(syncs(20, 5), first.at(-1)!.id),
    ]);
    await waitFor(() =>
      expect(result.current.syncs).toHaveLength(BLUEPRINT_SYNCS_PAGE_SIZE),
    );
    expect(result.current.hasMore).toBe(true);

    act(() => result.current.loadMore());
    await waitFor(() =>
      expect(result.current.syncs).toHaveLength(BLUEPRINT_SYNCS_PAGE_SIZE + 5),
    );
    expect(result.current.syncs.at(-1)?.id).toBe("exe-016");
    expect(result.current.hasMore).toBe(false);
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
function page(
  rows: ReturnType<typeof syncs>,
  cursor?: string,
  ownerId?: string,
  delay = 5,
) {
  return {
    request: {
      query: BlueprintSyncsDocument,
      variables: {
        id: ID,
        limit: BLUEPRINT_SYNCS_PAGE_SIZE,
        ...(cursor ? { cursor } : {}),
        ...(ownerId ? { ownerId } : {}),
      },
    },
    delay,
    result: { data: { blueprintSyncs: rows } },
  };
}
function renderHistory(pages: MockLink.MockedResponse[], owner?: string) {
  const client = new ApolloClient({
    link: new MockLink(pages),
    cache: new InMemoryCache(),
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return renderHook((owner?: string) => useBlueprintSyncs(ID, owner), {
    wrapper,
    initialProps: owner,
  });
}

it("preserves two pages and their cursor through a remote plan, approval and reconnect", async () => {
  const watches = stubWatches();
  const plan = syncs(43, 20);
  plan[0]!.state = "created";
  const running = syncs(43, 20);
  running[0]!.state = "running";
  const { result, unmount } = renderHistory([
    page(syncs(42, 20)),
    page(syncs(22, 20), "exe-023"),
    page(plan),
    page(running),
    page(syncs(43, 20)),
    page(syncs(2, 2), "exe-003"),
  ]);
  await waitFor(() => expect(result.current.syncs).toHaveLength(20));
  act(() => result.current.loadMore());
  await waitFor(() => expect(result.current.syncs).toHaveLength(40));
  expect(watches).toHaveLength(1);
  const watch = watches[0]!;
  for (const state of ["created", "running", "success"]) {
    act(() => {
      if (state === "success") {
        watch.readyState = 0;
        watch.onerror?.();
        watch.readyState = 1;
      }
      watch.onmessage?.();
    });
    await waitFor(() => expect(result.current.syncs[0]?.state).toBe(state));
    expect(result.current.syncs.map((row) => row.id)).toEqual(
      syncs(43, 41).map((row) => row.id),
    );
  }
  act(() => result.current.loadMore());
  await waitFor(() => expect(result.current.hasMore).toBe(false));
  expect(result.current.syncs.map((row) => row.id)).toEqual(
    syncs(43, 43).map((row) => row.id),
  );
  unmount();
  expect(watch.close).toHaveBeenCalled();
});

it("fills a gap larger than a page after missing changes", async () => {
  const watches = stubWatches();
  const { result } = renderHistory([
    page(syncs(21, 20)),
    page(syncs(1, 1), "exe-002"),
    page(syncs(46, 20)),
    page(syncs(26, 20), "exe-027"),
    page(syncs(6, 6), "exe-007"),
  ]);
  await waitFor(() => expect(result.current.syncs).toHaveLength(20));
  act(() => result.current.loadMore());
  await waitFor(() => expect(result.current.syncs).toHaveLength(21));
  act(() => watches[0]!.onmessage?.());
  await waitFor(() => expect(result.current.syncs).toHaveLength(46));
  expect(result.current.syncs.map((row) => row.id)).toEqual(
    syncs(46, 46).map((row) => row.id),
  );
  expect(result.current.hasMore).toBe(false);
});

it("isolates old workspace pages and queued callbacks", async () => {
  const watches = stubWatches();
  const { result, rerender } = renderHistory(
    [
      page(syncs(30, 20), undefined, "one"),
      page(syncs(10, 10), "exe-011", "one", 100),
      page(syncs(50, 1), undefined, "two"),
    ],
    "one",
  );
  await waitFor(() => expect(result.current.syncs).toHaveLength(20));
  expect(watches[0]?.url).toContain("ownerId=one");
  const late = watches[0]!.onmessage;
  act(() => result.current.loadMore());
  rerender("two");
  await waitFor(() => expect(result.current.syncs[0]?.id).toBe("exe-050"));
  expect(watches[0]?.close).toHaveBeenCalled();
  expect(watches.at(-1)?.url).toContain("ownerId=two");
  act(() => late?.());
  await act(() => new Promise((resolve) => setTimeout(resolve, 150)));
  expect(result.current.syncs).toHaveLength(1);
  expect(result.current.error).toBeUndefined();
});

it("keeps an in-flight older page when arrivals displace its cursor from the head", async () => {
  const watches = stubWatches();
  const { result } = renderHistory([
    page(syncs(35, 20)),
    page(syncs(15, 15), "exe-016", undefined, 130),
    page(syncs(36, 20)),
  ]);
  await waitFor(() => expect(result.current.syncs).toHaveLength(20));
  act(() => result.current.loadMore());
  act(() => watches[0]!.onmessage?.());
  await waitFor(() => expect(result.current.syncs[0]?.id).toBe("exe-036"));
  await waitFor(() => expect(result.current.hasMore).toBe(false));
  expect(result.current.syncs.map((row) => row.id)).toEqual(
    syncs(36, 36).map((row) => row.id),
  );
});

it.each(["transport", "GraphQL"])(
  "keeps loaded pages across a transient %s failure",
  async (failure) => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const watches = stubWatches();
    const initial = page(syncs(22, 20));
    const offline =
      failure === "GraphQL"
        ? {
            request: initial.request,
            result: {
              data: { blueprintSyncs: null },
              errors: [new GraphQLError("temporary")],
            },
          }
        : {
            request: initial.request,
            error: new Error("disconnected"),
          };
    const { result } = renderHistory([
      initial,
      page(syncs(2, 2), "exe-003"),
      offline,
      page(syncs(23, 20)),
    ]);
    await waitFor(() => expect(result.current.syncs).toHaveLength(20));
    act(() => result.current.loadMore());
    await waitFor(() => expect(result.current.syncs).toHaveLength(22));
    act(() => watches[0]!.onmessage?.());
    await waitFor(() => expect(result.current.error).toBeDefined());
    await act(() => vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS));
    await waitFor(() => expect(result.current.syncs[0]?.id).toBe("exe-023"));
    expect(result.current.syncs.map((row) => row.id)).toEqual(
      syncs(23, 23).map((row) => row.id),
    );
  },
);

// bex-api refuses a stream past its caps (429, before any event). The history
// then reads by polling, so a sync started meanwhile still shows.
it("shows a new sync by polling when its stream is refused", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const watches = stubWatches();
  const { result } = renderHistory([
    page(syncs(20, 20)),
    page(syncs(20, 20)),
    page(syncs(21, 20)),
  ]);
  await waitFor(() => expect(result.current.syncs).toHaveLength(20));
  act(() => {
    watches[0]!.readyState = Watch.CLOSED;
    watches[0]!.onerror?.();
  });
  await act(() => vi.advanceTimersByTimeAsync(RESOURCE_POLL_INTERVAL_MS));
  await waitFor(() => expect(result.current.syncs[0]?.id).toBe("exe-021"));
  expect(result.current.error).toBeUndefined();
});
