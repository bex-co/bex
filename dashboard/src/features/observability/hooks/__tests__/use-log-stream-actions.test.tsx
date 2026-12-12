import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { useLogStreamActions } from "@/features/observability/hooks/use-log-stream-actions";

const mutate = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutate],
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

beforeEach(() => {
  mutate.mockReset().mockResolvedValue({ data: {} });
});

describe("useLogStreamActions", () => {
  it("sends a default with its endpoint trimmed and the stored preview, and no empty token", async () => {
    const { result } = renderHook(() => useLogStreamActions());
    let reason: string | null = "unset";
    await act(async () => {
      reason = await result.current.saveDefault(
        { endpoint: " logs.example.com:6514 ", token: "  " },
        "drop",
      );
    });
    expect(reason).toBeNull();
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        ownerId: "tea-1",
        endpoint: "logs.example.com:6514",
        token: undefined,
        preview: "drop",
      },
    });
  });

  it("sends a drop with no endpoint or token, and a send with both", async () => {
    const { result } = renderHook(() => useLogStreamActions());
    await act(async () => {
      await result.current.saveOverride("srv-1", {
        setting: "drop",
        endpoint: "ignored:1",
        token: "ignored",
      });
      await result.current.saveOverride("srv-2", {
        setting: "send",
        endpoint: "a.example.com:1",
        token: "t",
      });
    });
    expect(mutate.mock.calls[0][0].variables).toEqual({
      ownerId: "tea-1",
      resourceId: "srv-1",
      setting: "drop",
      endpoint: undefined,
      token: undefined,
    });
    expect(mutate.mock.calls[1][0].variables).toEqual({
      ownerId: "tea-1",
      resourceId: "srv-2",
      setting: "send",
      endpoint: "a.example.com:1",
      token: "t",
    });
  });

  it("deletes the default without a resource and an override with one", async () => {
    const { result } = renderHook(() => useLogStreamActions());
    await act(async () => {
      await result.current.removeDefault();
      await result.current.resetOverride("srv-1");
    });
    expect(mutate.mock.calls[0][0].variables).toEqual({ ownerId: "tea-1" });
    expect(mutate.mock.calls[1][0].variables).toEqual({
      ownerId: "tea-1",
      resourceId: "srv-1",
    });
  });

  it("answers the server's reason, not a toast, when a write is refused", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError(
        "PLAN_FEATURE_REQUIRED",
        {},
        "log stream redirects need a Scale plan",
      ),
    );
    const { result } = renderHook(() => useLogStreamActions());
    let reason: string | null = null;
    await act(async () => {
      reason = await result.current.saveOverride("srv-1", {
        setting: "send",
        endpoint: "a.example.com:1",
      });
    });
    expect(reason).toContain("Scale plan");
  });
});
