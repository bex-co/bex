import { renderHook } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import type { AgentSessionQuery } from "@/graphql/definitions";
import { useAgentSession } from "@/features/agent-sessions/hooks/use-agent-session";
import {
  AGENT_SESSION_ACTIVE_POLL_MS,
  AGENT_SESSION_IDLE_POLL_MS,
} from "@/features/agent-sessions/hooks/use-agent-sessions";
import { wireSessionDetail } from "@/test/mocks/agent-session";

const startPolling = vi.fn();
let answer: AgentSessionQuery | undefined;

vi.mock("@apollo/client/react", () => ({
  useQuery: () => ({
    data: answer,
    loading: answer === undefined,
    error: undefined,
    refetch: vi.fn(),
    startPolling,
  }),
}));

beforeEach(() => {
  startPolling.mockClear();
});

// w36/m1148: only a session still converging reads every 5s.
it("reads fast until the first answer and while the session works", () => {
  answer = undefined;
  const { rerender } = renderHook(() => useAgentSession("ags-1"));
  expect(startPolling).toHaveBeenLastCalledWith(AGENT_SESSION_ACTIVE_POLL_MS);

  answer = wireSessionDetail([], { phase: "running" });
  rerender();
  expect(startPolling).toHaveBeenLastCalledWith(AGENT_SESSION_ACTIVE_POLL_MS);
});

it("reads a session the answer does not find at the baseline", () => {
  answer = undefined;
  const { rerender } = renderHook(() => useAgentSession("ags-gone"));
  answer = { agentSession: null };
  rerender();
  expect(startPolling).toHaveBeenLastCalledWith(AGENT_SESSION_IDLE_POLL_MS);
});
