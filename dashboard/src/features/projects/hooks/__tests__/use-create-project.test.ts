import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";

const mutate = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutate],
}));

const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...args: unknown[]) => toastSuccess(...args),
    error: (...args: unknown[]) => toastError(...args),
  },
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-owner" }),
}));

import { useCreateProject } from "@/features/projects/hooks/use-create-project";

beforeEach(() => {
  mutate.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("useCreateProject", () => {
  it("returns the immutable id supplied by the create response", async () => {
    mutate.mockResolvedValue({
      data: { createProject: { id: "prj-returned" } },
    });
    const { result } = renderHook(() => useCreateProject());

    let id: string | null | undefined;
    await act(async () => {
      id = await result.current.create("friendly-name", "Production");
    });

    expect(id).toBe("prj-returned");
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        name: "friendly-name",
        ownerId: "tea-owner",
        environments: [{ name: "Production" }],
      },
    });
    expect(toastSuccess).toHaveBeenCalled();
  });

  it("treats a response without an id as failure", async () => {
    mutate.mockResolvedValue({ data: { createProject: { id: null } } });
    const { result } = renderHook(() => useCreateProject());

    let id: string | null | undefined;
    await act(async () => {
      id = await result.current.create("friendly-name", "Production");
    });

    expect(id).toBeNull();
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalled();
  });

  // w6/m49: use-create-project.ts's original bare `catch {}` bound no error
  // variable at all — every failure got the identical generic toast. This
  // pins the fix: a refusal shows the backend's specific reason instead. A
  // taken name is said at its field (w3-routine/402,
  // routes/__tests__/taken-name.test.tsx).
  it("shows the backend's specific reason for a refusal", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError("PLAN_LIMIT", {}, "this plan allows 1 project"),
    );
    const { result } = renderHook(() => useCreateProject());

    await act(async () => {
      await result.current.create("friendly-name", "Production");
    });

    expect(toastError).toHaveBeenCalledWith("This plan allows 1 project");
  });

  it("falls through to the generic toast for a non-conflict error", async () => {
    mutate.mockRejectedValue(new Error("network error"));
    const { result } = renderHook(() => useCreateProject());

    await act(async () => {
      await result.current.create("friendly-name", "Production");
    });

    expect(toastError).toHaveBeenCalledWith(
      expect.stringContaining("friendly-name"),
    );
  });
});
