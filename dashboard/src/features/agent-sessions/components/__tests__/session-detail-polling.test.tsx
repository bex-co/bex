import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { apolloCacheConfig } from "@/common/apollo/cache";
import {
  AgentModelSource,
  AgentSessionsDocument,
  type AgentSessionQuery,
} from "@/graphql/definitions";
import { SessionModelCost } from "@/features/agent-sessions/components/session-model-cost";
import { useAgentSession } from "@/features/agent-sessions/hooks/use-agent-session";
import { useAgentSessionQueue } from "@/features/agent-sessions/hooks/use-agent-session-queue";
import { useAgentSessionTree } from "@/features/agent-sessions/hooks/use-agent-session-tree";
import { useAgentSessionTurnMeta } from "@/features/agent-sessions/hooks/use-agent-session-turn-meta";
import { useAgentSessionTurnResult } from "@/features/agent-sessions/hooks/use-agent-session-turn-result";
import { useAgentSessionTurnSkills } from "@/features/agent-sessions/hooks/use-agent-session-turn-skills";
import { sessionTreeId } from "@/features/agent-sessions/lib/lineage";
import type { AgentSessionView } from "@/features/agent-sessions/types";
import {
  wireSessionDetail,
  wireSessionSummary,
  wireTurn,
} from "@/test/mocks/agent-session";

function Prompt({ turn }: { turn: number }) {
  const skills = useAgentSessionTurnSkills("ags-1", turn);
  return <span>{skills.get(turn)?.[0]?.name}</span>;
}

function Readers({ session }: { session: AgentSessionView }) {
  const messages = useAgentSessionQueue(session);
  const { interruptedTurns } = useAgentSessionTurnMeta(
    session.id,
    String(session.turns),
    !session.isTerminal,
  );
  const result = useAgentSessionTurnResult(session.id);
  return (
    <>
      <span>{messages[0]?.prompt}</span>
      <span>{interruptedTurns.get(1)?.retention.state}</span>
      <span>{result?.result}</span>
      {[1, 2, 3].map((turn) => (
        <Prompt key={turn} turn={turn} />
      ))}
      <SessionModelCost session={session} />
    </>
  );
}

function Detail() {
  const { session } = useAgentSession("ags-1");
  useAgentSessionTree(sessionTreeId(session));
  return session && <Readers session={session} />;
}

type Session = NonNullable<AgentSessionQuery["agentSession"]>;

function mount(over: Partial<Session> = {}) {
  const operations: string[] = [];
  const state = over.phase === "completed" ? "succeeded" : "working";
  const session = wireSessionDetail([], {
    state,
    outcome: {
      __typename: "AgentSessionOutcome",
      state,
      steerable: true,
      turn: 3,
      result: null,
      pullRequest: null,
      failureReasonCode: null,
      deliveryNote: null,
      cost: {
        __typename: "AgentSessionCost",
        modelUSD: "0.42",
        computeUSD: "0.0712",
        totalUSD: "0.4912",
      },
    },
    ...over,
  }).agentSession!;
  let revision = 0;
  function response(name: string) {
    operations.push(name);
    switch (name) {
      case "AgentSession":
      case "AgentSessionQueue":
        return { agentSession: { ...session } };
      case "AgentSessionTree":
        return {
          agentSessionTree: {
            __typename: "AgentSessionTree",
            rootSessionId: "ags-1",
            sessions: session.parentSessionId
              ? [
                  {
                    ...wireSessionSummary(session),
                    id: "ags-parent",
                    phase: "running",
                    parentSessionId: null,
                  },
                ]
              : [],
          },
        };
      case "AgentSessionTurnMeta":
        return {
          agentSessionTranscript: {
            __typename: "AgentSessionTranscriptPage",
            turns: [
              wireTurn({ turn: 1, retention: "kept" }),
              wireTurn({
                turn: 2,
                skills: [
                  {
                    __typename: "AgentSessionSkill",
                    name: "release",
                    arguments: null,
                  },
                ],
              }),
              wireTurn({
                turn: 3,
                interrupted: false,
                result: String(++revision),
                resultFinal: true,
              }),
            ],
          },
        };
      case "AgentSessionModelCost":
        return {
          agentSessionModelCost: {
            __typename: "AgentSessionModelCost",
            sessionId: session.id,
            modelSource: AgentModelSource.Platform,
            costUsd: "0.42",
            requests: 1,
            turns: [
              {
                __typename: "AgentSessionTurnModelCost",
                turn: 3,
                costUsd: "0.42",
                requests: 1,
                estimatedRequests: 0,
                inputTokens: 1234,
                outputTokens: 33,
                cacheReadTokens: 15,
                cacheWriteTokens: 8,
                models: ["example"],
              },
            ],
          },
        };
      default:
        throw new Error(name);
    }
  }
  const client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link: new ApolloLink(
      (op) =>
        new Observable<ApolloLink.Result>((observer) => {
          observer.next({ data: response(op.operationName ?? "") });
          observer.complete();
        }),
    ),
  });
  render(
    <ApolloProvider client={client}>
      <Detail />
    </ApolloProvider>,
  );
  return { operations, session, client };
}

