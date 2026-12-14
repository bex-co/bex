import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { TeamPanel } from "@/features/team/components/team-panel";
import type { MemberView, InviteView, SeatUsage } from "@/features/team/types";

const teamState: {
  members: MemberView[];
  invites: InviteView[];
  seats: SeatUsage | null;
  loading: boolean;
  error: Error | undefined;
  canManage: boolean;
} = {
  members: [],
  invites: [],
  seats: null,
  loading: false,
  error: undefined,
  canManage: true,
};
const refetch = vi.fn();

// The panel manages the *switcher's* workspace (WorkspaceProvider), not a
// workspace it resolves itself — see the workspace-scoping cases below.
let currentWorkspaceId: string | null = "tea-1";
// The workspace's "require two-factor authentication" setting.
let requireTwoFactor = false;
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId,
    currentWorkspace: currentWorkspaceId ? { requireTwoFactor } : null,
    loading: false,
  }),
}));

const useTeamSpy = vi.fn();
vi.mock("@/features/team/hooks/use-team", () => ({
  useTeam: (workspaceId: string | null) => {
    useTeamSpy(workspaceId);
    return { ...teamState, refetch };
  },
}));

const changeRole = vi.fn();
const useChangeRoleSpy = vi.fn();
vi.mock("@/features/team/hooks/use-change-role", () => ({
  useChangeRole: (workspaceId: string) => {
    useChangeRoleSpy(workspaceId);
    return { changeRole, changing: null };
  },
}));

const removeMember = vi.fn();
const revokeInvite = vi.fn();
const useRemoveMemberSpy = vi.fn();
vi.mock("@/features/team/hooks/use-remove-member", () => ({
  useRemoveMember: (workspaceId: string) => {
    useRemoveMemberSpy(workspaceId);
    return { removeMember, revokeInvite, removing: null };
  },
}));

const resendInvite = vi.fn();
vi.mock("@/features/team/hooks/use-resend-invite", () => ({
  useResendInvite: () => ({ resendInvite, resending: null }),
}));

vi.mock("@/features/team/components/invite-member-dialog", () => ({
  InviteMemberDialog: () => <div data-testid="invite-dialog" />,
}));

// The loading frame lays out the caller's own row from the root route's
// session (w7/095); the panel renders here without a router.
vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({ session: null }),
}));

beforeEach(() => {
  teamState.members = [];
  teamState.invites = [];
  teamState.seats = null;
  teamState.loading = false;
  teamState.error = undefined;
  teamState.canManage = true;
  currentWorkspaceId = "tea-1";
  requireTwoFactor = false;
  refetch.mockReset();
  changeRole.mockReset();
  removeMember.mockReset();
  revokeInvite.mockReset();
  resendInvite.mockReset();
  useTeamSpy.mockReset();
  useChangeRoleSpy.mockReset();
  useRemoveMemberSpy.mockReset();
});

/** The workspace id the panel most recently drove its team hooks with. */
function lastWorkspaceId(spy: typeof useTeamSpy): unknown {
  const calls = spy.mock.calls;
  return calls[calls.length - 1]?.[0];
}

