import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { act, render, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { AGENT_TICKET_HEADER } from "../../lib/transport";
import { conversationChunk } from "../../lib/client-chunks";
import { SessionConversation } from "../session-conversation";

const gate = vi.hoisted(() => {
  let release!: () => void;
  const ready = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { ready, release: () => release(), attach: vi.fn() };
});

vi.mock("../session-conversation-impl", async (importOriginal) => {
  await gate.ready;
  return importOriginal();
});
vi.mock("../../hooks/use-agent-session-mutations", () => ({
  useAgentSessionMutations: () => ({ attach: gate.attach }),
}));
vi.mock("../../hooks/use-agent-session-turn-meta", () => ({
  useAgentSessionTurnMeta: () => ({}),
}));
vi.mock("../../hooks/use-agent-session-turn-skills", () => ({
  useAgentSessionTurnSkills: () => new Map(),
}));
vi.mock("../../hooks/use-agent-session-turn-origins", () => ({
  useAgentSessionTurnOrigins: () => [],
}));

it("warms code alone on hover, mints alongside a cold import, and consumes that ticket once", async () => {
  const page = (turn: number, paused = false) => (
    <StrictMode>
      <SessionConversation
        sessionId="ags-1"
        isTerminal={false}
        phase="running"
        attachSignal={String(turn)}
        paused={paused}
      />
    </StrictMode>
  );
  const requests: Array<string | null> = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_: unknown, init: RequestInit) => {
      requests.push(new Headers(init.headers).get(AGENT_TICKET_HEADER));
      return new Response("data: [DONE]\n\n");
    }),
  );
  gate.attach
    .mockResolvedValueOnce({ ticket: "initial" })
    .mockResolvedValue({ ticket: "next" });
  try {
    const loading = conversationChunk.preload();
    await Promise.resolve();
    renderToString(page(1));
    expect(gate.attach).not.toHaveBeenCalled();
    const { rerender } = render(page(1, true));
    expect(gate.attach).not.toHaveBeenCalled();
    rerender(page(1));
    expect(gate.attach).toHaveBeenCalledExactlyOnceWith("ags-1");
    expect(requests).toEqual([]);
    await act(async () => {
      gate.release();
      await loading;
    });
    await waitFor(() => expect(requests).toEqual(["initial"]));
    expect(gate.attach).toHaveBeenCalledOnce();
    rerender(page(2));
    await waitFor(() => expect(requests).toEqual(["initial", "next"]));
    expect(gate.attach).toHaveBeenCalledTimes(2);
  } finally {
    gate.release();
    vi.unstubAllGlobals();
  }
});
