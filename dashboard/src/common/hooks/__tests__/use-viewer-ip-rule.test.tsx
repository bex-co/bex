import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// test/setup.ts mocks this hook for every other test; this is its own.
vi.unmock("@/common/hooks/use-viewer-ip-rule");

const root = vi.hoisted(() => ({
  session: null as {
    identity?: { traits?: { name?: string; email?: string } };
  } | null,
}));

vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({ session: root.session }),
}));

import {
  useViewerIPRule,
  VIEWER_IPV4_URL,
} from "@/common/hooks/use-viewer-ip-rule";

describe("useViewerIPRule (w4/759)", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    root.session = {
      identity: { traits: { name: "Ada Lovelace", email: "ada@example.com" } },
    };
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.restoreAllMocks();
  });

  it("fetches api.ipify.org on mount and pairs a dotted IPv4 with Render's name (email) description", async () => {
    const fetchMock = vi.fn(
      async () => new Response(" 203.0.113.42\n", { status: 200 }),
    );
    globalThis.fetch = fetchMock as typeof fetch;

    const { result } = renderHook(() => useViewerIPRule(true));
    expect(result.current).toBeNull();

    await waitFor(() => {
      expect(result.current).toEqual({
        address: "203.0.113.42",
        description: "Ada Lovelace (ada@example.com)",
      });
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledWith(
      VIEWER_IPV4_URL,
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
  });

  it("uses the email alone when the signed-in user has no name trait", async () => {
    root.session = {
      identity: { traits: { name: "   ", email: "ada@example.com" } },
    };
    globalThis.fetch = vi.fn(
      async () => new Response("198.51.100.7", { status: 200 }),
    ) as typeof fetch;

    const { result } = renderHook(() => useViewerIPRule(true));
    await waitFor(() => {
      expect(result.current).toEqual({
        address: "198.51.100.7",
        description: "ada@example.com",
      });
    });
  });

  it.each([
    ["IPv6 address", new Response("2001:db8::1", { status: 200 })],
    ["CIDR instead of bare IP", new Response("203.0.113.42/32", { status: 200 })],
    ["HTML error page", new Response("<html>error</html>", { status: 200 })],
    ["non-200 status", new Response("203.0.113.42", { status: 503 })],
  ])("ignores %s and stays null", async (_label, response) => {
    const fetchMock = vi.fn(async () => response);
    globalThis.fetch = fetchMock as typeof fetch;

    const { result } = renderHook(() => useViewerIPRule(true));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(result.current).toBeNull();
  });

  it("stays null without throwing when the fetch fails", async () => {
    const fetchMock = vi.fn(async () => {
      throw new TypeError("Failed to fetch");
    });
    globalThis.fetch = fetchMock as typeof fetch;

    const { result } = renderHook(() => useViewerIPRule(true));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(result.current).toBeNull();
  });

  it("does not fetch when disabled", () => {
    const fetchMock = vi.fn();
    globalThis.fetch = fetchMock as typeof fetch;

    const { result } = renderHook(() => useViewerIPRule(false));
    expect(result.current).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("aborts an in-flight lookup on unmount", () => {
    let capturedSignal: AbortSignal | undefined;
    globalThis.fetch = vi.fn((_url, init?: RequestInit) => {
      capturedSignal = init?.signal ?? undefined;
      return new Promise<Response>(() => {});
    }) as typeof fetch;

    const { unmount } = renderHook(() => useViewerIPRule(true));
    expect(capturedSignal?.aborted).toBe(false);
    unmount();
    expect(capturedSignal?.aborted).toBe(true);
  });
});
