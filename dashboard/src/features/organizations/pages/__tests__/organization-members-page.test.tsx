import { describe, expect, it, vi, beforeEach } from "vitest";
import { useSyncExternalStore, type ReactNode } from "react";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { OrganizationMembersPage } from "@/features/organizations/pages/organization-members-page";
import { OrganizationMembersRouteSkeleton } from "@/features/organizations/components/organization-route-skeletons";
import { useOrganizations } from "@/features/organizations/hooks/use-organizations";
import type { UseOrganizationResult } from "@/features/organizations/hooks/use-organization";
import type {
  OrganizationInvite,
  OrganizationMember,
  UseOrganizationMembersResult,
} from "@/features/organizations/hooks/use-organization-members";
import {
  orgWorkspace,
  organization,
  KNOWN_FROM,
  pageStructure,
  renderPendingAtOrgRoute,
  renderAtOrgRoute,
  sessionFor,
  type CallerSession,
} from "@/features/organizations/__tests__/org-fixtures";
import {
  toOrganizationRole,
  type Organization,
  type OrganizationRole,
} from "@/features/organizations/types";

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

// The org's login check reads through Apollo (w7/m466); these pages' tests
// stand for a caller the org does not refuse.
vi.mock("@/features/organizations/hooks/use-organization-login-check", () => ({
  useOrganizationLoginCheck: () => null,
}));

let orgState: UseOrganizationResult;
vi.mock("@/features/organizations/hooks/use-organization", () => ({
  useOrganization: () => orgState,
}));

// View details asks bex-api for a member's login status only for an Owner.
const authStatusHook = vi.fn();
vi.mock("@/features/organizations/hooks/use-org-user-auth-status", () => ({
  useOrgUserAuthStatus: (...args: [string, string, boolean]) => {
    authStatusHook(...args);
    return {
      status: args[2]
        ? {
            __typename: "OrgUserAuthStatus",
            is2FAEnabled: true,
            loginMethodStatuses: [
              {
                __typename: "LoginMethodStatus",
                method: "pwd",
                signedIn: true,
              },
            ],
          }
        : undefined,
      loading: false,
    };
  },
}));

let membersState: UseOrganizationMembersResult;
const membersHook = vi.fn();
// The page reads the list again when a test changes it (an invite sent or
// cancelled elsewhere), as Apollo's cache would have it re-render.
const membersListeners = new Set<() => void>();
function setMembers(next: UseOrganizationMembersResult) {
  act(() => {
    membersState = next;
    membersListeners.forEach((listener) => listener());
  });
}
vi.mock("@/features/organizations/hooks/use-organization-members", () => ({
  useOrganizationMembers: (...args: unknown[]) => {
    membersHook(...args);
    return useSyncExternalStore(
      (listener) => {
        membersListeners.add(listener);
        return () => membersListeners.delete(listener);
      },
      () => membersState,
    );
  },
}));

const changeRole = vi.fn(async (..._args: unknown[]) => true);
const remove = vi.fn(
  async (..._args: unknown[]): Promise<string | null> => null,
);
const cancelInvite = vi.fn(
  async (..._args: unknown[]): Promise<string | null> => null,
);
vi.mock(
  "@/features/organizations/hooks/use-organization-member-actions",
  () => ({
    useOrganizationMemberActions: () => ({
      changeRole,
      remove,
      cancelInvite,
      busy: null,
    }),
    useInviteOrganizationMember: () => ({
      invite: vi.fn(),
      busy: false,
      problem: null,
      clearProblem: vi.fn(),
    }),
  }),
);

const member = (
  subject: string,
  email: string,
  role: OrganizationRole,
  workspaces: string[] = [],
  isSelf = false,
): OrganizationMember => ({
  __typename: "OrganizationMember",
  userId: `usr-${subject}`,
  email,
  role,
  createdAt: null,
  workspaces,
  workspaceRoles: workspaces.map((workspaceId) => ({
    __typename: "OrganizationMemberWorkspace" as const,
    workspaceId,
    role: "DEVELOPER",
  })),
  isSelf,
  avatarDownload: null,
});

