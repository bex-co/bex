import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  canHoldQueue,
  useAgentSessionQueue,
} from "@/features/agent-sessions/hooks/use-agent-session-queue";
import type { AgentSessionPhase } from "@/features/agent-sessions/types";
import { AgentSessionDocument } from "@/graphql/definitions";
import { agentSessionView } from "@/test/mocks/agent-session";

// The live session poll shares the queue. A settled queue can still drain.

const refetch = vi.fn(async () => undefined);
const startPolling = vi.fn();
const stopPolling = vi.fn();
const queryOptions = vi.fn();
let data: unknown;

const query = vi.fn(async (_options: unknown) => undefined);

vi.mock("@apollo/client/react", () => ({
  useQuery: (_doc: unknown, options: unknown) => {
    queryOptions(options);
    return { data, refetch, startPolling, stopPolling };
  },
  useApolloClient: () => ({ query }),
}));

const queued = (id: string, position: number) => ({
  __typename: "AgentSessionQueuedMessage",
  id,
  sessionId: "as-1",
  position,
  prompt: `prompt ${id}`,
  author: "alice",
  attachmentIds: null,
  blockedReason: null,
  createdAt: null,
});

const queueData = (...ids: string[]) => ({
  agentSession: {
    id: "as-1",
    pendingMessages: ids.length,
    queuedMessages: ids.map((id, i) => queued(id, i + 1)),
  },
});

const session = (phase: AgentSessionPhase, over = {}) =>
  agentSessionView({ phase, ...over });

beforeEach(() => {
  refetch.mockClear();
  query.mockClear();
  startPolling.mockClear();
  stopPolling.mockClear();
  queryOptions.mockClear();
  data = undefined;
});

describe("useAgentSessionQueue", () => {
  it("maps the cached queue, next first", () => {
    data = queueData("aqm-1", "aqm-2");
    const { result } = renderHook(() =>
      useAgentSessionQueue(session("running")),
    );
    expect(result.current.map((m) => [m.id, m.position])).toEqual([
      ["aqm-1", 1],
      ["aqm-2", 2],
    ]);
  });

  it("is empty before the read lands", () => {
    const { result } = renderHook(() =>
      useAgentSessionQueue(session("running")),
    );
    expect(result.current).toEqual([]);
  });

  it("reads the live queue from the detail poll", () => {
    renderHook(() => useAgentSessionQueue(session("running", { id: "as-9" })));
    expect(queryOptions).toHaveBeenLastCalledWith(
      expect.objectContaining({
        variables: { id: "as-9" },
        fetchPolicy: "cache-first",
        skip: false,
      }),
    );
  });

  it("avoids a second live queue poll", () => {
    renderHook(() => useAgentSessionQueue(session("running")));
    expect(startPolling).not.toHaveBeenCalled();
  });

  it("keeps polling an idle session while messages wait, then stops", () => {
    data = queueData("aqm-1");
    const { rerender } = renderHook(() =>
      useAgentSessionQueue(session("completed")),
    );
    expect(startPolling).toHaveBeenLastCalledWith(5000);

    data = queueData();
    rerender();
    expect(stopPolling).toHaveBeenCalled();
  });

  it.each(["completed", "failed"] as const)(
    "keeps an empty %s queue local",
    (phase) => {
      renderHook(() => useAgentSessionQueue(session(phase)));
      expect(queryOptions).toHaveBeenLastCalledWith(
        expect.objectContaining({ fetchPolicy: "cache-only" }),
      );
      expect(startPolling).not.toHaveBeenCalled();
      expect(stopPolling).not.toHaveBeenCalled();
    },
  );

  it("reads a settled pending queue even before messages enter the cache", () => {
    renderHook(() =>
      useAgentSessionQueue(session("completed", { pendingMessages: 1 })),
    );
    expect(queryOptions).toHaveBeenLastCalledWith(
      expect.objectContaining({ fetchPolicy: "cache-first", skip: false }),
    );
    expect(startPolling).toHaveBeenCalledWith(5000);
  });

  // A settled session is read every 25 s; without this the page said
  // "Completed" for up to that long after the dispatcher started the next turn.
  it("reads the session again when a message leaves a settled session's queue", () => {
    data = queueData("aqm-1", "aqm-2");
    const { rerender } = renderHook(() =>
      useAgentSessionQueue(session("completed")),
    );
    expect(query).not.toHaveBeenCalled();

    data = queueData("aqm-2");
    rerender();
    expect(query).toHaveBeenCalledTimes(1);
    expect(query).toHaveBeenLastCalledWith({
      query: AgentSessionDocument,
      variables: { id: "as-1" },
      fetchPolicy: "network-only",
    });

    // Nothing left the queue: no further read.
    rerender();
    expect(query).toHaveBeenCalledTimes(1);
  });

  it("does not read the session again when the queue loads or grows", () => {
    const { rerender } = renderHook(() =>
      useAgentSessionQueue(session("completed")),
    );
    data = queueData("aqm-1");
    rerender();
    data = queueData("aqm-1", "aqm-2");
    rerender();
    expect(query).not.toHaveBeenCalled();
  });

  it("leaves a running session to its own fast read when a message leaves", () => {
    data = queueData("aqm-1");
    const { rerender } = renderHook(() =>
      useAgentSessionQueue(session("running")),
    );
    data = queueData();
    rerender();
    expect(query).not.toHaveBeenCalled();
  });

  it.each(["canceling", "canceled"] as const)(
    "does not read a %s session's queue: cancel clears it",
    (phase) => {
      data = queueData("aqm-1");
      const { result } = renderHook(() => useAgentSessionQueue(session(phase)));
      expect(queryOptions).toHaveBeenLastCalledWith(
        expect.objectContaining({ skip: true }),
      );
      expect(result.current).toEqual([]);
      expect(startPolling).not.toHaveBeenCalled();
    },
  );

  it("does not read an archived session's queue", () => {
    renderHook(() =>
      useAgentSessionQueue(
        session("completed", {
          archivedAt: "2026-11-14T00:00:00Z",
          isArchived: true,
        }),
      ),
    );
    expect(queryOptions).toHaveBeenLastCalledWith(
      expect.objectContaining({ skip: true }),
    );
  });
});

describe("canHoldQueue", () => {
  it.each([
    ["creating", true],
    ["running", true],
    ["resuming", true],
    ["redispatching", true],
    ["completed", true],
    ["failed", true],
    ["canceling", false],
    ["canceled", false],
  ] as const)("%s -> %s", (phase, expected) => {
    expect(canHoldQueue({ phase, isArchived: false })).toBe(expected);
  });
});
