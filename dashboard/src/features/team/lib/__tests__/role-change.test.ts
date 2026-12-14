import { describe, expect, it } from "vitest";
import { isLastAdmin, roleChangeStep } from "@/features/team/lib/role-change";
import type { MemberView, Role } from "@/features/team/types";

function member(role: Role, isSelf = false): MemberView {
  return {
    userId: "usr-1",
    email: "a@example.com",
    role,
    createdAt: null,
    mfaEnabled: false,
    identityResolved: true,
    isSelf,
  };
}

// Render's `isLastAdmin` guard: an Admin when the workspace has one. It opens
// the last-Admin dialog for a role change and for Leave workspace alike.
describe("isLastAdmin", () => {
  it.each([
    ["the only Admin", member("ADMIN", true), 1, true],
    ["one of two Admins", member("ADMIN", true), 2, false],
    ["a Developer", member("DEVELOPER", true), 1, false],
  ] as const)("%s → %s", (_case, who, admins, want) => {
    expect(isLastAdmin(who, admins)).toBe(want);
  });
});

describe("roleChangeStep", () => {
  it("stops the only Admin first, whatever the row", () => {
    expect(roleChangeStep(member("ADMIN", true), "DEVELOPER", 1)).toBe(
      "last-admin",
    );
  });

  it("applies another member's change below Admin and asks for the rest", () => {
    expect(roleChangeStep(member("DEVELOPER"), "VIEWER", 1)).toBe("apply");
    expect(roleChangeStep(member("DEVELOPER"), "ADMIN", 1)).toBe("confirm");
    expect(roleChangeStep(member("ADMIN", true), "DEVELOPER", 2)).toBe(
      "confirm",
    );
  });
});