const PEOPLE = (selfRole: OrganizationRole) => [
  member("sub-me", "me@example.com", selfRole, ["tea-hq"], true),
  member("sub-ada", "ada@example.com", "OWNER", ["tea-hq"]),
  member("sub-bob", "bob@example.com", "MEMBER", ["tea-web", "tea-ml"]),
  member("sub-gus", "gus@example.com", "GUEST", ["tea-web"]),
];

const INVITE: OrganizationInvite = {
  __typename: "OrganizationInvite",
  id: "inv-1",
  email: "new@example.com",
  role: "OWNER",
  expiresAt: null,
  createdAt: null,
};

const DAY = 24 * 60 * 60 * 1000;
const invite = (
  id: string,
  email: string,
  expiresInDays: number | null,
  role: OrganizationRole = "MEMBER",
): OrganizationInvite => ({
  __typename: "OrganizationInvite",
  id,
  email,
  role,
  expiresAt:
    expiresInDays === null
      ? null
      : new Date(Date.now() + expiresInDays * DAY).toISOString(),
  createdAt: null,
});

function members(
  overrides: Partial<UseOrganizationMembersResult> = {},
): UseOrganizationMembersResult {
  return {
    members: [],
    invites: [],
    loading: false,
    forbidden: false,
    failed: false,
    ...overrides,
  };
}

function ready(org: Organization): UseOrganizationResult {
  return {
    organization: org,
    role: toOrganizationRole(org.viewerRole),
    loading: false,
    notFound: false,
    workspaceName: (id) => org.workspaces.find((w) => w.id === id)?.name,
  };
}

beforeEach(() => {
  changeRole.mockClear();
  remove.mockReset().mockResolvedValue(null);
  cancelInvite.mockReset().mockResolvedValue(null);
  membersHook.mockClear();
  authStatusHook.mockClear();
  vi.mocked(useOrganizations).mockReturnValue({
    organizations: [],
  });
});

async function renderPage(
  role: OrganizationRole,
  session: CallerSession | null = null,
  allowedLoginMethods: string[] = [],
) {
  orgState = ready({ ...organization(role), allowedLoginMethods });
  const view = renderAtOrgRoute(
    "members",
    <OrganizationMembersPage organizationId="org-1" />,
    session,
  );
  await screen.findByRole("heading", { level: 1, name: "Acme" });
  return view;
}

/** A member's row, found by the link its email is (w1/160). */
function row(email: string) {
  const found = screen.getByRole("link", { name: email }).closest("tr");
  if (!found) throw new Error(`no row for ${email}`);
  return found;
}

/** The items of `email`'s row menu, opened; Escape closes it. */
async function menuItems(
  user: ReturnType<typeof userEvent.setup>,
  email: string,
) {
  await user.click(
    screen.getByRole("button", { name: `Actions for ${email}` }),
  );
  return screen.getAllByRole("menuitem");
}

const names = (items: HTMLElement[]) => items.map((item) => item.textContent);

/** A cell's words, without an avatar's monogram letter. */
function words(cell: HTMLElement) {
  const copy = cell.cloneNode(true) as HTMLElement;
  copy
    .querySelectorAll("[data-slot=monogram]")
    .forEach((node) => node.remove());
  return copy.textContent;
}

/** The Members table's rows as their email and Workspaces cells' words. */
function cells(panel: HTMLElement) {
  return within(panel)
    .getAllByRole("row")
    .slice(1)
    .map((r) => within(r).getAllByRole("cell").slice(0, 2).map(words));
}

/** The badges on a row, in order. */
const badges = (found: HTMLElement) =>
  [...found.querySelectorAll("[data-slot=badge]")].map(
    (badge) => badge.textContent,
  );

