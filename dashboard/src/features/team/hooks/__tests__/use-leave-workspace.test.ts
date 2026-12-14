import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";

const leaveMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [leaveMutation],
}));

const navigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => navigate,
}));

const setCurrentWorkspaceId = vi.fn();
const refetch = vi.fn();
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    workspaces: [
      { id: "tea-1", name: "Acme" },
      { id: "tea-2", name: "Personal" },
    ],
    setCurrentWorkspaceId,
    refetch,
  }),
}));

const toastSuccess = vi.fn();
vi.mock("sonner", () => ({
  toast: { success: (...args: unknown[]) => toastSuccess(...args) },
}));

import { useLeaveWorkspace } from "@/features/team/hooks/use-leave-workspace";

beforeEach(() => {
  leaveMutation.mockReset();
  navigate.mockReset();
  setCurrentWorkspaceId.mockReset();
  refetch.mockReset();
  toastSuccess.mockReset();
});

async function leave(): Promise<string | null> {
  const { result } = renderHook(() => useLeaveWorkspace("tea-1"));
  let outcome: string | null = "not run";
  await act(async () => {
    outcome = await result.current.leave();
  });
  return outcome;
}

// Leave workspace on your own Team row (w5/m102, w10/m1107).
describe("useLeaveWorkspace", () => {
  it("leaves with Render's toast and lands in a workspace the caller kept", async () => {
    leaveMutation.mockResolvedValue({ data: { leaveWorkspace: true } });

    expect(await leave()).toBeNull();
    expect(leaveMutation).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-1" },
    });
    expect(toastSuccess).toHaveBeenCalledWith("You have left Acme.");
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-2");
    expect(navigate).toHaveBeenCalledWith({ to: "/", replace: true });
  });

  it("returns the refusal for Render's dialog and moves nothing", async () => {
    leaveMutation.mockRejectedValue(
      codedGraphQLError(
        "LAST_ADMIN",
        {},
        "Workspaces must have at least one admin.",
      ),
    );

    expect(await leave()).toBe("Workspaces must have at least one admin.");
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
  });

  it("falls back to Render's apology when the server gives no reason", async () => {
    leaveMutation.mockRejectedValue(new TypeError("Failed to fetch"));
    expect(await leave()).toBe(
      "We’re sorry. We weren’t able to remove you from this workspace. Try again?",
    );
  });
});
