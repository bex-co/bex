import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { InviteMemberDialog } from "@/features/team/components/invite-member-dialog";
import type { SeatUsage } from "@/features/team/types";

const mockNavigate = vi.fn();
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => mockNavigate,
}));

// The real hook runs (use-invite-member.ts), so these tests read Render's
// result rule end to end; only the network is scripted.
const mutate = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useMutation: () => [mutate, { loading: false }],
}));

vi.mock("sonner", () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

const onInvited = vi.fn();

beforeEach(() => {
  mockNavigate.mockReset();
  mutate.mockReset();
  onInvited.mockReset();
  vi.mocked(toast.success).mockReset();
});

/** bex-api's inviteWorkspaceMembers answer. */
function answer(
  success: string[],
  errors: { email: string; code: string; error?: string }[] = [],
) {
  return {
    data: {
      inviteWorkspaceMembers: {
        __typename: "WorkspaceInviteResult",
        success,
        invites: success.map((email, index) => ({
          __typename: "WorkspaceInvite",
          id: `inv-${index}`,
          email,
          role: "DEVELOPER",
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
    },
  };
}

/** Opens the dialog (its trigger button lives in the team panel's header). */
async function openDialog(seats: SeatUsage | null = null) {
  const user = userEvent.setup();
  render(
    <InviteMemberDialog
      workspaceId="tea-1"
      seats={seats}
      onInvited={onInvited}
    />,
  );
  await user.click(screen.getByRole("button", { name: "Invite" }));
  return { user, field: screen.getByLabelText("Email address") };
}

const send = () => screen.getByRole("button", { name: "Send invite" });

describe("InviteMemberDialog", () => {
  it("is Render's dialog: its title, the invite lifetime, Cancel and Send invite", async () => {
    const { field } = await openDialog();
    expect(
      screen.getByRole("dialog", { name: "Invite team members" }),
    ).toHaveAccessibleDescription("Pending invites expire in 7 days.");
    expect(field).toHaveAttribute(
      "placeholder",
      "sara@example.com, tom@example.com, …",
    );
    expect(screen.getByRole("button", { name: "Cancel" })).toBeEnabled();
    expect(send()).toBeEnabled();
  });

  it("sends every address with the role, says they're on the way and closes", async () => {
    mutate.mockResolvedValue(answer(["carol@example.com", "dave@example.com"]));
    const { user, field } = await openDialog();

    // The last address needs no comma: Send takes the typed text too.
    await user.type(field, "carol@example.com, dave@example.com");
    await user.click(send());

    expect(mutate).toHaveBeenCalledWith({
      variables: {
        workspaceId: "tea-1",
        emails: ["carol@example.com", "dave@example.com"],
        role: "DEVELOPER",
      },
    });
    expect(toast.success).toHaveBeenCalledWith("Your invites are on the way!");
    expect(onInvited).toHaveBeenCalledTimes(1);
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
  });

  it("counts an address already invited as sent, as Render does", async () => {
    mutate.mockResolvedValue(
      answer(
        ["carol@example.com"],
        [{ email: "dave@example.com", code: "INVITE_ALREADY_PENDING" }],
      ),
    );
    const { user, field } = await openDialog();
    await user.type(field, "carol@example.com, dave@example.com,");
    await user.click(send());

    expect(toast.success).toHaveBeenCalledWith("Your invites are on the way!");
    expect(onInvited).toHaveBeenCalled();
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
  });

  it("keeps the dialog open after a partial send, naming every address not invited", async () => {
    mutate.mockResolvedValue(
      answer(
        ["carol@example.com"],
        [
          { email: "bob@example.com", code: "MEMBER_ALREADY_EXISTS" },
          { email: "dave@example.com", code: "INVITE_ALREADY_PENDING" },
        ],
      ),
    );
    const { user, field } = await openDialog();
    await user.type(
      field,
      "carol@example.com, bob@example.com, dave@example.com,",
    );
    await user.click(send());

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("An error occurred.");
    expect(alert).toHaveTextContent(
      "Invites couldn’t be sent to: bob@example.com, dave@example.com",
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    // The one invite that went out is on the list behind the dialog.
    expect(onInvited).toHaveBeenCalledTimes(1);
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("says when every address already belongs to the workspace", async () => {
    mutate.mockResolvedValue(
      answer(
        [],
        [
          { email: "bob@example.com", code: "MEMBER_ALREADY_EXISTS" },
          { email: "dave@example.com", code: "INVITE_ALREADY_PENDING" },
        ],
      ),
    );
    const { user, field } = await openDialog();
    await user.type(field, "bob@example.com, dave@example.com,");
    await user.click(send());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "These user(s) are already part of the workspace.",
    );
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(onInvited).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("shows the server's sentence for each address nothing went out to", async () => {
    mutate.mockResolvedValue(
      answer(
        [],
        [
          {
            email: "guest@example.com",
            code: "ORGANIZATION_GUEST_SINGLE_WORKSPACE",
            error:
              "guest@example.com is a Guest of this workspace's organization and already belongs to one of its workspaces",
          },
          {
            email: "eve@example.com",
            code: "ORGANIZATION_BILLING_LIMIT",
            error:
              "an organization supports up to 10 members with the Billing role",
          },
        ],
      ),
    );
    const { user, field } = await openDialog();
    await user.type(field, "guest@example.com, eve@example.com,");
    await user.click(send());

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("An error occurred.");
    expect(alert).toHaveTextContent(
      "Guest@example.com is a Guest of this workspace's organization",
    );
    expect(alert).toHaveTextContent(
      "eve@example.com: An organization supports up to 10 members with the Billing role",
    );
  });

  it("falls back to Render's apology when the server gave no reason", async () => {
    mutate.mockResolvedValue(
      answer(
        [],
        [
          {
            email: "carol@example.com",
            code: "INTERNAL",
            error: "internal error",
          },
        ],
      ),
    );
    const { user, field } = await openDialog();
    await user.type(field, "carol@example.com,");
    await user.click(send());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We’re sorry. We weren’t able to send these invitation(s). Try again?",
    );
  });

  it("relays a request-wide refusal's own reason", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError(
        "BAD_REQUEST",
        {},
        "bad request: emails: an invite request takes at most 100 email addresses",
      ),
    );
    const { user, field } = await openDialog();
    await user.type(field, "carol@example.com,");
    await user.click(send());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Emails: an invite request takes at most 100 email addresses",
    );
  });
});

describe("InviteMemberDialog seats", () => {
  it("disables Send once the chips outnumber the seats left, with the upgrade CTA", async () => {
    const { user, field } = await openDialog({ used: 2, limit: 3 });
    await user.type(field, "carol@example.com,");
    expect(screen.queryByText(/seat limit exceeded/)).not.toBeInTheDocument();
    expect(send()).toBeEnabled();

    await user.type(field, "dave@example.com,");
    expect(
      screen.getByText(
        "Workspace’s seat limit exceeded. Please upgrade or omit an email address.",
      ),
    ).toBeInTheDocument();
    expect(send()).toBeDisabled();
    expect(field).toHaveAccessibleDescription(
      "Workspace’s seat limit exceeded. Please upgrade or omit an email address.",
    );

    await user.click(screen.getByRole("button", { name: /Change plan/ }));
    expect(mockNavigate).toHaveBeenCalledWith({
      to: "/billing/update-plan",
      search: { plan: "professional", next: "/" },
    });
  });

  it("re-arms Send when an address is omitted", async () => {
    const { user, field } = await openDialog({ used: 2, limit: 3 });
    await user.type(field, "carol@example.com, dave@example.com,");
    expect(send()).toBeDisabled();

    await user.click(
      screen.getByRole("button", { name: "Remove dave@example.com" }),
    );
    expect(screen.queryByText(/seat limit exceeded/)).not.toBeInTheDocument();
    expect(send()).toBeEnabled();
  });

  it("never caps an unlimited plan", async () => {
    const { user, field } = await openDialog({ used: 40, limit: 0 });
    await user.type(field, "carol@example.com, dave@example.com,");
    expect(send()).toBeEnabled();
  });

  it("shows the server's seat-cap refusal in Render's words with the CTA, inviting no one", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError("PLAN_LIMIT", { plan: "hobby", limit: 3 }),
    );
    const { user, field } = await openDialog();
    await user.type(field, "carol@example.com,");
    await user.click(send());

    expect(
      await screen.findByText(
        "Workspace’s seat limit exceeded. Please upgrade or omit an email address.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Change plan/ }),
    ).toBeInTheDocument();
    expect(onInvited).not.toHaveBeenCalled();
  });

  it("keeps the role-gate message for a role the plan does not offer", async () => {
    mutate.mockRejectedValue(
      codedGraphQLError("PLAN_LIMIT", { plan: "hobby", limit: 0 }),
    );
    const { user, field } = await openDialog();
    await user.type(field, "carol@example.com,");
    await user.click(send());

    expect(
      await screen.findByText(
        "The hobby plan doesn't offer this role. Upgrade to access all roles.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Change plan/ }),
    ).toBeInTheDocument();
  });
});

describe("InviteMemberDialog validation", () => {
  it("asks for an address when Send is pressed with none", async () => {
    const { user } = await openDialog();
    await user.click(send());

    expect(screen.getByRole("alert")).toHaveTextContent(
      "Please enter an email address",
    );
    expect(mutate).not.toHaveBeenCalled();
  });

  it("keeps a malformed address as an invalid chip and sends nothing until it is gone", async () => {
    mutate.mockResolvedValue(answer(["ok@example.com"]));
    const { user, field } = await openDialog();

    await user.type(field, "not-an-email{Enter}");
    expect(
      screen.getByText("Please enter a valid email address"),
    ).toBeInTheDocument();
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(send()).toBeDisabled();
    expect(mutate).not.toHaveBeenCalled();

    await user.click(
      screen.getByRole("button", { name: "Remove not-an-email" }),
    );
    await user.type(field, "ok@example.com");
    expect(
      screen.queryByText("Please enter a valid email address"),
    ).not.toBeInTheDocument();
    await user.click(send());
    expect(mutate).toHaveBeenCalledWith({
      variables: {
        workspaceId: "tea-1",
        emails: ["ok@example.com"],
        role: "DEVELOPER",
      },
    });
  });

  it("clears a standing refusal when the addresses are edited", async () => {
    mutate.mockResolvedValue(
      answer([], [{ email: "bob@example.com", code: "MEMBER_ALREADY_EXISTS" }]),
    );
    const { user, field } = await openDialog();
    await user.type(field, "bob@example.com,");
    await user.click(send());
    expect(
      await screen.findByText(
        "These user(s) are already part of the workspace.",
      ),
    ).toBeInTheDocument();

    await user.type(field, "a");
    expect(
      screen.queryByText("These user(s) are already part of the workspace."),
    ).not.toBeInTheDocument();
  });
});
