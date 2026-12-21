import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, renderHook, act } from "@testing-library/react";
import { useLayoutEffect, type ReactNode } from "react";

vi.unmock("@/features/capabilities/hooks/use-capabilities");

const mockQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ query: mockQuery }),
}));

let workspaceId: string | null = "tea-1";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: workspaceId }),
}));

import { CapabilitiesProvider } from "@/features/capabilities/context/capabilities-provider";
import {
  useCapabilities,
  type Capabilities,
} from "@/features/capabilities/hooks/use-capabilities";
import { useCapabilityReceipt } from "@/features/capabilities/hooks/use-capability-receipt";
import {
  bumpAccessGeneration,
  resetAccessGenerationForTests,
} from "@/features/capabilities/lib/access-generation";
import { CAPABILITY_FRESHNESS_MS } from "@/features/capabilities/lib/capability-policy";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";

const allowedGrants = [
  "can_view",
  "can_view_logs",
  "can_operate",
  "can_create",
  "can_view_sensitive",
  "can_manage_keys",
  "can_manage",
  "can_manage_billing",
].map((action) => ({ action, outcome: "allowed", reason: null }));

function wrapper({ children }: { children: ReactNode }) {
  return <CapabilitiesProvider>{children}</CapabilitiesProvider>;
}

// What consumers committed to the screen, render by render.
let commits: Pick<Capabilities, "role" | "loading" | "unavailable">[] = [];

function useCommittedCapabilities() {
  const value = useCapabilities();
  useLayoutEffect(() => {
    commits.push({
      role: value.role,
      loading: value.loading,
      unavailable: value.unavailable,
    });
  });
  return value;
}