async function tick(ms = 20) {
  await act(() => vi.advanceTimersByTimeAsync(ms));
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("session detail GraphQL traffic", () => {
  it("reads just detail and turn metadata per live tick, keeping skills, retention and results together", async () => {
    vi.useFakeTimers();
    const { operations } = mount();
    await tick();
    expect(operations).toEqual(["AgentSession", "AgentSessionTurnMeta"]);
    for (const revision of [1, 2, 3]) {
      if (revision > 1) await tick(5000);
      expect(operations.splice(0).sort()).toEqual([
        "AgentSession",
        "AgentSessionTurnMeta",
      ]);
      expect(screen.getByText("release")).toBeInTheDocument();
      expect(screen.getByText("kept")).toBeInTheDocument();
      expect(screen.getByText(String(revision))).toBeInTheDocument();
    }
  });

  it("keeps an empty settled standalone session on the detail baseline alone", async () => {
    vi.useFakeTimers();
    const { operations } = mount({ phase: "completed" });
    await tick();
    expect(operations.splice(0)).toEqual([
      "AgentSession",
      "AgentSessionTurnMeta",
    ]);
    await tick(30000);
    expect(operations).toEqual(["AgentSession"]);
  });

  it("keeps the fast detail read until it catches up with a settled sidebar row", async () => {
    vi.useFakeTimers();
    const { operations, session, client } = mount();
    await tick();
    operations.length = 0;
    session.phase = "failed";
    session.state = "failed";
    session.outcome!.state = "failed";
    session.failureReason = "setup failed";
    act(() => {
      client.cache.writeQuery({
        query: AgentSessionsDocument,
        variables: { ownerId: session.ownerId },
        data: { agentSessions: [wireSessionSummary(session)] },
      });
    });
    await tick();
    await tick(5000);
    expect(operations).toContain("AgentSession");
    operations.length = 0;
    await tick(5000);
    expect(operations).not.toContain("AgentSession");
  });

  it("activates the tree on the first child and slows down for an empty answer", async () => {
    vi.useFakeTimers();
    const { operations, session } = mount();
    await tick();
    session.childCount = 1;
    await tick(5000);
    expect(
      operations.filter((name) => name === "AgentSessionTree"),
    ).toHaveLength(1);
    await tick(5000);
    expect(
      operations.filter((name) => name === "AgentSessionTree"),
    ).toHaveLength(1);
  });

  it("loads lineage for a child and keeps refreshing a settled pending queue", async () => {
    vi.useFakeTimers();
    const { operations, session } = mount({
      phase: "completed",
      parentSessionId: "ags-parent",
      pendingMessages: 1,
      queuedMessages: [
        {
          __typename: "AgentSessionQueuedMessage",
          id: "aqm-1",
          sessionId: "ags-1",
          position: 1,
          prompt: "continue",
          author: "alice",
          attachmentIds: null,
          blockedReason: null,
          model: null,
          createdAt: null,
        },
      ],
    });
    await tick();
    expect(operations.splice(0).sort()).toEqual([
      "AgentSession",
      "AgentSessionTree",
      "AgentSessionTurnMeta",
    ]);
    expect(screen.getByText("continue")).toBeInTheDocument();
    await tick(5000);
    expect(operations.splice(0).sort()).toEqual([
      "AgentSessionQueue",
      "AgentSessionTree",
    ]);
    session.pendingMessages = 0;
    session.queuedMessages = [];
    await tick(5000);
    await tick();
    expect(screen.queryByText("continue")).toBeNull();
    expect(operations.splice(0).sort()).toEqual([
      "AgentSession",
      "AgentSessionQueue",
      "AgentSessionTree",
    ]);
    await tick(5000);
    expect(operations).toEqual(["AgentSessionTree"]);
  });

  it("loads the per-turn breakdown only after opening the priced header", async () => {
    const user = userEvent.setup();
    const { operations } = mount({ phase: "completed" });
    const button = await screen.findByRole("button", {
      name: /\$0\.4912 total cost/,
    });
    expect(operations).toEqual(["AgentSession", "AgentSessionTurnMeta"]);
    await user.click(button);
    expect(
      await screen.findByText("Model $0.42 · compute $0.0712"),
    ).toBeInTheDocument();
    expect(await screen.findByText(/1,234.*33.*23/)).toBeInTheDocument();
    expect(operations).toEqual([
      "AgentSession",
      "AgentSessionTurnMeta",
      "AgentSessionModelCost",
    ]);
  });
});
