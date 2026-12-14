import { describe, expect, it, vi, beforeEach } from "vitest";
import {
  act,
  render,
  renderHook,
  screen,
  waitFor,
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

// w7/m464 t010: an Owner changes anyone else's org role and removes people;
// the API's refusals arrive in the user's words.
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
          workspaceName={(id) => (id === "tea-web" ? "acme-web" : undefined)}
          workspace={() => undefined}
        />
      </script.wrapper>,
    );
    return { user: userEvent.setup(), sent: script.sent };
  }

  it("changes a member's org role to Guest", async () => {
    const { user, sent } = renderCard({
      ChangeOrganizationMemberRole: (variables) => ({
        changeOrganizationMemberRole: {
          __typename: "OrganizationMember",
          userId: variables.userId,
          role: variables.role,
          workspaces: ["tea-web"],
        },
      }),
    });
    await user.click(
      await screen.findByRole("combobox", {
        name: "Organization role for bob@example.com",
      }),
    );
    await user.click(screen.getByRole("option", { name: "Guest" }));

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

  it("words the last-Owner refusal", async () => {
    const { user } = renderCard({
      ChangeOrganizationMemberRole: () => refusal("ORGANIZATION_LAST_OWNER"),
    });
    await user.click(
      await screen.findByRole("combobox", {
        name: "Organization role for bob@example.com",
      }),
    );
    await user.click(screen.getByRole("option", { name: "Guest" }));

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        "An organization needs at least one Owner. Make someone else an Owner first.",
      ),
    );
  });

  it("names the workspace a removal would leave without an admin", async () => {
    const { user, sent } = renderCard({
      RemoveOrganizationMember: () =>
        refusal("ORGANIZATION_MEMBER_LAST_ADMIN", {
          organizationId: "org-1",
          workspaceId: "tea-web",
        }),
    });
    await user.click(
      await screen.findByRole("button", {
        name: "Actions for bob@example.com",
      }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Remove member" }));
    await user.click(screen.getByRole("button", { name: "Remove" }));

    await waitFor(() =>
      expect(sentVariables(sent, "RemoveOrganizationMember")).toEqual([
        { organizationId: "org-1", userId: "usr-bob" },
      ]),
    );
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        "They're the last admin of acme-web. Make someone else its admin first.",
      ),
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