describe("OrganizationMembersPage (w7/m464)", () => {
  // w10/075: Render's Members tab has no Role column. It badges an Owner and
  // a Guest beside the email, says "(you)" on your own row, and counts each
  // member's workspaces.
  it("shows each member's email with Render's badges and workspace count, and Render's menu on everyone but themselves", async () => {
    membersState = members({ members: PEOPLE("OWNER"), invites: [INVITE] });
    await renderPage("OWNER");
    expect(membersHook).toHaveBeenCalledWith("org-1", true);

    const table = screen.getByRole("tabpanel", { name: "Members" });
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((head) => head.textContent),
    ).toEqual(["Member email", "Workspaces", "Actions"]);
    // Each row: the email with its badge (or "(you)"), then the count.
    expect(cells(table)).toEqual([
      ["ada@example.comOwner", "1"],
      ["bob@example.com", "2"],
      ["gus@example.comGuest", "1"],
      ["me@example.com(you)Owner", "1"],
    ]);
    // "(you)" is text, not a badge; a Member has no badge.
    const self = row("me@example.com");
    expect(within(self).queryByText("You")).toBeNull();
    expect(badges(self)).toEqual(["Owner"]);
    expect(badges(row("bob@example.com"))).toEqual([]);
    expect(badges(row("gus@example.com"))).toEqual(["Guest"]);
    // No role select anywhere: roles change from the row menu.
    expect(screen.queryByRole("combobox")).toBeNull();

    const user = userEvent.setup();
    // Their own row's menu only opens their details.
    expect(names(await menuItems(user, "me@example.com"))).toEqual([
      "View details",
    ]);
    await user.keyboard("{Escape}");
    for (const [email, items] of [
      [
        "ada@example.com",
        ["View details", "Demote from owner", "Remove member"],
      ],
      [
        "bob@example.com",
        ["View details", "Promote to owner", "Make guest", "Remove member"],
      ],
      [
        "gus@example.com",
        ["View details", "Promote to owner", "Make member", "Remove member"],
      ],
    ] as const) {
      expect(names(await menuItems(user, email))).toEqual(items);
      await user.keyboard("{Escape}");
    }

    expect(screen.getByRole("button", { name: "Invite" })).toBeInTheDocument();
  });

  it("searches the members on their email, with Render's empty search and Reset search", async () => {
    membersState = members({ members: PEOPLE("OWNER") });
    await renderPage("OWNER");
    const user = userEvent.setup();
    const table = () => screen.getByRole("tabpanel", { name: "Members" });
    const search = screen.getByRole("searchbox", { name: "Search members" });
    expect(search).toHaveAttribute("placeholder", "Search members");

    await user.type(search, "  BOB");
    expect(cells(table())).toEqual([["bob@example.com", "2"]]);
    await user.clear(search);
    // A Guest's workspace name is not their email: nothing matches it.
    await user.type(search, "acme-web");
    expect(within(table()).queryByRole("table")).toBeNull();
    const empty = within(table()).getByRole("status");
    expect(empty).toHaveTextContent("No matching results");

    await user.click(
      within(empty).getByRole("button", { name: "Reset search" }),
    );
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
    expect(cells(table())).toHaveLength(4);
  });

  it("sorts by Member email first, and by either column either way round", async () => {
    membersState = members({
      members: [
        ...PEOPLE("OWNER"),
        member("sub-amy", "amy@example.com", "MEMBER", [
          "tea-hq",
          "tea-web",
          "tea-ml",
        ]),
      ],
    });
    await renderPage("OWNER");
    const user = userEvent.setup();
    const table = () => screen.getByRole("tabpanel", { name: "Members" });
    const emails = () => cells(table()).map(([email]) => email);
    const head = (name: string) =>
      within(table()).getByRole("columnheader", { name });

    expect(head("Member email")).toHaveAttribute("aria-sort", "ascending");
    expect(head("Workspaces")).toHaveAttribute("aria-sort", "none");
    expect(emails()).toEqual([
      "ada@example.comOwner",
      "amy@example.com",
      "bob@example.com",
      "gus@example.comGuest",
      "me@example.com(you)Owner",
    ]);

    await user.click(
      within(table()).getByRole("button", { name: "Member email" }),
    );
    expect(head("Member email")).toHaveAttribute("aria-sort", "descending");
    expect(emails()).toEqual([
      "me@example.com(you)Owner",
      "gus@example.comGuest",
      "bob@example.com",
      "amy@example.com",
      "ada@example.comOwner",
    ]);

    // Workspaces sorts by the count, fewest first, ties by email.
    await user.click(
      within(table()).getByRole("button", { name: "Workspaces" }),
    );
    expect(head("Workspaces")).toHaveAttribute("aria-sort", "ascending");
    expect(cells(table())).toEqual([
      ["ada@example.comOwner", "1"],
      ["gus@example.comGuest", "1"],
      ["me@example.com(you)Owner", "1"],
      ["bob@example.com", "2"],
      ["amy@example.com", "3"],
    ]);
    await user.click(
      within(table()).getByRole("button", { name: "Workspaces" }),
    );
    expect(cells(table())).toEqual([
      ["amy@example.com", "3"],
      ["bob@example.com", "2"],
      ["ada@example.comOwner", "1"],
      ["gus@example.comGuest", "1"],
      ["me@example.com(you)Owner", "1"],
    ]);
  });

  // Render's Members page: Members and Pending invites tabs, the latter
  // disabled while there are none and left when the last invite goes.
  it("puts the invites on their own tab, disabled while there are none", async () => {
    membersState = members({ members: PEOPLE("OWNER") });
    await renderPage("OWNER");
    const user = userEvent.setup();
    expect(screen.getByRole("tab", { name: "Members" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByRole("tab", { name: "Pending invites" })).toBeDisabled();

    setMembers(
      members({
        members: PEOPLE("OWNER"),
        invites: [
          invite("inv-z", "zed@example.com", 6),
          invite("inv-a", "amy@example.com", -2, "OWNER"),
        ],
      }),
    );
    const invitesTab = screen.getByRole("tab", { name: "Pending invites" });
    expect(invitesTab).toBeEnabled();
    expect(screen.queryByText("zed@example.com")).toBeNull();
    await user.click(invitesTab);

    const table = screen.getByRole("tabpanel", { name: "Pending invites" });
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((head) => head.textContent),
    ).toEqual(["Email", "Invite expiry", "Actions"]);
    // By email first; an invite to be an Owner says so; the expiry reads
    // from now, its instant on hover.
    const rows = within(table).getAllByRole("row").slice(1);
    expect(
      rows.map((r) => within(r).getAllByRole("cell")[0].textContent),
    ).toEqual(["amy@example.comOwner", "zed@example.com"]);
    expect(within(rows[0]).getByText("2 days ago")).toHaveAttribute("datetime");
    expect(within(rows[1]).getByText("in 6 days")).toBeInTheDocument();
    // Invite expiry sorts too, soonest first.
    await user.click(
      within(table).getByRole("button", { name: "Invite expiry" }),
    );
    expect(
      within(table)
        .getAllByRole("row")
        .slice(1)
        .map((r) => within(r).getAllByRole("cell")[0].textContent),
    ).toEqual(["amy@example.comOwner", "zed@example.com"]);
    await user.click(
      within(table).getByRole("button", { name: "Invite expiry" }),
    );
    expect(
      within(table)
        .getAllByRole("row")
        .slice(1)
        .map((r) => within(r).getAllByRole("cell")[0].textContent),
    ).toEqual(["zed@example.com", "amy@example.comOwner"]);

    // The last invite going takes the page back to Members.
    setMembers(members({ members: PEOPLE("OWNER") }));
    expect(screen.getByRole("tab", { name: "Members" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByRole("tab", { name: "Pending invites" })).toBeDisabled();
    expect(row("bob@example.com")).toBeInTheDocument();
  });

  it("cancels an invite only after Render's Cancel invite?, keeping a refusal in the dialog", async () => {
    membersState = members({ members: PEOPLE("OWNER"), invites: [INVITE] });
    await renderPage("OWNER");
    const user = userEvent.setup();
    await user.click(screen.getByRole("tab", { name: "Pending invites" }));
    await user.click(
      screen.getByRole("button", { name: "Actions for new@example.com" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Cancel invite" }));
    expect(cancelInvite).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("alertdialog", {
      name: "Cancel invite?",
    });
    expect(dialog).toHaveAccessibleDescription(
      "If you cancel the invite sent to new@example.com they will no longer be able to join your organization.",
    );

    cancelInvite.mockResolvedValueOnce("The invite is gone.");
    await user.click(
      within(dialog).getByRole("button", { name: "Cancel invite" }),
    );
    expect(cancelInvite).toHaveBeenCalledWith("inv-1", "new@example.com");
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "The invite is gone.",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Cancel invite" }),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(cancelInvite).toHaveBeenCalledTimes(2);
  });

  it("promotes only after Render's Promote this member?, and demotes at once as Render does", async () => {
    membersState = members({ members: PEOPLE("OWNER") });
    await renderPage("OWNER");
    const user = userEvent.setup();

    await menuItems(user, "bob@example.com");
    await user.click(
      screen.getByRole("menuitem", { name: "Promote to owner" }),
    );
    expect(changeRole).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("alertdialog", {
      name: "Promote this member?",
    });
    expect(dialog).toHaveTextContent("Confirm you want to promote");
    expect(dialog).toHaveTextContent(
      "Promoting bob@example.com to Owner will give them access to sensitive organization information.",
    );
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(changeRole).not.toHaveBeenCalled();

    await menuItems(user, "bob@example.com");
    await user.click(
      screen.getByRole("menuitem", { name: "Promote to owner" }),
    );
    await user.click(
      await screen.findByRole("button", { name: "Promote to Owner" }),
    );
    expect(changeRole).toHaveBeenCalledWith(
      "usr-sub-bob",
      "bob@example.com",
      "promote",
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());

    changeRole.mockClear();
    await menuItems(user, "ada@example.com");
    await user.click(
      screen.getByRole("menuitem", { name: "Demote from owner" }),
    );
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(changeRole).toHaveBeenCalledWith(
      "usr-sub-ada",
      "ada@example.com",
      "demote",
    );

    changeRole.mockClear();
    await menuItems(user, "gus@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Make member" }));
    expect(changeRole).toHaveBeenCalledWith(
      "usr-sub-gus",
      "gus@example.com",
      "member",
    );
  });

  it("disables a Guest's Promote to owner while the org's login methods leave out password", async () => {
    membersState = members({ members: PEOPLE("OWNER") });
    await renderPage("OWNER", null, ["google"]);
    const user = userEvent.setup();
    await menuItems(user, "gus@example.com");
    expect(
      screen.getByRole("menuitem", { name: "Promote to owner" }),
    ).toHaveAttribute("aria-disabled", "true");
    await user.keyboard("{Escape}");
    await menuItems(user, "bob@example.com");
    expect(
      screen.getByRole("menuitem", { name: "Promote to owner" }),
    ).not.toHaveAttribute("aria-disabled");
  });

  it("removes someone only once `sudo remove <email>` is typed, listing the workspaces they leave", async () => {
    membersState = members({ members: PEOPLE("OWNER") });
    await renderPage("OWNER");
    const user = userEvent.setup();
    await menuItems(user, "bob@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Remove member" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove this member?",
    });
    expect(dialog).toHaveTextContent("Confirm you want to remove");
    expect(dialog).toHaveTextContent(
      "Removing bob@example.com from your organization will also remove them from all organization workspaces:",
    );
    // Their workspaces by name.
    expect(
      within(dialog)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["Aacme-mlDeveloper", "Aacme-webDeveloper"]);
    expect(dialog).toHaveTextContent(
      "Type sudo remove bob@example.com below to confirm.",
    );

    const confirm = within(dialog).getByRole("button", {
      name: "Remove member",
    });
    const field = within(dialog).getByLabelText("Sudo Command");
    expect(confirm).toBeDisabled();
    await user.type(field, "sudo remove bob@example");
    expect(confirm).toBeDisabled();
    await user.type(field, ".com");
    expect(confirm).toBeEnabled();

    remove.mockResolvedValueOnce("They're the last admin of acme-web.");
    await user.click(confirm);
    expect(remove).toHaveBeenCalledWith("usr-sub-bob", "bob@example.com");
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "They're the last admin of acme-web.",
    );
    await user.click(confirm);
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());

    // Opened again, it starts without the typed command.
    await menuItems(user, "bob@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Remove member" }));
    expect(
      within(
        await screen.findByRole("alertdialog", { name: "Remove this member?" }),
      ).getByRole("button", { name: "Remove member" }),
    ).toBeDisabled();
  });

  it("says a member with no workspace has none to lose", async () => {
    membersState = members({
      members: [
        PEOPLE("OWNER")[0],
        member("sub-new", "new@example.com", "MEMBER"),
      ],
    });
    await renderPage("OWNER");
    const user = userEvent.setup();
    await menuItems(user, "new@example.com");
    await user.click(screen.getByRole("menuitem", { name: "Remove member" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove this member?",
    });
    expect(dialog).toHaveTextContent("No workspaces");
    expect(dialog).toHaveTextContent(
      "This member has not been invited to a workspace.",
    );
  });

  // w1/160: Render draws each member's email as a link (`href="#<member
  // id>"`) that opens the row menu's View details in place.
  it("opens a member's details from their email, by click and by keyboard, and gives the focus back", async () => {
    membersState = members({ members: PEOPLE("OWNER") });
    await renderPage("OWNER");
    const user = userEvent.setup();
    const email = screen.getByRole("link", { name: "bob@example.com" });
    expect(email).toHaveAttribute("href", "#usr-sub-bob");

    await user.click(email);
    const dialog = await screen.findByRole("dialog", {
      name: "bob@example.com",
    });
    // An Owner sees the member's login status, as from the row menu.
    expect(authStatusHook).toHaveBeenLastCalledWith(
      "org-1",
      "usr-sub-bob",
      true,
    );
    expect(dialog).toHaveTextContent("Login & Authentication Status");
    expect(dialog).toHaveTextContent("acme-web");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(email).toHaveFocus());

    await user.keyboard("{Enter}");
    expect(
      await screen.findByRole("dialog", { name: "bob@example.com" }),
    ).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(email).toHaveFocus());

    // The row menu's View details gives the focus back to the menu.
    const menu = within(row("bob@example.com")).getByRole("button", {
      name: "Actions for bob@example.com",
    });
    await user.click(menu);
    await user.click(screen.getByRole("menuitem", { name: "View details" }));
    expect(
      await screen.findByRole("dialog", { name: "bob@example.com" }),
    ).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(menu).toHaveFocus());
  });

  it("opens a Member's view of someone's details from their email, with no login status", async () => {
    membersState = members({ members: PEOPLE("MEMBER") });
    await renderPage("MEMBER");
    const user = userEvent.setup();
    await user.click(screen.getByRole("link", { name: "bob@example.com" }));
    const dialog = await screen.findByRole("dialog", {
      name: "bob@example.com",
    });
    expect(dialog).toHaveTextContent("acme-web");
    expect(dialog).not.toHaveTextContent("Login & Authentication Status");
    expect(authStatusHook).toHaveBeenCalled();
    expect(
      authStatusHook.mock.calls.every(([, , canView]) => canView === false),
    ).toBe(true);
  });

  it("shows a Member the list read-only, without invites or controls", async () => {
    membersState = members({ members: PEOPLE("MEMBER") });
    await renderPage("MEMBER");
    expect(membersHook).toHaveBeenCalledWith("org-1", false);
    expect(screen.getByRole("tab", { name: "Pending invites" })).toBeDisabled();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("button", { name: /Remove/ })).toBeNull();
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: "Actions for ada@example.com" }),
    );
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual(["View details"]);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
    expect(badges(row("ada@example.com"))).toEqual(["Owner"]);
    expect(badges(row("gus@example.com"))).toEqual(["Guest"]);
    // A Member's own row says "(you)" and carries no badge.
    expect(row("me@example.com")).toHaveTextContent("me@example.com(you)");
    expect(badges(row("me@example.com"))).toEqual([]);
  });

  it("tells a Guest that only Owners and Members see the members", async () => {
    membersState = members({ forbidden: true });
    orgState = ready(
      organization("GUEST", [
        orgWorkspace({ id: "tea-web", name: "acme-web" }),
      ]),
    );
    renderAtOrgRoute(
      "members",
      <OrganizationMembersPage organizationId="org-1" />,
    );
    expect(
      await screen.findByText("Members are hidden from Guests"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Only Owners and Members of the organization can see who belongs to it.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
    expect(
      document.querySelector("[data-slot=member-details-link]"),
    ).toBeNull();
  });

  // The route's pending frame is the ready page's structure: the header, the
  // navigation, the card and its Owner action, and the caller's own row (or
  // a Guest's refusal), read from the org the client already holds (w4/706),
  // with the caller's own email from the session (w1/185).
  it.each(
    (["OWNER", "MEMBER", "GUEST"] as const).flatMap((role) =>
      KNOWN_FROM.map((knownFrom) => [role, knownFrom] as const),
    ),
  )(
    "previews the ready page for an %s known from the %s",
    async (role, knownFrom) => {
      const session = sessionFor("me@example.com");
      // The caller is in the org's workspaces the org says they are in,
      // whose count their row's frame shows.
      const own = organization(role)
        .workspaces.filter((workspace) => workspace.viewerIsMember)
        .map((workspace) => workspace.id);
      membersState =
        role === "GUEST"
          ? members({ forbidden: true })
          : members({
              members: [member("sub-me", "me@example.com", role, own, true)],
            });
      const ready = await renderPage(role, session);
      const readyStructure = pageStructure(ready.container);
      const readyText = ready.container.querySelector(
        "[data-slot=card-content]",
      )?.textContent;
      ready.unmount();

      const pending = renderPendingAtOrgRoute(
        "members",
        <OrganizationMembersRouteSkeleton />,
        organization(role),
        knownFrom,
        session,
      );
      await waitFor(() =>
        expect(
          pending.container.querySelector(
            '[data-route-skeleton="organization-members"]',
          ),
        ).not.toBeNull(),
      );
      expect(pageStructure(pending.container)).toEqual(readyStructure);
      if (role === "GUEST") {
        expect(
          pending.container.querySelector("[data-slot=card-content]")
            ?.textContent,
        ).toBe(readyText);
      }
    },
  );

  // w1/185: at 390 px the frame's own row wrapped where the ready one did
  // not, because it laid out a placeholder email. A 36-character email wraps
  // at that width where the placeholder fits on one line.
  it("lays out the caller's own email from the session while the list loads", async () => {
    const email = "qa-20261119-w7094-member@example.com";
    membersState = members({ loading: true });
    const loading = await renderPage("OWNER", sessionFor(email));
    const frame = pageStructure(loading.container).rows;
    loading.unmount();
    expect(frame).toHaveLength(1);
    expect(frame[0]).toMatchObject({
      detailsWords: email,
      secondColumn: "1",
      badges: 1,
    });

    membersState = members({
      members: [member("sub-me", email, "OWNER", ["tea-hq"], true)],
    });
    const ready = await renderPage("OWNER", sessionFor(email));
    expect(pageStructure(ready.container).rows).toEqual(frame);
  });

  it("keeps the placeholder email in the frame without a session", async () => {
    const pending = renderPendingAtOrgRoute(
      "members",
      <OrganizationMembersRouteSkeleton />,
      organization("MEMBER"),
      "org list",
    );
    await waitFor(() =>
      expect(
        pending.container.querySelector(
          '[data-route-skeleton="organization-members"]',
        ),
      ).not.toBeNull(),
    );
    expect(pageStructure(pending.container).rows).toEqual([
      expect.objectContaining({
        detailsWords: "member@example.com",
        secondColumn: "0",
        badges: 0,
      }),
    ]);
  });
});
