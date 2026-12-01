import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act } from "@testing-library/react";
import { codedGraphQLError } from "@/test/mocks/apollo";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

import {
  useUpdatePlan,
  type UpdatePlanOutcome,
} from "@/features/services/hooks/use-update-plan";

beforeEach(() => {
  mockUseMutation.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useUpdatePlan", () => {
  it("fires updateServicePlan with the picked id and toasts success on the display name", async () => {
    const mutate = vi.fn().mockResolvedValue({});
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useUpdatePlan());
    let outcome: UpdatePlanOutcome | undefined;
    await act(async () => {
      outcome = await result.current.updatePlan("app", "pro_plus", "Pro Plus");
    });

    expect(outcome).toEqual({ ok: true, deployId: null });
    expect(mutate).toHaveBeenCalledWith({
      variables: { id: "app", plan: "pro_plus" },
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "Compute plan updated to Pro Plus",
    );
    expect(toastError).not.toHaveBeenCalled();
  });

  // w3/105: a cron job's plan page opens the deploy the change started.
  it("resolves the deploy the change opened", async () => {
    const mutate = vi.fn().mockResolvedValue({
      data: {
        updateServicePlan: {
          id: "app",
          plan: "pro_plus",
          latestDeployId: "dep-1",
        },
      },
    });
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useUpdatePlan());
    let outcome: UpdatePlanOutcome | undefined;
    await act(async () => {
      outcome = await result.current.updatePlan("app", "pro_plus", "Pro Plus");
    });

    expect(outcome).toEqual({ ok: true, deployId: "dep-1" });
  });

  it("returns the mutation failure for the review dialog without toasting", async () => {
    const mutate = vi.fn().mockRejectedValue(new Error("forbidden"));
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useUpdatePlan());
    let outcome: UpdatePlanOutcome | undefined;
    await act(async () => {
      outcome = await result.current.updatePlan("app", "pro_plus", "Pro Plus");
    });

    expect(outcome).toEqual({
      ok: false,
      error: "Couldn't update the compute plan. Please try again.",
    });
    expect(toastError).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  it("words a move onto Free with the Free instance hours spent as Render's sentence (w4/m725)", async () => {
    const mutate = vi
      .fn()
      .mockRejectedValue(
        codedGraphQLError(
          "FREE_INSTANCE_HOURS_EXHAUSTED",
          { month: "2026-11" },
          "free tier usage quota has been exhausted: this workspace has used its Free instance hours for this month; select a paid compute plan to continue",
        ),
      );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useUpdatePlan());
    let outcome: UpdatePlanOutcome | undefined;
    await act(async () => {
      outcome = await result.current.updatePlan("app", "free", "Free");
    });

    expect(outcome).toEqual({
      ok: false,
      error:
        "You have reached your free instance usage limit for this month. Please select a paid compute plan to continue.",
    });
  });

  it("tracks busy only for the duration of the in-flight mutation", async () => {
    let resolveMutate: (v: unknown) => void = () => {};
    const mutate = vi.fn(
      () =>
        new Promise((resolve) => {
          resolveMutate = resolve;
        }),
    );
    mockUseMutation.mockReturnValue([mutate]);

    const { result } = renderHook(() => useUpdatePlan());
    expect(result.current.busy).toBe(false);

    let pending!: Promise<UpdatePlanOutcome>;
    act(() => {
      pending = result.current.updatePlan("app", "pro_plus", "Pro Plus");
    });
    expect(result.current.busy).toBe(true);

    await act(async () => {
      resolveMutate({});
      await pending;
    });
    expect(result.current.busy).toBe(false);
  });
});
