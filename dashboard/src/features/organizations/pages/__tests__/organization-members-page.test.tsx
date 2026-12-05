import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { screen, waitFor, within } from "@testing-library/react";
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
vi.mock("@/features/organizations/hooks/use-organization-members", () => ({
  useOrganizationMembers: (...args: unknown[]) => {
    membersHook(...args);
    return membersState;
  },
}));

const changeRole = vi.fn(async () => true);
const remove = vi.fn(async () => true);
const revokeInvite = vi.fn(async () => true);
vi.mock(
  "@/features/organizations/hooks/use-organization-member-actions",
  () => ({
    useOrganizationMemberActions: () => ({
      changeRole,
      remove,
      revokeInvite,
      busy: null,
    }),
    useInviteOrganizationMember: () => ({
      invite: vi.fn(),
      busy: false,
      refusal: null,
      clearRefusal: vi.fn(),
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
  subject,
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
  remove.mockClear();
  revokeInvite.mockClear();
  membersHook.mockClear();
  authStatusHook.mockClear();
  vi.mocked(useOrganizations).mockReturnValue({
    organizations: [],
  });
});

async function renderPage(
  role: OrganizationRole,
  session: CallerSession | null = null,
) {
  orgState = ready(organization(role));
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

describe("OrganizationMembersPage (w7/m464)", () => {
  it("shows an Owner every role, a Guest's workspace, and the controls on everyone but themselves", async () => {
    membersState = members({ members: PEOPLE("OWNER"), invites: [INVITE] });
    await renderPage("OWNER");
    expect(membersHook).toHaveBeenCalledWith("org-1", true);

    const user = userEvent.setup();
    const self = row("me@example.com");
    expect(within(self).getByText("You")).toBeInTheDocument();
    expect(within(self).getByText("Owner")).toBeInTheDocument();
    expect(within(self).queryByRole("combobox")).toBeNull();
    // Their own row's menu only opens their details.
    await user.click(
      within(self).getByRole("button", { name: "Actions for me@example.com" }),
    );
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual(["View details"]);
    await user.keyboard("{Escape}");

    for (const [email, role] of [
      ["ada@example.com", "Owner"],
      ["bob@example.com", "Member"],
      ["gus@example.com", "Guest"],
    ]) {
      expect(
        within(row(email)).getByRole("combobox", {
          name: `Organization role for ${email}`,
        }),
      ).toHaveTextContent(role);
      await user.click(
        within(row(email)).getByRole("button", {
          name: `Actions for ${email}`,
        }),
      );
      expect(
        screen.getAllByRole("menuitem").map((item) => item.textContent),
      ).toEqual(["View details", "Remove member"]);
      await user.keyboard("{Escape}");
    }
    // A Guest's one workspace, by name; nobody else's list is shown.
    expect(
      within(row("gus@example.com")).getByText("Workspace: acme-web"),
    ).toBeInTheDocument();
    expect(within(row("bob@example.com")).queryByText(/Workspace:/)).toBeNull();

    expect(screen.getByRole("button", { name: "Invite" })).toBeInTheDocument();
    expect(screen.getByText("Pending invites")).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", {
        name: "Revoke",
        description: "new@example.com",
      }),
    );
    expect(revokeInvite).toHaveBeenCalledWith("inv-1", "new@example.com");
  });

  it("removes someone after the confirmation", async () => {
    membersState = members({ members: PEOPLE("OWNER") });
    await renderPage("OWNER");
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: "Actions for bob@example.com" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Remove member" }));
    expect(
      await screen.findByRole("alertdialog", {
        name: "Remove from the organization?",
      }),
    ).toHaveTextContent(
      "bob@example.com loses access to the organization and to every one of its workspaces",
    );
    await user.click(screen.getByRole("button", { name: "Remove" }));
    expect(remove).toHaveBeenCalledWith("sub-bob", "bob@example.com");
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

  it("shows a Member the roles read-only, without invites or controls", async () => {
    membersState = members({ members: PEOPLE("MEMBER") });
    await renderPage("MEMBER");
    expect(membersHook).toHaveBeenCalledWith("org-1", false);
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
    expect(
      within(row("ada@example.com")).getByText("Owner"),
    ).toBeInTheDocument();
    expect(
      within(row("gus@example.com")).getByText("Guest"),
    ).toBeInTheDocument();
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
      membersState =
        role === "GUEST"
          ? members({ forbidden: true })
          : members({ members: [PEOPLE(role)[0]] });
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
      secondColumn: "Owner",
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
        secondColumn: "Member",
      }),
    ]);
  });
});
