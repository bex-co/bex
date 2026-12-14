import { describe, expect, it, vi, beforeEach } from "vitest";
import {
  act,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useQuery } from "@apollo/client/react";
import { toast } from "sonner";
import {
  OrganizationDocument,
  OrganizationsDocument,
  WorkspacesDocument,
} from "@/graphql/definitions";
import { InviteOrganizationMemberDialog } from "@/features/organizations/components/invite-organization-member-dialog";
import { OrganizationMembersCard } from "@/features/organizations/components/organization-members-card";
import { useJoinOrganizationWorkspace } from "@/features/organizations/hooks/use-organization-workspace-actions";
import {
  organization,
  refusal,
  renderAtOrgRoute,
  scriptedClient,
} from "@/features/organizations/__tests__/org-fixtures";

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

beforeEach(() => {
  vi.mocked(toast.success).mockReset();
  vi.mocked(toast.error).mockReset();
});

function sentVariables(
  sent: { name: string; variables: Record<string, unknown> }[],
  name: string,
) {
  return sent.filter((op) => op.name === name).map((op) => op.variables);
}

// w7/m464 t010: an Owner invites people to the org as Member or Owner,
// several at once in Render's dialog (w10/m1105).
describe("InviteOrganizationMemberDialog", () => {
  /** bex-api's inviteOrganizationMembers answer. */
  const answer = (
    success: string[],
    errors: { email: string; code: string; error?: string }[] = [],
  ) => ({
    inviteOrganizationMembers: {
      __typename: "OrganizationInviteResult",
      success,
      invites: success.map((email, index) => ({
        __typename: "OrganizationInvite",
        id: `inv-${index}`,
        email,
        role: "MEMBER",
        expiresAt: null,
        createdAt: null,
      })),
      errors: errors.map(({ email, code, error }) => ({
        __typename: "InviteEmailError",
        email,
        code,
        error: error ?? "reworded by the server",
      })),
    },
  });
  const inviteAll = (variables: Record<string, unknown>) =>
    answer(variables.emails as string[]);

  async function open(
    reply: (variables: Record<string, unknown>) => unknown = inviteAll,
  ) {
    const script = scriptedClient({
      InviteOrganizationMembers: reply as never,
    });
    const user = userEvent.setup();
    render(
      <InviteOrganizationMemberDialog
        organizationId="org-1"
        organizationName="Acme"
      />,
      { wrapper: script.wrapper },
    );
    await user.click(screen.getByRole("button", { name: "Invite" }));
    return {
      user,
      sent: script.sent,
      field: screen.getByLabelText("Email address"),
    };
  }

  it("is Render's dialog, naming the organization", async () => {
    await open();
    expect(
      screen.getByRole("dialog", { name: "Invite team members to Acme" }),
    ).toHaveAccessibleDescription("Pending invites expire in 7 days.");
    expect(screen.getByRole("button", { name: "Cancel" })).toBeEnabled();
  });

  it("invites every address as a Member by default, says they're on the way and closes", async () => {
    const { user, sent, field } = await open();
    await user.type(field, "ada@example.com, bob@example.com");
    await user.click(screen.getByRole("button", { name: "Send invite" }));

    await waitFor(() =>
      expect(sentVariables(sent, "InviteOrganizationMembers")).toEqual([
        {
          organizationId: "org-1",
          emails: ["ada@example.com", "bob@example.com"],
          role: "MEMBER",
        },
      ]),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Your invites are on the way!",
      ),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
  });

  it("invites as an Owner, and offers no Guest invite", async () => {
    const { user, sent, field } = await open();
    await user.type(field, "ada@example.com");
    await user.click(screen.getByRole("combobox", { name: "Role" }));
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Owner", "Member"]);
    await user.click(screen.getByRole("option", { name: "Owner" }));
    await user.click(screen.getByRole("button", { name: "Send invite" }));

    await waitFor(() =>
      expect(sentVariables(sent, "InviteOrganizationMembers")).toEqual([
        { organizationId: "org-1", emails: ["ada@example.com"], role: "OWNER" },
      ]),
    );
  });

  it("keeps the dialog open after a partial send, naming every address not invited", async () => {
    const { user, field } = await open(() =>
      answer(
        ["ada@example.com"],
        [
          { email: "bob@example.com", code: "ORGANIZATION_ALREADY_MEMBER" },
          { email: "eve@example.com", code: "INVITE_ALREADY_PENDING" },
        ],
      ),
    );
    await user.type(field, "ada@example.com, bob@example.com, eve@example.com");
    await user.click(screen.getByRole("button", { name: "Send invite" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("An error occurred.");
    expect(alert).toHaveTextContent(
      "Invites couldn’t be sent to: bob@example.com, eve@example.com",
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("says when the people are already in the org", async () => {
    const { user, field } = await open(() =>
      answer(
        [],
        [{ email: "ada@example.com", code: "ORGANIZATION_ALREADY_MEMBER" }],
      ),
    );
    await user.type(field, "ada@example.com");
    await user.click(screen.getByRole("button", { name: "Send invite" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "These user(s) are already members of your organization.",
    );
  });

  it("says when the people are already invited, nothing else having gone out", async () => {
    const { user, field } = await open(() =>
      answer(
        [],
        [
          { email: "ada@example.com", code: "INVITE_ALREADY_PENDING" },
          { email: "bob@example.com", code: "INTERNAL" },
        ],
      ),
    );
    await user.type(field, "ada@example.com, bob@example.com");
    await user.click(screen.getByRole("button", { name: "Send invite" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "These user(s) are already invited to your organization.",
    );
  });

  it("counts an address already invited as sent", async () => {
    const { user, field } = await open(() =>
      answer(
        [],
        [{ email: "ada@example.com", code: "INVITE_ALREADY_PENDING" }],
      ),
    );
    await user.type(field, "ada@example.com");
    await user.click(screen.getByRole("button", { name: "Send invite" }));

    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Your invites are on the way!",
      ),
    );
  });

  it("words a request-wide refusal", async () => {
    const { user, field } = await open(() => refusal("FORBIDDEN"));
    await user.type(field, "ada@example.com");
    await user.click(screen.getByRole("button", { name: "Send invite" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("An error occurred.");
    expect(alert).toHaveTextContent(
      "You don't have permission to do that in this organization.",
    );
  });
});

const MEMBERS = {
  organizationMembers: [
    {
      __typename: "OrganizationMember",
      userId: "usr-me",
      email: "owner@example.com",
      role: "OWNER",
      createdAt: null,
      workspaces: ["tea-hq"],
      workspaceRoles: [
        {
          __typename: "OrganizationMemberWorkspace",
          workspaceId: "tea-hq",
          role: "ADMIN",
        },
      ],
      isSelf: true,
    },
    {
      __typename: "OrganizationMember",
      userId: "usr-bob",
      email: "bob@example.com",
      role: "MEMBER",
      createdAt: null,
      workspaces: ["tea-web"],
      workspaceRoles: [
        {
          __typename: "OrganizationMemberWorkspace",
          workspaceId: "tea-web",
          role: "DEVELOPER",
        },
      ],
      isSelf: false,
    },
  ],
};

// w7/m464 t010, w10/m1108: an Owner changes anyone else's org role from the
// row menu, removes people and cancels invites, in Render's words; the API's
// refusals arrive in the user's words.
describe("OrganizationMembersCard (Owner)", () => {
  function renderCard(answers: Parameters<typeof scriptedClient>[0]) {
    const script = scriptedClient({
      OrganizationMembers: () => MEMBERS,
      OrganizationInvites: () => ({ organizationInvites: [] }),
      ...answers,
    });
    // Under the org route, as in the app: while the list loads, its frame
    // reads the caller's email from the root route's session (w1/185).
    renderAtOrgRoute(
      "members",
      <script.wrapper>
        <OrganizationMembersCard
          organizationId="org-1"
          organizationName="Acme"
          role="OWNER"
          allowedLoginMethods={[]}
          workspaceName={(id) => (id === "tea-web" ? "acme-web" : undefined)}
          workspace={() => undefined}
        />
      </script.wrapper>,
    );
    return { user: userEvent.setup(), sent: script.sent };
  }

  const changedRole = (variables: Record<string, unknown>) => ({
    changeOrganizationMemberRole: {
      __typename: "OrganizationMember",
      userId: variables.userId,
      role: variables.role,
      workspaces: ["tea-web"],
    },
  });

  async function chooseFromMenu(
    user: ReturnType<typeof userEvent.setup>,
    item: string,
  ) {
    await user.click(
      await screen.findByRole("button", {
        name: "Actions for bob@example.com",
      }),
    );
    await user.click(screen.getByRole("menuitem", { name: item }));
  }

  it("makes a Member a Guest from the row menu", async () => {
    const { user, sent } = renderCard({
      ChangeOrganizationMemberRole: changedRole,
    });
    await chooseFromMenu(user, "Make guest");

    await waitFor(() =>
      expect(sentVariables(sent, "ChangeOrganizationMemberRole")).toEqual([
        { organizationId: "org-1", userId: "usr-bob", role: "GUEST" },
      ]),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "bob@example.com is now Guest.",
      ),
    );
  });

  it("promotes to Owner after the dialog, in Render's toast", async () => {
    const { user, sent } = renderCard({
      ChangeOrganizationMemberRole: changedRole,
    });
    await chooseFromMenu(user, "Promote to owner");
    expect(sentVariables(sent, "ChangeOrganizationMemberRole")).toEqual([]);
    await user.click(
      await screen.findByRole("button", { name: "Promote to Owner" }),
    );

    await waitFor(() =>
      expect(sentVariables(sent, "ChangeOrganizationMemberRole")).toEqual([
        { organizationId: "org-1", userId: "usr-bob", role: "OWNER" },
      ]),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Promoted bob@example.com to Owner.",
      ),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it("closes the promotion on a refusal, saying it in Render's toast", async () => {
    const { user } = renderCard({
      ChangeOrganizationMemberRole: () => refusal("INTERNAL"),
    });
    await chooseFromMenu(user, "Promote to owner");
    await user.click(
      await screen.findByRole("button", { name: "Promote to Owner" }),
    );

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        "We weren’t able to promote bob@example.com to Owner. Try again?",
      ),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it("words a Guest's one-workspace refusal", async () => {
    const { user } = renderCard({
      ChangeOrganizationMemberRole: () =>
        refusal("ORGANIZATION_GUEST_SINGLE_WORKSPACE"),
    });
    await chooseFromMenu(user, "Make guest");

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        "A Guest belongs to one workspace of the organization. Make them a Member to give them more.",
      ),
    );
  });

  it("names, in the removal dialog, the workspace a removal would leave without an admin", async () => {
    const { user, sent } = renderCard({
      RemoveOrganizationMember: () =>
        refusal("ORGANIZATION_MEMBER_LAST_ADMIN", {
          organizationId: "org-1",
          workspaceId: "tea-web",
        }),
    });
    await chooseFromMenu(user, "Remove member");
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove this member?",
    });
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "sudo remove bob@example.com",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Remove member" }),
    );

    await waitFor(() =>
      expect(sentVariables(sent, "RemoveOrganizationMember")).toEqual([
        { organizationId: "org-1", userId: "usr-bob" },
      ]),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "They're the last admin of acme-web. Make someone else its admin first.",
    );
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("removes a member once the command is typed, in Render's toast", async () => {
    const { user, sent } = renderCard({
      RemoveOrganizationMember: () => ({ removeOrganizationMember: true }),
    });
    await chooseFromMenu(user, "Remove member");
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove this member?",
    });
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "  SUDO remove   bob@example.com ",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Remove member" }),
    );

    await waitFor(() =>
      expect(sentVariables(sent, "RemoveOrganizationMember")).toEqual([
        { organizationId: "org-1", userId: "usr-bob" },
      ]),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Removed bob@example.com from this organization.",
      ),
    );
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  });

  it("cancels an invite after Render's dialog", async () => {
    let invites = [
      {
        __typename: "OrganizationInvite",
        id: "inv-1",
        email: "new@example.com",
        role: "MEMBER",
        expiresAt: null,
        createdAt: null,
      },
    ];
    const { user, sent } = renderCard({
      OrganizationInvites: () => ({ organizationInvites: invites }),
      RevokeOrganizationInvite: () => {
        invites = [];
        return { revokeOrganizationInvite: true };
      },
    });
    // The loading frame's tab is disabled; the list's is once invites load.
    await waitFor(() =>
      expect(
        screen.getByRole("tab", { name: "Pending invites" }),
      ).toBeEnabled(),
    );
    await user.click(screen.getByRole("tab", { name: "Pending invites" }));
    await user.click(
      screen.getByRole("button", { name: "Actions for new@example.com" }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Cancel invite" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Cancel invite?",
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Cancel invite" }),
    );

    await waitFor(() =>
      expect(sentVariables(sent, "RevokeOrganizationInvite")).toEqual([
        { organizationId: "org-1", inviteId: "inv-1" },
      ]),
    );
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(
        "Canceled invite for new@example.com.",
      ),
    );
    // The last invite gone, the page is back on Members.
    await waitFor(() =>
      expect(
        screen.getByRole("tab", { name: "Pending invites" }),
      ).toBeDisabled(),
    );
    expect(screen.getByRole("tab", { name: "Members" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });
});

// w7/m464 t009: after a join the caller's workspace list (the switcher and
// every workspace-scoped page) and the org page are read again; the org
// page's answer updates the switcher's cached entry for the org too.
describe("useJoinOrganizationWorkspace", () => {
  it("joins, then refetches Workspaces and the Organization the switcher's list shares", async () => {
    let joined = false;
    const acme = () => {
      const org = organization("MEMBER");
      org.workspaces[1].viewerIsMember = joined;
      return org;
    };
    const script = scriptedClient({
      Workspaces: () => ({ workspaces: [] }),
      Organizations: () => ({ organizations: [acme()] }),
      Organization: () => ({ organization: acme() }),
      JoinWorkspace: () => {
        joined = true;
        return {
          joinWorkspace: {
            __typename: "JoinedWorkspace",
            workspaceId: "tea-web",
            role: "DEVELOPER",
            joined: true,
          },
        };
      },
    });
    const { result } = renderHook(
      () => {
        useQuery(WorkspacesDocument);
        const list = useQuery(OrganizationsDocument);
        useQuery(OrganizationDocument, { variables: { id: "org-1" } });
        return { list: list.data, ...useJoinOrganizationWorkspace() };
      },
      { wrapper: script.wrapper },
    );
    await waitFor(() => expect(script.sent).toHaveLength(3));

    await act(async () => {
      expect(await result.current.join("tea-web", "acme-web")).toBe(true);
    });
    expect(script.sent[3].name).toBe("JoinWorkspace");
    expect(
      script.sent
        .slice(4)
        .map((op) => op.name)
        .sort(),
    ).toEqual(["Organization", "Workspaces"]);
    expect(sentVariables(script.sent, "JoinWorkspace")).toEqual([
      { workspaceId: "tea-web" },
    ]);
    expect(
      result.current.list?.organizations[0]?.workspaces.find(
        (workspace) => workspace.id === "tea-web",
      )?.viewerIsMember,
    ).toBe(true);
    expect(toast.success).toHaveBeenCalledWith("You joined acme-web.");
  });
});