describe("TeamPanel", () => {
  // w9/082: the first load draws the loaded card's structure — search box,
  // table header and one row shaped like the caller's own — not two bars.
  it("shows the loaded structure with one member-shaped row while loading", () => {
    teamState.members = [];
    teamState.loading = true;
    render(<TeamPanel />);
    const skeleton = screen.getByTestId("team-members-skeleton");
    expect(
      within(skeleton).getByRole("searchbox", { hidden: true }),
    ).toBeDisabled();
    expect(
      within(skeleton).getAllByRole("columnheader", { hidden: true }),
    ).toHaveLength(3);
    const rows = skeleton.querySelectorAll("[data-skeleton-region=member-row]");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent("You");
    // The ready row has no Owner badge since w5/m372, so neither does this.
    expect(rows[0]).not.toHaveTextContent("Owner");
    expect(rows[0].querySelector(".font-mono.text-xs")).not.toBeNull();
    teamState.loading = false;
  });

  // the Team card is where an admin sees who the requirement locks
  // out, so the panel hands the workspace's setting to every row.
  it("flags a member without 2FA only while the workspace requires it", () => {
    teamState.members = [
      {
        userId: "own-1",
        email: "enrolled@example.com",
        role: "ADMIN",
        createdAt: null,
        mfaEnabled: true,
        identityResolved: true,
        isSelf: true,
      },
      {
        userId: "own-2",
        email: "bare@example.com",
        role: "DEVELOPER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    const { rerender } = render(<TeamPanel />);
    expect(screen.queryByText("2FA required, not enabled")).toBeNull();

    requireTwoFactor = true;
    rerender(<TeamPanel />);
    const flagged = screen.getAllByText("2FA required, not enabled");
    expect(flagged).toHaveLength(1);
    expect(flagged[0].closest("tr")).toHaveTextContent("bare@example.com");
    // The enrolled member keeps the existing badge.
    const enrolledRow = screen.getByText("enrolled@example.com").closest("tr")!;
    expect(within(enrolledRow).getByText("2FA")).toBeInTheDocument();
  });

  it("lists members with their roles (w4/m12/t004)", () => {
    teamState.members = [
      {
        userId: "own-1",
        email: "admin@example.com",
        role: "ADMIN",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
      {
        userId: "own-2",
        email: "",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);
    expect(screen.getByText("admin@example.com")).toBeInTheDocument();
    expect(screen.getByText("own-2")).toBeInTheDocument();
  });

  it("a member with a resolvable email shows the email, with the usr- id on a secondary line (w6/m10)", () => {
    teamState.members = [
      {
        userId: "own-1",
        email: "admin@example.com",
        role: "ADMIN",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);
    expect(screen.getByText("admin@example.com")).toBeInTheDocument();
    // The usr- id is the secondary line, not the primary cell; no raw subject.
    expect(screen.getByText("own-1")).toBeInTheDocument();
  });

  it("a member without email falls back to the own- userId, never blank (w6/m10)", () => {
    teamState.members = [
      {
        userId: "own-2",
        email: "",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);
    expect(screen.getByText("own-2")).toBeInTheDocument();
    expect(screen.queryByText("admin@example.com")).not.toBeInTheDocument();
  });

  it("a member with neither email nor userId renders no blank identity (fully degraded)", () => {
    teamState.members = [
      {
        userId: "",
        email: "",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);
    expect(screen.getAllByRole("row")).toHaveLength(2); // header + the member
  });

  it("an admin sees the invite dialog and per-member controls", () => {
    teamState.members = [
      {
        userId: "own-2",
        email: "",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);
    expect(screen.getByTestId("invite-dialog")).toBeInTheDocument();
    // The role dropdown (a combobox) and a remove button are present.
    expect(screen.getByRole("combobox")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /^Remove \S/ }),
    ).toBeInTheDocument();
  });

  it("a read-only (non-admin) caller sees no invite/role/remove controls", () => {
    teamState.canManage = false;
    teamState.members = [
      {
        userId: "own-2",
        email: "",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);
    expect(screen.queryByTestId("invite-dialog")).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^Remove \S/ }),
    ).not.toBeInTheDocument();
    // ...but the role is still shown as text.
    expect(screen.getByText("Viewer")).toBeInTheDocument();
  });

  it("shows pending invites to an admin", () => {
    teamState.invites = [
      {
        id: "inv-1",
        email: "carol@example.com",
        role: "DEVELOPER",
        expiresAt: null,
      },
    ];
    render(<TeamPanel />);
    expect(screen.getByText("Pending invites")).toBeInTheDocument();
    expect(screen.getByText("carol@example.com")).toBeInTheDocument();
  });

  it("shows seat usage against a limited plan's cap (w1/m33)", () => {
    teamState.seats = { used: 1, limit: 1 };
    render(<TeamPanel />);
    expect(screen.getByText("1 of 1 seats")).toBeInTheDocument();
  });

  it("shows a plain seat count on an unlimited plan (w1/m33)", () => {
    teamState.seats = { used: 3, limit: 0 };
    render(<TeamPanel />);
    expect(screen.getByText("3 seats used")).toBeInTheDocument();
  });

  // No refetch assertion: resend keeps the invite id and returns the whole
  // WorkspaceInvite selection set, so Apollo merges the refreshed expiry into
  // the row the list already renders — a refetch would be a wasted round trip.
  it("resending a pending invite calls resendInvite (w1/m33)", async () => {
    teamState.invites = [
      {
        id: "inv-9",
        email: "late@example.com",
        role: "DEVELOPER",
        expiresAt: null,
      },
    ];
    resendInvite.mockResolvedValue(true);
    const user = userEvent.setup();
    render(<TeamPanel />);

    await user.click(screen.getByRole("button", { name: "Resend" }));

    expect(resendInvite).toHaveBeenCalledWith("inv-9");
    expect(refetch).not.toHaveBeenCalled();
  });

  it("marks a member with a second factor enrolled (w1/m33)", () => {
    teamState.members = [
      {
        userId: "own-1",
        email: "secure@example.com",
        role: "ADMIN",
        createdAt: null,
        mfaEnabled: true,
        identityResolved: true,
        isSelf: false,
      },
      {
        userId: "own-2",
        email: "plain@example.com",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);
    const secureRow = screen.getByText("secure@example.com").closest("tr")!;
    const plainRow = screen.getByText("plain@example.com").closest("tr")!;
    expect(within(secureRow).getByText("2FA")).toBeInTheDocument();
    expect(within(plainRow).queryByText("2FA")).not.toBeInTheDocument();
  });

  it("filters accepted members by email or fallback identity without hiding invites", async () => {
    teamState.members = [
      {
        userId: "own-alice",
        email: "alice@example.com",
        role: "ADMIN",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
      {
        userId: "own-bob",
        email: "bob@example.com",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    teamState.invites = [
      {
        id: "inv-1",
        email: "pending@example.com",
        role: "DEVELOPER",
        expiresAt: null,
      },
    ];
    const user = userEvent.setup();
    render(<TeamPanel />);

    await user.type(
      screen.getByRole("searchbox", { name: "Search members" }),
      "OWN-BOB",
    );

    expect(screen.queryByText("alice@example.com")).not.toBeInTheDocument();
    expect(screen.getByText("bob@example.com")).toBeInTheDocument();
    expect(screen.getByText("pending@example.com")).toBeInTheDocument();
    expect(screen.getByRole("combobox")).toBeInTheDocument();
  });

  it("distinguishes an empty team from a search with no matches", async () => {
    const { rerender } = render(<TeamPanel />);
    expect(screen.getByText("No members yet")).toBeInTheDocument();

    teamState.members = [
      {
        userId: "own-alice",
        email: "alice@example.com",
        role: "ADMIN",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    rerender(<TeamPanel />);
    const user = userEvent.setup();
    await user.type(
      screen.getByRole("searchbox", { name: "Search members" }),
      "nobody",
    );

    expect(screen.getByRole("status")).toHaveTextContent("No matching members");
    expect(screen.queryByText("No members yet")).not.toBeInTheDocument();
  });

  it("a confirmed remove calls removeMember (keyed by userId) and refetches on success", async () => {
    teamState.members = [
      {
        userId: "own-2",
        email: "bob@example.com",
        role: "VIEWER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    removeMember.mockResolvedValue(true);
    const user = userEvent.setup();
    render(<TeamPanel />);

    await user.click(screen.getByRole("button", { name: /^Remove \S/ }));
    const dialog = await screen.findByRole("alertdialog");
    // The confirm dialog interpolates the display identity (email), not the raw subject.
    expect(within(dialog).getByText(/bob@example.com/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Remove" }));

    // The mutation is keyed by the usr- id (w9/m1016), never the raw subject.
    expect(removeMember).toHaveBeenCalledWith("own-2");
    expect(refetch).toHaveBeenCalled();
  });

  it("revoking a pending invite calls revokeInvite", async () => {
    teamState.invites = [
      {
        id: "inv-1",
        email: "carol@example.com",
        role: "DEVELOPER",
        expiresAt: null,
      },
    ];
    revokeInvite.mockResolvedValue(true);
    const user = userEvent.setup();
    render(<TeamPanel />);

    await user.click(screen.getByRole("button", { name: "Revoke" }));
    expect(revokeInvite).toHaveBeenCalledWith("inv-1");
  });

  it("surfaces a load error", () => {
    teamState.error = new Error("boom");
    render(<TeamPanel />);
    expect(screen.getByText("Couldn't load the team")).toBeInTheDocument();
  });

  // w6/m14 — the bug: the panel read `useCurrentWorkspace()` (its own
  // `workspaces` query, always `workspaces[0]` — the account's original
  // auto-provisioned workspace), so after switching it kept managing the wrong
  // workspace's members. The owner must be the switcher's selection, the same
  // fix the audit log got (use-audit-log.ts).
  describe("workspace scoping (w6/m14 regression)", () => {
    it("manages the switcher's selected workspace, not the account's first", () => {
      currentWorkspaceId = "tea-2";
      render(<TeamPanel />);

      expect(lastWorkspaceId(useTeamSpy)).toBe("tea-2");
      expect(lastWorkspaceId(useChangeRoleSpy)).toBe("tea-2");
      expect(lastWorkspaceId(useRemoveMemberSpy)).toBe("tea-2");
    });

    it("re-reads the members of the new workspace after a switch", () => {
      const { rerender } = render(<TeamPanel />);
      expect(lastWorkspaceId(useTeamSpy)).toBe("tea-1");

      // The switcher moves to the other workspace.
      currentWorkspaceId = "tea-2";
      rerender(<TeamPanel />);

      expect(lastWorkspaceId(useTeamSpy)).toBe("tea-2");
      expect(lastWorkspaceId(useRemoveMemberSpy)).toBe("tea-2");
    });

    it("passes no workspace (and hides the invite dialog) until the selection resolves", () => {
      currentWorkspaceId = null;
      render(<TeamPanel />);

      expect(lastWorkspaceId(useTeamSpy)).toBeNull();
      expect(screen.queryByTestId("invite-dialog")).not.toBeInTheDocument();
    });
  });
});

// w2/m163: removing a member also revokes the API keys they created here, which
// can break automation. The dialog has to say so BEFORE the admin confirms —
// discovering it as a broken pipeline afterwards is the failure this prevents.
describe("remove-member dialog discloses key revocation", () => {
  it("warns that the member's API keys are revoked too", async () => {
    const user = userEvent.setup();
    teamState.members = [
      {
        userId: "own-1",
        email: "admin@example.com",
        role: "ADMIN",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
      {
        userId: "own-2",
        email: "bob@example.com",
        role: "DEVELOPER",
        createdAt: null,
        mfaEnabled: false,
        identityResolved: true,
        isSelf: false,
      },
    ];
    render(<TeamPanel />);

    const removeButtons = await screen.findAllByRole("button", {
      name: /^Remove \S/,
    });
    await user.click(removeButtons[removeButtons.length - 1]);

    expect(
      await screen.findByText(/also revokes any API keys/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/may break automation/i)).toBeInTheDocument();
  });
});

// w10/m1106: a role chosen in a row's select follows Render's role state
// machine — the only Admin gets the last-Admin dialog, another member's change
// below Admin applies at once, and your own row or a promotion to Admin asks
// first with Render's words.
describe("role changes follow Render's dialogs (w10/m1106)", () => {
  const me: MemberView = {
    userId: "usr-me",
    email: "me@example.com",
    role: "ADMIN",
    createdAt: null,
    mfaEnabled: false,
    identityResolved: true,
    isSelf: true,
  };
  const otherAdmin: MemberView = {
    ...me,
    userId: "usr-a2",
    email: "a2@example.com",
    isSelf: false,
  };
  const dev: MemberView = {
    ...me,
    userId: "usr-dev",
    email: "dev@example.com",
    role: "DEVELOPER",
    isSelf: false,
  };

  async function choose(identity: string, role: string) {
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("combobox", { name: `Role for ${identity}` }),
    );
    await user.click(await screen.findByRole("option", { name: role }));
    return user;
  }

  beforeEach(() => {
    changeRole.mockResolvedValue(true);
  });

  it("applies another member's change below Admin at once, with no dialog", async () => {
    teamState.members = [me, otherAdmin, dev];
    render(<TeamPanel />);

    await choose("dev@example.com", "Viewer");

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(changeRole).toHaveBeenCalledWith(dev, "VIEWER");
    await vi.waitFor(() => expect(refetch).toHaveBeenCalled());
  });

  it("asks before promoting another member to Admin", async () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    const user = await choose("dev@example.com", "Admin");

    const dialog = screen.getByRole("dialog", {
      name: "Update this member’s role to admin",
    });
    expect(dialog).toHaveTextContent(
      "Updating this member’s role to admin will give them access to sensitive workspace information.",
    );
    expect(dialog).toHaveTextContent("dev@example.com");
    expect(changeRole).not.toHaveBeenCalled();

    await user.click(within(dialog).getByRole("button", { name: "Update" }));
    expect(changeRole).toHaveBeenCalledWith(dev, "ADMIN");
  });

  it("asks before you step down, and warns it cannot be undone", async () => {
    teamState.members = [me, otherAdmin, dev];
    render(<TeamPanel />);

    let user = await choose("me@example.com", "Developer");
    let dialog = screen.getByRole("dialog", {
      name: "Update your role to developer",
    });
    expect(dialog).toHaveTextContent(
      "You will no longer be able to access sensitive workspace information as a developer.",
    );
    expect(dialog).toHaveTextContent(
      "You will not be able to undo this action.",
    );

    // Close leaves the role as it was.
    await user.click(
      within(dialog).getAllByRole("button", { name: "Close" })[0]!,
    );
    expect(changeRole).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    user = await choose("me@example.com", "Developer");
    dialog = screen.getByRole("dialog", {
      name: "Update your role to developer",
    });
    await user.click(within(dialog).getByRole("button", { name: "Update" }));
    expect(changeRole).toHaveBeenCalledWith(me, "DEVELOPER");
  });

  it("shows the only Admin Render's last-admin dialog and changes nothing", async () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    const user = await choose("me@example.com", "Developer");

    const dialog = screen.getByRole("dialog", {
      name: "Workspaces must have at least one admin",
    });
    expect(dialog).toHaveTextContent(
      "To update your role, first assign another member the admin role.",
    );
    expect(changeRole).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(changeRole).not.toHaveBeenCalled();
  });
});