describe("useCapabilities (fail-closed + freshness)", () => {
  beforeEach(() => {
    mockQuery.mockReset();
    commits = [];
    workspaceId = "tea-1";
    resetAccessGenerationForTests();
    Object.defineProperty(document, "hidden", {
      configurable: true,
      get: () => false,
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("never grants while the answer is unknown", async () => {
    mockQuery.mockReturnValue(new Promise(() => undefined));
    const { result } = renderHook(
      () => ({ ...useCapabilities(), checkedAt: useCapabilityReceipt() }),
      { wrapper },
    );
    expect(result.current.canCreate).toBe(false);
    expect(result.current.canViewSensitive).toBe(false);
    expect(result.current.loaded).toBe(false);
    expect(result.current.loading).toBe(true);
    expect(result.current.checkedAt).toBeNull();
  });

  it("publishes a receipt only for successful fresh capability data", async () => {
    vi.useFakeTimers();
    vi.setSystemTime(1000);
    mockQuery.mockResolvedValue({
      data: { viewerCapabilities: { role: "ADMIN", grants: allowedGrants } },
    });
    const { result, rerender } = renderHook(
      () => ({ ...useCapabilities(), checkedAt: useCapabilityReceipt() }),
      { wrapper },
    );
    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.checkedAt).toBe(1000);
    vi.setSystemTime(2000);
    rerender();
    expect(result.current.checkedAt).toBe(1000);
    await act(async () => {
      await result.current.refresh();
    });
    expect(result.current.checkedAt).toBe(2000);
    mockQuery.mockRejectedValue(new Error("permission service unavailable"));
    await act(async () => {
      await result.current.refresh();
    });
    expect(result.current.checkedAt).toBeNull();
  });

  it("reflects grants only when ready and fresh", async () => {
    mockQuery.mockResolvedValue({
      data: {
        viewerCapabilities: {
          role: "CONTRIBUTOR",
          fresh: false,
          grants: [
            ...allowedGrants.filter((g) => g.action !== "can_create"),
            {
              action: "can_create",
              outcome: "denied",
              reason: "insufficient_permission",
            },
          ],
        },
      },
    });
    const { result } = renderHook(() => useCapabilities(), { wrapper });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(result.current.role).toBe("CONTRIBUTOR");
    expect(result.current.canOperate).toBe(true);
    expect(result.current.canCreate).toBe(false);
    expect(result.current.denied("can_create")).toBe(true);
    expect(result.current.loaded).toBe(true);
    expect(result.current.reasonKey("can_create")).toBe(
      "capabilities.reasonCanCreate",
    );
  });

  // w9/m621: a page gated on a confirmed denial must not mount its content,
  // and fire reads bex-api only refuses, for the round trip of every re-check.
  describe("a confirmed denial through a re-check", () => {
    const billing = (activity: "allowed" | "denied") => ({
      data: {
        viewerCapabilities: {
          role: "BILLING",
          grants: [
            ...allowedGrants,
            { action: "can_view_activity", outcome: activity, reason: null },
          ],
        },
      },
    });
    const settle = () =>
      act(async () => {
        await Promise.resolve();
        await Promise.resolve();
      });

    it("stays denied while a focus re-check runs, and flips once one answers allowed", async () => {
      let answer!: (value: unknown) => void;
      mockQuery.mockResolvedValueOnce(billing("denied")).mockReturnValueOnce(
        new Promise((resolve) => {
          answer = resolve;
        }),
      );
      const { result } = renderHook(() => useCapabilities(), { wrapper });
      await settle();
      expect(result.current.denied("can_view_activity")).toBe(true);

      Object.defineProperty(document, "visibilityState", {
        configurable: true,
        get: () => "visible",
      });
      act(() => {
        window.dispatchEvent(new Event("focus"));
      });
      expect(result.current.loading).toBe(true);
      expect(result.current.denied("can_view_activity")).toBe(true);
      // Never an authorization: the re-check withdraws every grant.
      expect(result.current.allows("can_view")).toBe(false);
      expect(result.current.canView).toBe(false);

      answer(billing("allowed"));
      await settle();
      expect(result.current.loading).toBe(false);
      expect(result.current.denied("can_view_activity")).toBe(false);
      expect(result.current.canViewActivity).toBe(true);
    });

    it("is not carried into another workspace", async () => {
      mockQuery
        .mockResolvedValueOnce(billing("denied"))
        .mockReturnValue(new Promise(() => undefined));
      const { result, rerender } = renderHook(() => useCapabilities(), {
        wrapper,
      });
      await settle();
      expect(result.current.denied("can_view_activity")).toBe(true);

      workspaceId = "tea-2";
      rerender();
      expect(result.current.loading).toBe(true);
      expect(result.current.denied("can_view_activity")).toBe(false);
    });

    it("is not carried past an access-generation bump, in any commit", async () => {
      mockQuery
        .mockResolvedValueOnce(billing("denied"))
        .mockReturnValue(new Promise(() => undefined));
      // What the screen committed, before the provider's passive effects.
      const committed: boolean[] = [];
      const { result } = renderHook(
        () => {
          const value = useCapabilities();
          useLayoutEffect(() => {
            committed.push(value.denied("can_view_activity"));
          });
          return value;
        },
        { wrapper },
      );
      await settle();
      expect(result.current.denied("can_view_activity")).toBe(true);

      committed.length = 0;
      act(() => {
        bumpAccessGeneration();
      });
      expect(committed.length).toBeGreaterThan(0);
      expect(committed).not.toContain(true);
    });
  });

  // w36/m1148: a 25s poll that confirms the same answer renews its receipt
  // and its expiry without handing every gated control a new value.
  describe("a poll that confirms the same answer", () => {
    const ready = (createOutcome: "allowed" | "denied" = "allowed") => ({
      data: {
        viewerCapabilities: {
          role: "ADMIN",
          grants: allowedGrants.map((g) =>
            g.action === "can_create" ? { ...g, outcome: createOutcome } : g,
          ),
        },
      },
    });
    let renders: Capabilities[];
    let receipts: (number | null)[];
    function Consumer() {
      renders.push(useCapabilities());
      return null;
    }
    function ReceiptReader() {
      receipts.push(useCapabilityReceipt());
      return null;
    }
    const mount = () =>
      render(
        <CapabilitiesProvider>
          <Consumer />
          <ReceiptReader />
        </CapabilitiesProvider>,
      );
    const tick = (ms: number) =>
      act(async () => {
        await vi.advanceTimersByTimeAsync(ms);
      });

    beforeEach(() => {
      renders = [];
      receipts = [];
      vi.useFakeTimers();
      vi.setSystemTime(100_000);
    });

    it("re-renders no consumer, renews the receipt, and keeps allows() past 30s", async () => {
      mockQuery.mockResolvedValue(ready());
      mount();
      await tick(0);
      const answered = renders.length;
      const shown = renders.at(-1)!;
      expect(shown).toMatchObject({ loaded: true, canCreate: true });
      expect(receipts.at(-1)).toBe(100_000);

      await tick(RESOURCE_POLL_INTERVAL_MS);
      await tick(RESOURCE_POLL_INTERVAL_MS);
      expect(mockQuery).toHaveBeenCalledTimes(3);
      expect(renders).toHaveLength(answered);
      expect(receipts.at(-1)).toBe(100_000 + 2 * RESOURCE_POLL_INTERVAL_MS);
      // 50s after the first answer: the renewed receipt keeps it fresh.
      expect(shown).toMatchObject({ loaded: true, stale: false });
      expect(shown.allows("can_create")).toBe(true);

      // A changed answer still reaches the consumer.
      mockQuery.mockResolvedValue(ready("denied"));
      await tick(RESOURCE_POLL_INTERVAL_MS);
      expect(renders.length).toBeGreaterThan(answered);
      expect(renders.at(-1)).toMatchObject({ loaded: true, canCreate: false });
      expect(renders.at(-1)!.denied("can_create")).toBe(true);
    });

    it("expires 30s after its last receipt, not its first, once polls stop answering", async () => {
      mockQuery
        .mockResolvedValueOnce(ready())
        .mockResolvedValueOnce(ready())
        .mockReturnValue(new Promise(() => undefined));
      mount();
      await tick(0);
      await tick(RESOURCE_POLL_INTERVAL_MS);
      expect(receipts.at(-1)).toBe(100_000 + RESOURCE_POLL_INTERVAL_MS);

      await tick(CAPABILITY_FRESHNESS_MS - 1);
      expect(renders.at(-1)).toMatchObject({ loaded: true, canCreate: true });
      expect(renders.at(-1)!.allows("can_create")).toBe(true);

      await tick(1);
      expect(renders.at(-1)).toMatchObject({
        loaded: false,
        stale: true,
        canCreate: false,
      });
      expect(renders.at(-1)!.allows("can_create")).toBe(false);
      expect(renders.at(-1)!.reasonKey("can_create")).toBe(
        "capabilities.grantStale",
      );
      expect(receipts.at(-1)).toBeNull();
    });
  });

  // w36/m1148: a tab's return fires visibilitychange and focus back to back;
  // ADR087's fail-closed re-check runs once instead of aborting itself.
  it("asks once when visibilitychange and focus arrive together, and withdraws until it answers", async () => {
    mockQuery.mockResolvedValueOnce({
      data: { viewerCapabilities: { role: "ADMIN", grants: allowedGrants } },
    });
    const { result } = renderHook(() => useCapabilities(), { wrapper });
    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.allows("can_create")).toBe(true);

    let answer!: (value: unknown) => void;
    mockQuery.mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => "visible",
    });
    act(() => {
      document.dispatchEvent(new Event("visibilitychange"));
      window.dispatchEvent(new Event("focus"));
    });
    expect(mockQuery).toHaveBeenCalledTimes(2);
    const check = mockQuery.mock.calls[1][0];
    expect(check.variables.fresh).toBe(true);
    expect(check.context.fetchOptions.signal.aborted).toBe(false);
    expect(result.current.loading).toBe(true);
    expect(result.current.canCreate).toBe(false);
    expect(result.current.allows("can_create")).toBe(false);

    await act(async () => {
      answer({
        data: { viewerCapabilities: { role: "ADMIN", grants: allowedGrants } },
      });
      await Promise.resolve();
    });
    expect(result.current.loaded).toBe(true);
    expect(result.current.allows("can_create")).toBe(true);

    // A later return is a new transition: it withdraws and asks again.
    mockQuery.mockReturnValueOnce(new Promise(() => undefined));
    act(() => {
      window.dispatchEvent(new Event("focus"));
    });
    expect(mockQuery).toHaveBeenCalledTimes(3);
    expect(result.current.allows("can_create")).toBe(false);
  });

  it("treats a failed check as unavailable, not a role denial", async () => {
    mockQuery.mockRejectedValue(new Error("network"));
    const { result } = renderHook(() => useCapabilities(), { wrapper });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(result.current.canCreate).toBe(false);
    expect(result.current.unavailable).toBe(true);
    expect(result.current.denied("can_create")).toBe(false);
    expect(result.current.reasonKey("can_create")).toBe(
      "capabilities.grantUnavailable",
    );
  });

  it("expires granted flags while the next poll remains unresolved", async () => {
    vi.useFakeTimers();
    mockQuery
      .mockResolvedValueOnce({
        data: { viewerCapabilities: { role: "ADMIN", grants: allowedGrants } },
      })
      .mockReturnValue(new Promise(() => undefined));
    const { result } = renderHook(() => useCapabilities(), { wrapper });
    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.canCreate).toBe(true);

    act(() => {
      vi.advanceTimersByTime(CAPABILITY_FRESHNESS_MS);
    });
    expect(result.current).toMatchObject({
      canView: false,
      canViewLogs: false,
      canOperate: false,
      canCreate: false,
      canViewSensitive: false,
      canManageKeys: false,
      canManage: false,
      canManageBilling: false,
      loaded: false,
      stale: true,
    });
    expect(result.current.allows("can_create")).toBe(false);
  });

  it.each([null, "tea-2"])(
    "drops previously granted flags when the workspace becomes %s",
    async (nextWorkspace) => {
      mockQuery
        .mockResolvedValueOnce({
          data: {
            viewerCapabilities: { role: "ADMIN", grants: allowedGrants },
          },
        })
        .mockReturnValue(new Promise(() => undefined));
      const { result, rerender } = renderHook(() => useCapabilities(), {
        wrapper,
      });
      await act(async () => {
        await Promise.resolve();
      });
      expect(result.current.canCreate).toBe(true);

      workspaceId = nextWorkspace;
      rerender();
      expect(result.current.canCreate).toBe(false);
      expect(result.current.canViewSensitive).toBe(false);
      expect(result.current.loaded).toBe(false);
      expect(result.current.allows("can_create")).toBe(false);
    },
  );

  it("drops granted flags during an access-generation refresh", async () => {
    mockQuery
      .mockResolvedValueOnce({
        data: { viewerCapabilities: { role: "ADMIN", grants: allowedGrants } },
      })
      .mockReturnValue(new Promise(() => undefined));
    const { result } = renderHook(() => useCapabilities(), { wrapper });
    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.canCreate).toBe(true);

    act(() => {
      bumpAccessGeneration();
    });
    expect(result.current.canCreate).toBe(false);
    expect(result.current.canViewSensitive).toBe(false);
    expect(result.current.loaded).toBe(false);
    expect(result.current.allows("can_create")).toBe(false);
  });

  it("never commits the previous generation's answer after a bump", async () => {
    mockQuery
      .mockResolvedValueOnce({
        data: { viewerCapabilities: { role: "ADMIN", grants: allowedGrants } },
      })
      .mockReturnValue(new Promise(() => undefined));
    const { result } = renderHook(() => useCommittedCapabilities(), {
      wrapper,
    });
    await act(async () => {
      await Promise.resolve();
    });
    expect(result.current.role).toBe("ADMIN");

    commits = [];
    act(() => {
      bumpAccessGeneration();
    });
    expect(commits.length).toBeGreaterThan(0);
    expect(commits).toEqual(
      commits.map(() => ({ role: null, loading: true, unavailable: false })),
    );
  });

  it("never carries an unavailable answer into the next workspace", async () => {
    mockQuery
      .mockRejectedValueOnce(new Error("network"))
      .mockReturnValue(new Promise(() => undefined));
    const { result, rerender } = renderHook(() => useCommittedCapabilities(), {
      wrapper,
    });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(result.current.unavailable).toBe(true);

    commits = [];
    workspaceId = "tea-2";
    rerender();
    expect(commits.length).toBeGreaterThan(0);
    expect(commits).toEqual(
      commits.map(() => ({ role: null, loading: true, unavailable: false })),
    );
  });

  it("scopes fresh queries to the active workspace", async () => {
    mockQuery.mockResolvedValue({
      data: {
        viewerCapabilities: {
          role: "ADMIN",
          fresh: true,
          grants: allowedGrants,
        },
      },
    });
    renderHook(() => useCapabilities(), { wrapper });
    await act(async () => {
      await Promise.resolve();
    });
    expect(mockQuery).toHaveBeenCalled();
    const vars = mockQuery.mock.calls[0][0].variables;
    expect(vars.ownerId).toBe("tea-1");
  });

  it("ignores obsolete responses after an access-generation bump", async () => {
    let resolveFirst!: (value: unknown) => void;
    const first = new Promise((resolve) => {
      resolveFirst = resolve;
    });
    mockQuery.mockReturnValueOnce(first).mockResolvedValue({
      data: {
        viewerCapabilities: {
          role: "ADMIN",
          fresh: true,
          grants: allowedGrants,
        },
      },
    });
    const { result } = renderHook(() => useCapabilities(), { wrapper });
    act(() => {
      bumpAccessGeneration();
    });
    resolveFirst({
      data: {
        viewerCapabilities: {
          role: "VIEWER",
          fresh: true,
          grants: allowedGrants.map((g) =>
            g.action === "can_create" ? { ...g, outcome: "allowed" } : g,
          ),
        },
      },
    });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    // Generation bump aborted the first lease; later ready answer wins.
    expect(result.current.generation).toBeGreaterThan(0);
  });
});
