import { describe, it, expect, vi, afterEach } from "vitest";
import { renderHook, waitFor, act } from "@testing-library/react";
import { useConnectedAgents } from "@/features/connected-agents/hooks/use-connected-agents";
import type { ConnectedAgentView } from "@/features/connected-agents/types";

const toasts = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("sonner", () => ({ toast: toasts }));

const AGENT: ConnectedAgentView = {
  clientId: "agent-1",
  clientName: "Claude Code",
  scopes: ["openid"],
  grantedAt: "2026-01-01T00:00:00.000Z",
};

function stubFetch(impl: (url: string, init?: RequestInit) => Response) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => impl(url, init)),
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  toasts.success.mockReset();
  toasts.error.mockReset();
});

describe("useConnectedAgents", () => {
  it("loads the list on mount", async () => {
    stubFetch(() => Response.json([AGENT]));
    const { result } = renderHook(() => useConnectedAgents());

    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.agents).toEqual([AGENT]);
    expect(result.current.error).toBe(false);
  });

  it("sets error on a failed list fetch", async () => {
    stubFetch(() => new Response("boom", { status: 500 }));
    const { result } = renderHook(() => useConnectedAgents());

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.error).toBe(true);
    expect(result.current.agents).toEqual([]);
  });

  it("revoke removes the row on success and posts the clientId", async () => {
    const calls: { url: string; init?: RequestInit }[] = [];
    stubFetch((url, init) => {
      calls.push({ url, init });
      if (init?.method === "POST") return new Response(null, { status: 204 });
      return Response.json([AGENT]);
    });
    const { result } = renderHook(() => useConnectedAgents());
    await waitFor(() => expect(result.current.loading).toBe(false));

    let ok = false;
    await act(async () => {
      ok = await result.current.revoke("agent-1", "Claude Code");
    });

    expect(ok).toBe(true);
    const post = calls.find((c) => c.init?.method === "POST");
    expect(post?.url).toContain("/api/connected-agents");
    expect(JSON.parse(post!.init!.body as string)).toEqual({
      clientId: "agent-1",
    });
  });

  const UNKNOWN =
    "No answer came back in time. This may still have gone through, so refresh the page to check before you try again.";

  it.each([
    ["was refused", 502, 'Couldn\'t revoke access for "Claude Code"', [AGENT]],
    ["may have ended the access, and did", 504, UNKNOWN, []],
    ["may have ended the access, and did not", 504, UNKNOWN, [AGENT]],
  ])(
    "a revoke that %s is sent once, says so and reads the list again",
    async (_, status, says, after) => {
      let posts = 0;
      stubFetch((_url, init) => {
        if (init?.method === "POST") {
          posts += 1;
          return new Response("", { status });
        }
        return Response.json(posts ? after : [AGENT]);
      });
      const { result } = renderHook(() => useConnectedAgents());
      await waitFor(() => expect(result.current.loading).toBe(false));

      let ok = true;
      await act(async () => {
        ok = await result.current.revoke("agent-1", "Claude Code");
      });
      await waitFor(() => expect(result.current.loading).toBe(false));
      expect(ok).toBe(false);
      expect(posts).toBe(1);
      expect(result.current.agents).toEqual(after);
      expect(toasts.error).toHaveBeenCalledWith(says);
    },
  );

  it.each([
    ["a loaded list", () => Response.json([AGENT])],
    ["a list that failed to load", () => new Response("", { status: 502 })],
  ])(
    "disconnectAll asks for every client, then reads the list again, from %s",
    async (_, firstList) => {
      const bodies: unknown[] = [];
      stubFetch((_url, init) => {
        if (init?.method === "POST") {
          bodies.push(JSON.parse(init.body as string));
          return new Response(null, { status: 204 });
        }
        return bodies.length ? Response.json([]) : firstList();
      });
      const { result } = renderHook(() => useConnectedAgents());
      await waitFor(() => expect(result.current.loading).toBe(false));

      await act(() => result.current.disconnectAll());
      await waitFor(() => expect(result.current.loading).toBe(false));
      expect(bodies).toEqual([{ allClients: true }]);
      expect(result.current.agents).toEqual([]);
      expect(result.current.error).toBe(false);
      expect(result.current.disconnectingAll).toBe(false);
      expect(toasts.success).toHaveBeenCalledWith(
        "Disconnected every agent and app",
      );
      expect(toasts.error).not.toHaveBeenCalled();
    },
  );

  it.each([
    ["was refused", 502, "Couldn't disconnect everything. Try again."],
    ["may have gone through", 504, UNKNOWN],
  ])(
    "a disconnectAll that %s is sent once, says so and reads the list again",
    async (_, status, says) => {
      const OTHER = { ...AGENT, clientId: "agent-2" };
      let posts = 0;
      stubFetch((_url, init) => {
        if (init?.method === "POST") {
          posts += 1;
          return new Response("", { status });
        }
        return Response.json(posts ? [AGENT] : [AGENT, OTHER]);
      });
      const { result } = renderHook(() => useConnectedAgents());
      await waitFor(() => expect(result.current.loading).toBe(false));

      await act(() => result.current.disconnectAll());
      await waitFor(() => expect(result.current.loading).toBe(false));
      expect(posts).toBe(1);
      expect(result.current.agents).toEqual([AGENT]);
      expect(toasts.error).toHaveBeenCalledWith(says);
      expect(toasts.success).not.toHaveBeenCalled();
    },
  );
});
