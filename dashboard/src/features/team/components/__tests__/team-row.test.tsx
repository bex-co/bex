import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  TeamRowView,
  type TeamRowProps,
} from "@/features/team/components/team-row";
import { rowActions, type TeamRow } from "@/features/team/lib/team-rows";
import type { InviteView, MemberView } from "@/features/team/types";

function member(overrides: Partial<MemberView> = {}): MemberView {
  return {
    userId: "usr-abc",
    email: "a@example.com",
    role: "DEVELOPER",
    createdAt: null,
    mfaEnabled: false,
    identityResolved: true,
    isSelf: false,
    ...overrides,
  };
}

const invite: InviteView = {
  id: "inv-1",
  email: "carol@example.com",
  role: "ADMIN",
  expiresAt: null,
};

function renderRow(
  row: TeamRow,
  overrides: Partial<Omit<TeamRowProps, "row">> = {},
) {
  return render(
    <table>
      <tbody>
        <TeamRowView
          row={row}
          canManage={false}
          assignableRoles={["DEVELOPER", "ADMIN"]}
          soleMember={false}
          busy={false}
          onChangeRole={vi.fn()}
          onAction={vi.fn()}
          {...overrides}
        />
      </tbody>
    </table>,
  );
}

const memberRow = (overrides: Partial<MemberView> = {}): TeamRow => ({
  kind: "member",
  member: member(overrides),
});

describe("TeamRowView — unresolved identity (w4/070)", () => {
  it("keeps the never-blank fallback and badges an unresolved lookup miss", () => {
    renderRow(memberRow({ email: "", identityResolved: false }));
    expect(screen.getByText("usr-abc")).toBeInTheDocument();
    expect(screen.getByText("Unresolved")).toBeInTheDocument();
  });

  it("does not badge a resolved member", () => {
    renderRow(memberRow());
    expect(screen.getByText("a@example.com")).toBeInTheDocument();
    expect(screen.queryByText("Unresolved")).toBeNull();
  });
});

// while the workspace requires two-factor authentication, a member
// with no second factor cannot use it, and the Team list says so.
describe("TeamRowView — workspace-required two-factor (w22/m402)", () => {
  it("flags a member with no second factor as required but not enabled", () => {
    renderRow(memberRow({ mfaEnabled: false }), { requireTwoFactor: true });
    const badge = screen.getByText("2FA required, not enabled");
    expect(badge.closest("[title]")).toHaveAttribute(
      "title",
      "This workspace requires two-factor authentication. This member can't access it until they enable 2FA.",
    );
    expect(screen.queryByText("2FA")).toBeNull();
  });

  it("keeps the enrolled badge for a member who has a second factor", () => {
    renderRow(memberRow({ mfaEnabled: true }), { requireTwoFactor: true });
    expect(screen.getByText("2FA")).toBeInTheDocument();
    expect(screen.queryByText("2FA required, not enabled")).toBeNull();
  });

  it("shows neither badge when nothing is required", () => {
    renderRow(memberRow({ mfaEnabled: false }));
    expect(screen.queryByText("2FA required, not enabled")).toBeNull();
    expect(screen.queryByText("2FA")).toBeNull();
  });

  // An unresolved identity's mfaEnabled is an honest false from a lookup miss,
  // not a known absence of a factor: claiming "not enabled" would be a guess.
  it("does not flag a member whose identity could not be resolved", () => {
    renderRow(
      memberRow({ mfaEnabled: false, email: "", identityResolved: false }),
      { requireTwoFactor: true },
    );
    expect(screen.getByText("Unresolved")).toBeInTheDocument();
    expect(screen.queryByText("2FA required, not enabled")).toBeNull();
  });
});

// w4/150: every row used to read "combobox, Admin" and "Remove, button".
describe("TeamRowView — controls name their row", () => {
  it("names the role select and the menu after the member", () => {
    renderRow(memberRow(), { canManage: true });
    expect(
      screen.getByRole("combobox", { name: "Role for a@example.com" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Actions for a@example.com" }),
    ).toBeEnabled();
  });

  it("holds a row's controls while a change to it is in flight", () => {
    renderRow(memberRow(), { canManage: true, busy: true });
    expect(screen.getByRole("combobox")).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Actions for a@example.com" }),
    ).toBeDisabled();
  });

  it("names an invite by its email, Pending invite, and its role as text", () => {
    renderRow({ kind: "invite", invite }, { canManage: true });
    expect(screen.getByText("carol@example.com")).toBeInTheDocument();
    expect(screen.getByText("Pending invite")).toBeInTheDocument();
    expect(screen.getByText("Admin")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(
      screen.getByRole("button", { name: "Actions for carol@example.com" }),
    ).toBeInTheDocument();
  });
});

// Render's overflow menu: `n.id===E ? Leave workspace : TeamInvite ? Cancel
// invite : Remove team member`, hidden on a member row of a one-member team.
describe("rowActions", () => {
  const self = memberRow({ isSelf: true });
  const other = memberRow();
  const pending: TeamRow = { kind: "invite", invite };

  it.each([
    ["your own row", self, true, false, ["leave"]],
    ["your own row, as a member", self, false, false, ["leave"]],
    ["another member's row, for an Admin", other, true, false, ["remove"]],
    ["another member's row, for a member", other, false, false, []],
    [
      "an invite, for an Admin",
      pending,
      true,
      false,
      ["resend", "cancel-invite"],
    ],
    ["the only member's row", self, true, true, []],
    [
      "an invite in a one-member team",
      pending,
      true,
      true,
      ["resend", "cancel-invite"],
    ],
  ] as const)("%s", (_case, row, canManage, soleMember, want) => {
    expect(rowActions(row, canManage, soleMember)).toEqual(want);
  });
});

// w1/m648: each member's avatar before their email, as Render's members list.
describe("TeamRowView — avatar", () => {
  it("shows a member's upload", () => {
    renderRow(memberRow({ avatarURL: "https://api.bex.test/v1/avatars/k1" }));
    expect(
      screen.getByRole("img", {
        name: "User-uploaded Avatar for a@example.com",
      }),
    ).toHaveAttribute("src", "https://api.bex.test/v1/avatars/k1");
  });

  it("shows the monogram of the email without one, for an invite too", () => {
    const { container } = renderRow({ kind: "invite", invite });
    expect(screen.queryByRole("img")).toBeNull();
    expect(container.querySelector('[data-slot="monogram"]')).toHaveTextContent(
      "C",
    );
  });
});
