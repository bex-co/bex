import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { useMetricsStreamActions } from "@/features/observability/hooks/use-metrics-stream-actions";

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

describe("useMetricsStreamActions", () => {
  it("sends the provider, URL and a trimmed token on add", async () => {
    const { result } = renderHook(() => useMetricsStreamActions());
    let reason: string | null = "unset";
    await act(async () => {
      reason = await result.current.add({
        provider: "CUSTOM",
        url: "https://otel.example.com:8000",
        token: " tok ",
      });
    });
    expect(reason).toBeNull();
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        ownerId: "tea-1",
        provider: "CUSTOM",
        url: "https://otel.example.com:8000",
        token: "tok",
      },
    });
  });

  it("leaves a blank token out of an edit, so bex-api keeps the stored one", async () => {
    const { result } = renderHook(() => useMetricsStreamActions());
    await act(async () => {
      await result.current.edit({
        provider: "CUSTOM",
        url: "https://otel.example.com:8001",
        token: "   ",
      });
    });
    expect(mutate.mock.calls[0][0].variables.token).toBeUndefined();
  });

  it("deletes with the workspace alone", async () => {
    const { result } = renderHook(() => useMetricsStreamActions());
    await act(async () => {
      await result.current.remove();
    });
    expect(mutate.mock.calls[0][0].variables).toEqual({ ownerId: "tea-1" });
  });

  it("answers the server's reason when a write is refused", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError(
        "PLAN_FEATURE_REQUIRED",
        {},
        "metrics streams need Pro",
      ),
    );
    const { result } = renderHook(() => useMetricsStreamActions());
    let reason: string | null = null;
    await act(async () => {
      reason = await result.current.add({
        provider: "CUSTOM",
        url: "https://x",
      });
    });
    expect(reason).toContain("etrics streams need Pro");
    expect(result.current.busy).toBe(false);
  });
});
