import { useState } from "react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { press } from "@/test/press";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { TeamPanel } from "@/features/team/components/team-panel";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";
import type {
  MemberView,
  InviteView,
  Role,
  SeatUsage,
} from "@/features/team/types";

const ALL_ROLES: readonly Role[] = [
  "VIEWER",
  "CONTRIBUTOR",
  "DEVELOPER",
  "ADMIN",
  "BILLING",
];

const teamState: {
  members: MemberView[];
  invites: InviteView[];
  seats: SeatUsage | null;
  assignableRoles: readonly Role[];
  loading: boolean;
  error: Error | undefined;
  canManage: boolean;
} = {
  members: [],
  invites: [],
  seats: null,
  assignableRoles: ALL_ROLES,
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
// The workspace's plan: Hobby draws Render's upgrade wall (w10/081).
let plan = "pro";
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    currentWorkspaceId,
    currentWorkspace: currentWorkspaceId
      ? { id: currentWorkspaceId, name: "Acme", plan, requireTwoFactor }
      : null,
    loading: false,
  }),
}));

// The Hobby wall's Upgrade is a router link; here a plain anchor, and the
// navigation it makes on a click.
const navigate = vi.fn();
vi.mock("@tanstack/react-router", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@tanstack/react-router")>();
  const { PlainLink } = await import("@/test/mocks/router-link");
  return { ...actual, Link: PlainLink, useNavigate: () => navigate };
});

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
    // The row is busy until the change is answered, as with the real hook.
    const [changing, setChanging] = useState<string | null>(null);
    return {
      changing,
      changeRole: async (target: MemberView, role: Role) => {
        setChanging(target.userId);
        try {
          return await changeRole(target, role);
        } finally {
          setChanging(null);
        }
      },
    };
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

const leave = vi.fn();
vi.mock("@/features/team/hooks/use-leave-workspace", () => ({
  useLeaveWorkspace: () => ({ leave, busy: false }),
}));

// The dialog's own behaviour is invite-member-dialog.test.tsx's; here, what
// the panel hands it.
const inviteDialog = vi.fn();
vi.mock("@/features/team/components/invite-member-dialog", () => ({
  InviteMemberDialog: (props: {
    open: boolean;
    initialEmails?: readonly string[];
    roles: readonly Role[];
  }) => {
    inviteDialog(props);
    return (
      <div
        data-testid="invite-dialog"
        data-open={props.open}
        data-emails={(props.initialEmails ?? []).join(",")}
        data-roles={props.roles.join(",")}
      />
    );
  },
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
  teamState.assignableRoles = ALL_ROLES;
  teamState.loading = false;
  teamState.error = undefined;
  teamState.canManage = true;
  currentWorkspaceId = "tea-1";
  requireTwoFactor = false;
  plan = "pro";
  navigate.mockReset();
  refetch.mockReset();
  changeRole.mockReset();
  removeMember.mockReset().mockResolvedValue(null);
  revokeInvite.mockReset().mockResolvedValue(null);
  resendInvite.mockReset();
  leave.mockReset().mockResolvedValue(null);
  inviteDialog.mockReset();
  useTeamSpy.mockReset();
  useChangeRoleSpy.mockReset();
  useRemoveMemberSpy.mockReset();
});

function member(overrides: Partial<MemberView> = {}): MemberView {
  return {
    userId: "usr-1",
    email: "a@example.com",
    role: "DEVELOPER",
    createdAt: null,
    mfaEnabled: false,
    identityResolved: true,
    isSelf: false,
    ...overrides,
  };
}

function invite(overrides: Partial<InviteView> = {}): InviteView {
  return {
    id: "inv-1",
    email: "carol@example.com",
    role: "DEVELOPER",
    expiresAt: null,
    ...overrides,
  };
}

const me = member({
  userId: "usr-me",
  email: "me@example.com",
  role: "ADMIN",
  isSelf: true,
});
const otherAdmin = member({
  userId: "usr-a2",
  email: "a2@example.com",
  role: "ADMIN",
});
const dev = member({ userId: "usr-dev", email: "dev@example.com" });

/** The address, wherever the dialog shows it, keeps the body's
 *  `overflow-wrap: anywhere`. `break-words` would replace it, and then the
 *  whole address is the narrowest the dialog's column can be. */
function expectWrapsAnywhere(
  dialog: HTMLElement,
  address: string,
  times: number,
) {
  const shown = within(dialog).getAllByText(address);
  expect(shown).toHaveLength(times);
  for (const element of shown) {
    expect(element.closest(".break-words, .wrap-break-word")).toBeNull();
  }
}

/** The table's body rows' identity cells, in order, less the avatars'
 *  monogram letters. */
function shownEmails(): string[] {
  return screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => {
      const cell = row.querySelector("td")!.cloneNode(true) as Element;
      cell
        .querySelectorAll('[data-slot="monogram"]')
        .forEach((m) => m.remove());
      return cell.textContent ?? "";
    });
}

