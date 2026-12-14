import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { codedGraphQLError, uncodedGraphQLError } from "@/test/mocks/apollo";

const mockUseMutation = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: (...args: unknown[]) => mockUseMutation(...args),
}));

const toastError = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: vi.fn(),
    error: (...args: unknown[]) => toastError(...args),
  },
}));

import { useChangeRole } from "@/features/team/hooks/use-change-role";
import { useRemoveMember } from "@/features/team/hooks/use-remove-member";
import type { MemberView } from "@/features/team/types";

const LAST_ADMIN = "Workspaces must have at least one admin.";

const admin: MemberView = {
  userId: "admin-1",
  email: "",
  role: "ADMIN",
  createdAt: null,
  mfaEnabled: false,
  identityResolved: true,
  isSelf: true,
};

beforeEach(() => {
  mockUseMutation.mockReset();
  toastError.mockReset();
});

// The last-admin refusal is recognized by its code, LAST_ADMIN, not by "last
// admin" in its wording (w5/m130). Each attempt returns what the user is
// shown: a removal's refusal goes to Render's Remove dialog (w10/m1107), a
// role change's to a toast.
describe.each([
  [
    "removal",
    async (): Promise<unknown> => {
      const { result } = renderHook(() => useRemoveMember("tea-1"));
      let shown: string | null = null;
      await act(async () => {
        shown = await result.current.removeMember(admin);
      });
      return shown;
    },
  ],
  [
    "demotion",
    async (): Promise<unknown> => {
      const { result } = renderHook(() => useChangeRole("tea-1"));
      await act(async () => {
        await result.current.changeRole(admin, "VIEWER");
      });
      expect(toastError).toHaveBeenCalledTimes(1);
      return toastError.mock.calls[0]?.[0];
    },
  ],
])("the last admin's %s", (_verb, attempt) => {
  it("is refused with the last-admin copy when bex-api codes it", async () => {
    mockUseMutation.mockReturnValue([
      vi.fn().mockRejectedValue(codedGraphQLError("LAST_ADMIN")),
    ]);
    expect(await attempt()).toBe(LAST_ADMIN);
  });

  it("is not recognized from the wording alone", async () => {
    mockUseMutation.mockReturnValue([
      vi
        .fn()
        .mockRejectedValue(
          uncodedGraphQLError(
            "cannot remove or demote the last admin of a workspace",
          ),
        ),
    ]);
    const shown = await attempt();
    expect(shown).toBeTruthy();
    expect(shown).not.toBe(LAST_ADMIN);
  });
});
