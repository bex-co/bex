import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { uncodedGraphQLError } from "@/test/mocks/apollo";
import {
  getAccessGeneration,
  resetAccessGenerationForTests,
} from "@/features/capabilities/lib/access-generation";
import type { MemberView } from "@/features/team/types";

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

import { useChangeRole } from "@/features/team/hooks/use-change-role";

function member(overrides: Partial<MemberView> = {}): MemberView {
  return {
    userId: "usr-dev",
    email: "dev@example.com",
    role: "DEVELOPER",
    createdAt: null,
    mfaEnabled: false,
    identityResolved: true,
    isSelf: false,
    ...overrides,
  };
}

async function change(target: MemberView, role: MemberView["role"]) {
  const { result } = renderHook(() => useChangeRole("tea-1", "Acme"));
  let ok = false;
  await act(async () => {
    ok = await result.current.changeRole(target, role);
  });
  return ok;
}

beforeEach(() => {
  mutate.mockReset();
  toastSuccess.mockReset();
  toastError.mockReset();
  resetAccessGenerationForTests();
});

// Render's toasts after a role change (w10/m1106), and your own change
// re-checking what the dashboard lets you do.
describe("useChangeRole", () => {
  it("sends the member's usr- id and answers another member's change with Render's toast", async () => {
    mutate.mockResolvedValue({ data: {} });

    expect(await change(member(), "VIEWER")).toBe(true);

    expect(mutate).toHaveBeenCalledWith({
      variables: { workspaceId: "tea-1", userId: "usr-dev", role: "VIEWER" },
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "dev@example.com now has a viewer role in Acme.",
    );
    // Someone else's role does not move what the caller may do.
    expect(getAccessGeneration()).toBe(0);
  });

  it("names an Admin with its article", async () => {
    mutate.mockResolvedValue({ data: {} });
    await change(member(), "ADMIN");
    expect(toastSuccess).toHaveBeenCalledWith(
      "dev@example.com now has an admin role in Acme.",
    );
  });

  it("answers your own change with Render's toast and re-checks your access at once", async () => {
    mutate.mockResolvedValue({ data: {} });

    await change(member({ isSelf: true, role: "ADMIN" }), "DEVELOPER");

    expect(toastSuccess).toHaveBeenCalledWith(
      "Your role is now updated to developer.",
    );
    expect(getAccessGeneration()).toBe(1);
  });

  it("falls back to Render's apology, worded for whose role it was", async () => {
    mutate.mockRejectedValue(uncodedGraphQLError(""));

    expect(await change(member({ isSelf: true }), "VIEWER")).toBe(false);
    expect(toastError).toHaveBeenLastCalledWith(
      "We’re sorry. We weren’t able to update your role. Try again?",
    );
    await change(member(), "VIEWER");
    expect(toastError).toHaveBeenLastCalledWith(
      "We’re sorry. We weren’t able to update this member’s role. Try again?",
    );
    expect(getAccessGeneration()).toBe(0);
  });
});