function rowOf(text: string): HTMLElement {
  return screen.getByText(text).closest("tr")!;
}

async function openMenu(identity: string) {
  const user = userEvent.setup();
  await user.click(
    screen.getByRole("button", { name: `Actions for ${identity}` }),
  );
  return user;
}

/** The menu items of the row named `identity`. */
async function menuItems(identity: string): Promise<string[]> {
  await openMenu(identity);
  const items = (await screen.findAllByRole("menuitem")).map(
    (item) => item.textContent ?? "",
  );
  await userEvent.setup().keyboard("{Escape}");
  return items;
}

/** The value of the last call's prop `name` to the mocked invite dialog. */
function lastInviteProp<K extends "open" | "initialEmails" | "roles">(
  name: K,
): unknown {
  return inviteDialog.mock.calls.at(-1)?.[0]?.[name];
}

describe("TeamPanel", () => {
  // w9/082: the first load draws the loaded card's structure — search box,
  // table header and one row shaped like the caller's own — not two bars.
  it("shows the loaded structure with one member-shaped row while loading", () => {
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
    expect(rows[0]).toHaveTextContent("(you)");
    // The ready row has no Owner badge since w5/m372, so neither does this.
    expect(rows[0]).not.toHaveTextContent("Owner");
    expect(rows[0].querySelector(".font-mono.text-xs")).not.toBeNull();
  });

  // the Team card is where an admin sees who the requirement locks
  // out, so the panel hands the workspace's setting to every row.
  it("flags a member without 2FA only while the workspace requires it", () => {
    teamState.members = [
      member({ email: "enrolled@example.com", mfaEnabled: true }),
      member({ userId: "usr-2", email: "bare@example.com" }),
    ];
    const { rerender } = render(<TeamPanel />);
    expect(screen.queryByText("2FA required, not enabled")).toBeNull();

    requireTwoFactor = true;
    rerender(<TeamPanel />);
    const flagged = screen.getAllByText("2FA required, not enabled");
    expect(flagged).toHaveLength(1);
    expect(flagged[0].closest("tr")).toHaveTextContent("bare@example.com");
    expect(
      within(rowOf("enrolled@example.com")).getByText("2FA"),
    ).toBeInTheDocument();
  });

  it("names a member by email with the usr- id below, or by the id alone (w6/m10)", () => {
    teamState.members = [
      member({ userId: "usr-1", email: "admin@example.com", role: "ADMIN" }),
      member({ userId: "usr-2", email: "", role: "VIEWER" }),
    ];
    render(<TeamPanel />);
    expect(rowOf("admin@example.com")).toHaveTextContent("usr-1");
    // No email: the id names the row, once, never blank.
    expect(screen.getAllByText("usr-2")).toHaveLength(1);
  });

  it("a member with neither email nor userId renders no blank identity (fully degraded)", () => {
    teamState.members = [member({ userId: "", email: "" })];
    render(<TeamPanel />);
    expect(screen.getAllByRole("row")).toHaveLength(2); // header + the member
  });

  it("an admin gets the invite dialog, role selects and row menus", () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);
    expect(screen.getByTestId("invite-dialog")).toBeInTheDocument();
    expect(
      screen.getByRole("combobox", { name: "Role for dev@example.com" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Actions for dev@example.com" }),
    ).toBeInTheDocument();
  });

  it("a member reads roles as text, and their own row's menu holds only Leave workspace", async () => {
    teamState.canManage = false;
    teamState.members = [
      otherAdmin,
      member({ ...dev, isSelf: true, email: "me@example.com" }),
    ];
    render(<TeamPanel />);
    expect(screen.queryByTestId("invite-dialog")).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
    expect(within(rowOf("a2@example.com")).getByText("Admin")).toBeVisible();
    // Another member's row has nothing for a member to do.
    expect(
      screen.queryByRole("button", { name: "Actions for a2@example.com" }),
    ).toBeNull();
    expect(await menuItems("me@example.com")).toEqual(["Leave workspace"]);
  });

  it("marks your own row with Render's (you)", () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);
    expect(within(rowOf("me@example.com")).getByText("(you)")).toBeVisible();
    expect(within(rowOf("dev@example.com")).queryByText("(you)")).toBeNull();
  });

  it("shows seat usage against a limited plan's cap (w1/m33)", () => {
    teamState.seats = {
      used: 1,
      limit: 1,
      assignableRoles: ["DEVELOPER", "ADMIN"],
    };
    render(<TeamPanel />);
    expect(screen.getByText("1 of 1 seats")).toBeInTheDocument();
  });

  it("shows a plain seat count on an unlimited plan (w1/m33)", () => {
    teamState.seats = { used: 3, limit: 0, assignableRoles: ALL_ROLES };
    render(<TeamPanel />);
    expect(screen.getByText("3 seats used")).toBeInTheDocument();
  });

  it("surfaces a load error", () => {
    teamState.error = new Error("boom");
    render(<TeamPanel />);
    expect(screen.getByText("Couldn't load the team")).toBeInTheDocument();
  });

  it("distinguishes an empty team from a search with no matches", async () => {
    const { rerender } = render(<TeamPanel />);
    expect(screen.getByText("No members yet")).toBeInTheDocument();

    teamState.members = [me];
    rerender(<TeamPanel />);
    const user = userEvent.setup();
    await user.type(
      screen.getByRole("searchbox", { name: "Search members" }),
      "nobody",
    );

    expect(screen.getByRole("status")).toHaveTextContent("No matching results");
    expect(screen.queryByText("No members yet")).not.toBeInTheDocument();
  });

  // w6/m14 — the bug: the panel read `useCurrentWorkspace()` (its own
  // `workspaces` query, always `workspaces[0]` — the account's original
  // auto-provisioned workspace), so after switching it kept managing the wrong
  // workspace's members. The owner must be the switcher's selection, the same
  // fix the audit log got (use-audit-log.ts).
  describe("workspace scoping (w6/m14 regression)", () => {
    const lastWorkspaceId = (spy: typeof useTeamSpy): unknown =>
      spy.mock.calls.at(-1)?.[0];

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

// w10/m1107: the pickers offer the roles the plan allows, not all five.
describe("the plan's roles (w10/m1107)", () => {
  it("offers a Pro workspace's role selects and invite dialog Developer and Admin only", async () => {
    teamState.assignableRoles = ["DEVELOPER", "ADMIN"];
    teamState.members = [me, dev];
    render(<TeamPanel />);
    expect(lastInviteProp("roles")).toEqual(["DEVELOPER", "ADMIN"]);

    const user = userEvent.setup();
    await user.click(
      screen.getByRole("combobox", { name: "Role for dev@example.com" }),
    );
    expect(await screen.findAllByRole("option")).toHaveLength(2);
    expect(
      screen.getByRole("option", { name: "Developer" }),
    ).toHaveAccessibleDescription(
      "Has full access to workspace resources (except in protected environments)",
    );
    expect(
      screen.getByRole("option", { name: "Admin" }),
    ).toHaveAccessibleDescription(
      "Has full access to all workspace resources, settings, and billing",
    );
  });

  it("keeps a member's role the plan no longer offers named in their select", async () => {
    teamState.assignableRoles = ["DEVELOPER", "ADMIN"];
    teamState.members = [me, member({ ...dev, role: "VIEWER" })];
    render(<TeamPanel />);
    const select = screen.getByRole("combobox", {
      name: "Role for dev@example.com",
    });
    expect(select).toHaveTextContent("Viewer");
    await userEvent.setup().click(select);
    expect(await screen.findAllByRole("option")).toHaveLength(3);
    for (const name of ["Viewer", "Developer", "Admin"]) {
      expect(screen.getByRole("option", { name })).toBeInTheDocument();
    }
  });
});

// w10/081: Render draws a Hobby workspace's Team Members section disabled
// under "Collaborate with … by upgrading to the Pro plan." and Upgrade, and
// renders no invite button (WorkspaceSettings' `M = !E && …`).
describe("a Hobby workspace's upgrade wall (w10/081)", () => {
  const WALL =
    "Collaborate with unlimited team members by upgrading to the Pro plan.";

  it("offers Pro in Render's words instead of Invite, over the member dimmed and inert", async () => {
    plan = "hobby";
    teamState.members = [me];
    teamState.seats = { used: 1, limit: 1, assignableRoles: ALL_ROLES };
    window.history.replaceState(null, "", "/workspace/settings");
    render(<TeamPanel />);

    const wall = screen.getByRole("note");
    expect(wall).toHaveTextContent(WALL);
    expect(within(wall).getByText("Pro")).toHaveAttribute("data-slot", "badge");
    expect(screen.queryByTestId("invite-dialog")).not.toBeInTheDocument();
    expect(inviteDialog).not.toHaveBeenCalled();

    // The one member is still listed, in a section Render draws disabled.
    expect(shownEmails()).toEqual(["me@example.com(you)usr-me"]);
    const content = rowOf("me@example.com").closest("[data-slot=card-content]");
    expect(content).toHaveAttribute("inert");
    expect(content).toHaveAttribute("aria-disabled", "true");
    expect(content).toHaveClass("pointer-events-none", "opacity-50");
    expect(wall.closest("[data-slot=card-content]")).toBeNull();

    // Upgrade opens the plan page on Pro and comes back to this section, as
    // Render's `?plan=professional&next=<settings>#team-members` does.
    const upgrade = within(wall).getByRole("link", { name: "Upgrade" });
    expect(upgrade).toHaveAttribute("href", "/billing/update-plan#team");
    await userEvent.setup().click(upgrade);
    expect(navigate).toHaveBeenCalledWith({
      to: "/billing/update-plan",
      search: { plan: "professional", next: "/workspace/settings" },
      hash: "team",
    });
  });

  // The wall is Render's BillingPaywallFooter too, which PAYMENT_METHOD_REMOVED
  // dims (w1/295).
  it.each([true, false])(
    "dims the wall and stops Upgrade only while the payment method is removed (%s)",
    (removed) => {
      vi.mocked(usePaymentMethodRemoved).mockReturnValue(removed);
      plan = "hobby";
      teamState.members = [me];
      render(<TeamPanel />);
      const wall = screen.getByRole("note");
      expect(wall.classList.contains("opacity-50")).toBe(removed);
      expect(
        within(wall).getByText("Upgrade").closest("[inert]") !== null,
      ).toBe(removed);
    },
  );

  it("walls a member who cannot invite too, as Render's tier check does", () => {
    plan = "hobby";
    teamState.canManage = false;
    teamState.members = [member({ isSelf: true })];
    render(<TeamPanel />);
    expect(screen.getByRole("note")).toHaveTextContent(WALL);
  });

  it.each(["pro", "scale", "enterprise"])(
    "leaves a %s workspace's section as it was: Invite, live rows, no wall",
    (paid) => {
      plan = paid;
      teamState.members = [me, dev];
      render(<TeamPanel />);
      expect(screen.queryByRole("note")).not.toBeInTheDocument();
      expect(screen.queryByText(WALL)).not.toBeInTheDocument();
      expect(screen.getByTestId("invite-dialog")).toBeInTheDocument();
      const content = rowOf("dev@example.com").closest(
        "[data-slot=card-content]",
      );
      expect(content).not.toHaveAttribute("inert");
      expect(content).not.toHaveAttribute("aria-disabled");
    },
  );
});

// w10/m1107: Render's one table — members and invites together, invites
// marked Pending invite with their expiry, sorted, searched and paged.
describe("one table of members and invites (w10/m1107)", () => {
  const NOW = Date.parse("2026-12-14T12:00:00Z");
  const DAY = 24 * 60 * 60 * 1000;

  it("lists invites among the members by email, with Pending invite and the role as text", () => {
    teamState.members = [me, dev];
    teamState.invites = [invite({ email: "carol@example.com", role: "ADMIN" })];
    render(<TeamPanel />);

    expect(shownEmails().map((cell) => cell.split("@")[0])).toEqual([
      "carol",
      "dev",
      "me",
    ]);
    const carol = rowOf("carol@example.com");
    expect(within(carol).getByText("Pending invite")).toBeVisible();
    expect(within(carol).getByText("Admin")).toBeVisible();
    expect(within(carol).queryByRole("combobox")).toBeNull();
    // No separate pending-invites table.
    expect(screen.getAllByRole("table")).toHaveLength(1);
  });

  it("says when an invite expires, and that a lapsed one expired", async () => {
    vi.useFakeTimers({ toFake: ["Date"], now: NOW });
    try {
      teamState.members = [me];
      teamState.invites = [
        invite({
          id: "inv-new",
          email: "new@example.com",
          expiresAt: new Date(NOW + 7 * DAY).toISOString(),
        }),
        invite({
          id: "inv-old",
          email: "old@example.com",
          expiresAt: new Date(NOW - 2 * DAY).toISOString(),
        }),
      ];
      render(<TeamPanel />);
      const user = userEvent.setup();

      await user.hover(
        within(rowOf("new@example.com")).getByText("Pending invite"),
      );
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        "Expires in 7 days",
      );
      await user.unhover(
        within(rowOf("new@example.com")).getByText("Pending invite"),
      );

      await user.hover(
        within(rowOf("old@example.com")).getByText("Pending invite"),
      );
      await vi.waitFor(() =>
        expect(screen.getByRole("tooltip")).toHaveTextContent(
          "Expired 2 days ago",
        ),
      );
      // A lapsed invite is still a row an Admin can cancel or resend.
      expect(
        screen.getByRole("button", { name: "Actions for old@example.com" }),
      ).toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it("sorts by Member email and by Role, both ways", async () => {
    teamState.members = [
      member({ userId: "u-b", email: "b@example.com", role: "VIEWER" }),
      member({ userId: "u-a", email: "a@example.com", role: "DEVELOPER" }),
      member({ userId: "u-c", email: "c@example.com", role: "ADMIN" }),
    ];
    render(<TeamPanel />);
    const user = userEvent.setup();
    const initials = () => shownEmails().map((cell) => cell[0]);

    const email = screen.getByRole("columnheader", { name: "Member email" });
    expect(email).toHaveAttribute("aria-sort", "ascending");
    expect(initials()).toEqual(["a", "b", "c"]);

    await user.click(within(email).getByRole("button"));
    expect(email).toHaveAttribute("aria-sort", "descending");
    expect(initials()).toEqual(["c", "b", "a"]);

    const role = screen.getByRole("columnheader", { name: "Role" });
    await user.click(within(role).getByRole("button"));
    // Admin, Developer, Viewer: by the role's name.
    expect(initials()).toEqual(["c", "a", "b"]);
    await user.click(within(role).getByRole("button"));
    expect(initials()).toEqual(["b", "a", "c"]);
  });

  it("pages past ten rows in Render's sizes and starts a new search on page one", async () => {
    teamState.members = Array.from({ length: 12 }, (_, i) =>
      member({
        userId: `usr-${i}`,
        email: `m${String(i).padStart(2, "0")}@example.com`,
      }),
    );
    render(<TeamPanel />);
    const user = userEvent.setup();
    expect(screen.getAllByRole("row")).toHaveLength(11); // header + 10
    expect(screen.getByText("1 – 10 of 12 items")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(shownEmails()).toEqual([
      expect.stringContaining("m10@"),
      expect.stringContaining("m11@"),
    ]);

    await user.type(
      screen.getByRole("searchbox", { name: "Search members" }),
      "m0",
    );
    expect(shownEmails()[0]).toContain("m00@");

    await user.clear(screen.getByRole("searchbox", { name: "Search members" }));
    await user.click(
      screen.getByRole("combobox", { name: "Items to show per page" }),
    );
    expect(
      (await screen.findAllByRole("option")).map((o) => o.textContent),
    ).toEqual(["10 per page", "25 per page"]);
  });

  it("shows no pager for ten rows", () => {
    teamState.members = Array.from({ length: 10 }, (_, i) =>
      member({ userId: `usr-${i}`, email: `m${i}@example.com` }),
    );
    render(<TeamPanel />);
    expect(screen.queryByRole("button", { name: "Next page" })).toBeNull();
  });

  it("searches invites as well as members, by email or usr- id", async () => {
    teamState.members = [me, dev];
    teamState.invites = [invite({ email: "pending@example.com" })];
    render(<TeamPanel />);
    const user = userEvent.setup();
    const search = screen.getByRole("searchbox", { name: "Search members" });

    await user.type(search, "PENDING");
    expect(shownEmails()).toEqual([expect.stringContaining("pending@")]);

    await user.clear(search);
    await user.type(search, "usr-dev");
    expect(shownEmails()).toEqual([expect.stringContaining("dev@")]);
  });

  it("offers to invite a searched address nobody has, and resets any other search", async () => {
    teamState.members = [me];
    render(<TeamPanel />);
    const user = userEvent.setup();
    const search = screen.getByRole("searchbox", { name: "Search members" });

    await user.type(search, "nobody");
    await press(user, screen.getByRole("button", { name: "Reset search" }));
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
    expect(shownEmails()).toHaveLength(1);

    await user.type(search, "  new@example.com ");
    expect(screen.getByRole("status")).toHaveTextContent("No matching results");
    expect(lastInviteProp("open")).toBe(false);
    await user.click(
      screen.getByRole("button", { name: "Invite new@example.com" }),
    );
    expect(lastInviteProp("open")).toBe(true);
    expect(lastInviteProp("initialEmails")).toEqual(["new@example.com"]);
  });

  it("offers a member who cannot invite only Reset search", async () => {
    teamState.canManage = false;
    teamState.members = [otherAdmin, { ...dev, isSelf: true }];
    render(<TeamPanel />);
    await userEvent
      .setup()
      .type(
        screen.getByRole("searchbox", { name: "Search members" }),
        "new@example.com",
      );
    expect(screen.queryByRole("button", { name: /^Invite / })).toBeNull();
    expect(
      screen.getByRole("button", { name: "Reset search" }),
    ).toBeInTheDocument();
  });
});

// w10/m1107: each row's menu is Render's, and each ending asks first in
// Render's dialog.
describe("row menus and their dialogs (w10/m1107)", () => {
  it("gives an invite Resend invite and Cancel invite, and resends at once", async () => {
    teamState.members = [me, dev];
    teamState.invites = [invite({ id: "inv-9", email: "late@example.com" })];
    resendInvite.mockResolvedValue(true);
    render(<TeamPanel />);

    expect(await menuItems("late@example.com")).toEqual([
      "Resend invite",
      "Cancel invite",
    ]);
    const user = await openMenu("late@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Resend invite" }));
    expect(resendInvite).toHaveBeenCalledWith("inv-9");
    // The resend answer carries the whole invite, so its row updates itself.
    expect(refetch).not.toHaveBeenCalled();
  });

  it("asks before cancelling an invite, in Render's words", async () => {
    teamState.members = [me, dev];
    const carol = invite();
    teamState.invites = [carol];
    render(<TeamPanel />);

    let user = await openMenu("carol@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Cancel invite" }));
    let dialog = screen.getByRole("dialog", { name: "Cancel invite?" });
    expect(dialog).toHaveTextContent(
      "If you cancel the invite, carol@example.com will no longer be able to join your workspace.",
    );
    expect(within(dialog).getByText("carol@example.com").tagName).toBe(
      "STRONG",
    );
    // Close cancels nothing.
    await user.click(
      within(dialog).getAllByRole("button", { name: "Close" })[0]!,
    );
    expect(revokeInvite).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    user = await openMenu("carol@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Cancel invite" }));
    dialog = screen.getByRole("dialog", { name: "Cancel invite?" });
    await user.click(
      within(dialog).getByRole("button", { name: "Cancel invite" }),
    );
    expect(revokeInvite).toHaveBeenCalledWith(carol);
    expect(refetch).toHaveBeenCalled();
    await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("keeps the dialog open with the reason when cancelling fails", async () => {
    teamState.members = [me];
    teamState.invites = [invite()];
    revokeInvite.mockResolvedValue("invite not found");
    render(<TeamPanel />);

    const user = await openMenu("carol@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Cancel invite" }));
    const dialog = screen.getByRole("dialog", { name: "Cancel invite?" });
    await user.click(
      within(dialog).getByRole("button", { name: "Cancel invite" }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "An error occurred.invite not found",
    );
    expect(refetch).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("removes another member after Render's Remove team member dialog", async () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    expect(await menuItems("dev@example.com")).toEqual(["Remove team member"]);
    const user = await openMenu("dev@example.com");
    await user.click(
      screen.getByRole("menuitem", { name: "Remove team member" }),
    );
    const dialog = screen.getByRole("dialog", { name: "Remove team member?" });
    // The member, their role, and what removing them costs (w2/m163).
    expect(dialog).toHaveTextContent("dev@example.comDeveloper");
    expect(dialog).toHaveTextContent(
      "This member will lose access to resources in this workspace.",
    );
    expect(dialog).toHaveTextContent(
      "Make sure to update any services or workflows that rely on dev@example.com's Git credentials or API keys.",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Remove team member" }),
    );
    // Keyed by the usr- id (w9/m1016), never the raw subject.
    expect(removeMember).toHaveBeenCalledWith(dev);
    expect(refetch).toHaveBeenCalled();
  });

  // w28-routine/008: on a phone a long address widened the dialog past the
  // screen.
  it("lets a long address wrap anywhere in the Remove team member dialog", async () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    const user = await openMenu("dev@example.com");
    await user.click(
      screen.getByRole("menuitem", { name: "Remove team member" }),
    );
    expectWrapsAnywhere(screen.getByRole("dialog"), "dev@example.com", 2);
  });

  it("leaves from your own row after Render's Leave workspace dialog", async () => {
    teamState.members = [me, otherAdmin];
    render(<TeamPanel />);

    expect(await menuItems("me@example.com")).toEqual(["Leave workspace"]);
    const user = await openMenu("me@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Leave workspace" }));
    const dialog = screen.getByRole("dialog", { name: "Leave workspace?" });
    expect(dialog).toHaveTextContent("Acme");
    expect(dialog).toHaveTextContent(
      "You will lose access to this workspace’s resources.",
    );
    expect(leave).not.toHaveBeenCalled();
    await user.click(
      within(dialog).getByRole("button", { name: "Leave workspace" }),
    );
    expect(leave).toHaveBeenCalledTimes(1);
    expect(removeMember).not.toHaveBeenCalled();
  });

  it("shows the only Admin Render's last-admin dialog instead of leaving", async () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    const user = await openMenu("me@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Leave workspace" }));
    const dialog = screen.getByRole("dialog", {
      name: "Workspaces must have at least one admin",
    });
    expect(dialog).toHaveTextContent(
      "To leave the workspace, first assign another member the admin role.",
    );
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    await vi.waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(leave).not.toHaveBeenCalled();
  });

  it("puts Leave workspace on your own row only", async () => {
    teamState.members = [me, otherAdmin, dev];
    render(<TeamPanel />);
    expect(await menuItems("a2@example.com")).toEqual(["Remove team member"]);
    expect(await menuItems("dev@example.com")).toEqual(["Remove team member"]);
    expect(await menuItems("me@example.com")).toEqual(["Leave workspace"]);
  });

  it("gives a workspace's only member no row menu", () => {
    teamState.members = [me];
    teamState.invites = [invite()];
    render(<TeamPanel />);
    expect(
      screen.queryByRole("button", { name: "Actions for me@example.com" }),
    ).toBeNull();
    // An invite still has its own.
    expect(
      screen.getByRole("button", { name: "Actions for carol@example.com" }),
    ).toBeInTheDocument();
  });
});

// w10/m1106: a role chosen in a row's select follows Render's role state
// machine — the only Admin gets the last-Admin dialog, another member's change
// below Admin applies at once, and your own row or a promotion to Admin asks
// first with Render's words.
describe("role changes follow Render's dialogs (w10/m1106)", () => {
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

  it("asks when Enter chose the role, too (w3-routine/333)", async () => {
    teamState.members = [me, dev];
    const user = userEvent.setup();
    render(<TeamPanel />);

    await user.click(
      screen.getByRole("combobox", { name: "Role for dev@example.com" }),
    );
    await user.keyboard("{ArrowDown}");
    expect(screen.getByRole("option", { name: "Admin" })).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(
      screen.getByRole("dialog", {
        name: "Update this member’s role to admin",
      }),
    ).toBeInTheDocument();
    expect(changeRole).not.toHaveBeenCalled();
  });

  it("lets a long address wrap anywhere in the role dialog", async () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    await choose("dev@example.com", "Admin");
    expectWrapsAnywhere(screen.getByRole("dialog"), "dev@example.com", 1);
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

// w3-routine/368: a role list is off while its change is saved, and a control
// that is off cannot keep the focus.
describe("the focus after a role chosen by keyboard (w3-routine/368)", () => {
  const roleList = (identity: string) =>
    screen.getByRole("combobox", { name: `Role for ${identity}` });

  /** Opens a role list by keyboard and presses `keys` in it. `answer` is the
   *  API's, later: whether the change was saved. */
  async function choose(identity: string, keys: string) {
    let answer!: (saved: boolean) => void;
    changeRole.mockReturnValue(
      new Promise<boolean>((resolve) => (answer = resolve)),
    );
    const user = userEvent.setup();
    act(() => roleList(identity).focus());
    await user.keyboard("{Enter}");
    await user.keyboard(keys);
    return { user, answer: (saved: boolean) => act(async () => answer(saved)) };
  }

  it.each([
    ["saved", true],
    ["refused", false],
  ])("is on the member's role list once a change is %s", async (_, saved) => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    const { answer } = await choose("dev@example.com", "{Home}{Enter}");
    expect(changeRole).toHaveBeenCalledWith(dev, "VIEWER");
    expect(roleList("dev@example.com")).toBeDisabled();
    expect(document.body).toHaveFocus();

    await answer(saved);
    expect(roleList("dev@example.com")).toHaveFocus();
  });

  it("stays where the person has moved it meanwhile", async () => {
    teamState.members = [me, dev];
    render(<TeamPanel />);

    const { user, answer } = await choose("dev@example.com", "{Home}{Enter}");
    await user.tab();
    const moved = document.activeElement;
    expect(moved).not.toBe(document.body);

    await answer(true);
    expect(roleList("dev@example.com")).toBeEnabled();
    expect(moved).toHaveFocus();
  });

  /** Twelve members sorted by role, three of them Viewers, the last ones. */
  async function renderByRole() {
    teamState.members = Array.from({ length: 12 }, (_, i) =>
      member({
        userId: `usr-${i}`,
        email: `m${String(i).padStart(2, "0")}@example.com`,
        role: i < 9 ? "DEVELOPER" : "VIEWER",
      }),
    );
    const { rerender } = render(<TeamPanel />);
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^Role/ }));
    /** The refetch after the change: the member has the role now. */
    const refetched = (userId: string, role: Role) => {
      teamState.members = teamState.members.map((m) =>
        m.userId === userId ? { ...m, role } : m,
      );
      rerender(<TeamPanel />);
    };
    return { user, refetched };
  }

  it("goes with the member's row when the change moves it", async () => {
    const { refetched } = await renderByRole();
    const { answer } = await choose("m00@example.com", "{Home}{Enter}");
    await answer(true);
    expect(shownEmails()[0]).toContain("m00@");

    refetched("usr-0", "VIEWER");
    expect(shownEmails()[8]).toContain("m00@");
    expect(roleList("m00@example.com")).toHaveFocus();
  });

  it("goes on to the row that came in its place when the change moves it to another page", async () => {
    const { user, refetched } = await renderByRole();
    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(shownEmails()).toEqual([
      expect.stringContaining("m10@"),
      expect.stringContaining("m11@"),
    ]);

    const { answer } = await choose("m10@example.com", "{End}{Enter}");
    await answer(true);
    expect(roleList("m10@example.com")).toHaveFocus();

    refetched("usr-10", "BILLING");
    expect(shownEmails()).toEqual([
      expect.stringContaining("m09@"),
      expect.stringContaining("m11@"),
    ]);
    expect(roleList("m09@example.com")).toHaveFocus();
  });

  it("stays in the dialog that asks first, and is on the role list after it", async () => {
    teamState.members = [me, dev];
    render(
      <>
        <FocusKeeper />
        <TeamPanel />
      </>,
    );

    const { user, answer } = await choose(
      "dev@example.com",
      "{ArrowDown}{Enter}",
    );
    const update = screen.getByRole("button", { name: "Update" });
    expect(screen.getByRole("dialog")).toContainElement(
      document.activeElement as HTMLElement,
    );
    await press(user, update);
    expect(changeRole).toHaveBeenCalledWith(dev, "ADMIN");

    await answer(true);
    await vi.waitFor(() => expect(roleList("dev@example.com")).toHaveFocus());
  });
});
