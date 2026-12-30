import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  AcceptOrganizationInviteDocument,
  AcceptWorkspaceInviteDocument,
} from "@/graphql/definitions";
import { memoryStorage } from "@/test/mocks/storage";

const mocks = vi.hoisted(() => ({
  acceptWorkspace: vi.fn(),
  acceptOrganization: vi.fn(),
  query: vi.fn(),
  navigate: vi.fn(),
  signOut: vi.fn(),
  select: vi.fn(),
  workspaces: [{ id: "tea-personal" }] as { id: string }[],
}));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({
    query: mocks.query,
    mutate: ({ mutation, ...options }: { mutation: unknown }) => {
      if (mutation === AcceptWorkspaceInviteDocument)
        return mocks.acceptWorkspace(options);
      if (mutation === AcceptOrganizationInviteDocument)
        return mocks.acceptOrganization(options);
      throw new Error("an unexpected mutation");
    },
  }),
}));
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => mocks.navigate,
}));
vi.mock("@/common/hooks/use-sign-out", () => ({
  useSignOut: () => ({ signOut: mocks.signOut, signingOut: false }),
}));
vi.mock("@/common/hooks/use-viewer-email", () => ({
  useViewerEmail: () => "bob@example.com",
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    workspaces: mocks.workspaces,
    setCurrentWorkspaceId: mocks.select,
  }),
}));
import { acceptWorkspaceInvite } from "@/features/team/lib/accept-invite";
import { PendingInviteDialog } from "../pending-invite-dialog";
import type { InviteDialogInvite } from "../invite-dialog-content";
import {
  dismissInvite,
  firstUndismissedInvite,
  forgetInviteDismissals,
  inviteDismissed,
} from "../invite-dismissal";

const workspaceInvite: InviteDialogInvite = {
  kind: "workspace",
  id: "inv-ws",
  targetId: "tea-acme",
  name: "Acme",
  inviterEmail: "alex@example.com",
};
const organizationInvite: InviteDialogInvite = {
  kind: "organization",
  id: "inv-org",
  targetId: "org-acme",
  name: "Acme Org",
  inviterEmail: "alex@example.com",
};
const onDone = vi.fn();

function renderDialog(invite: InviteDialogInvite = workspaceInvite) {
  return render(<PendingInviteDialog invite={invite} onDone={onDone} />);
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal("localStorage", memoryStorage());
  mocks.workspaces = [{ id: "tea-personal" }];
  mocks.acceptWorkspace.mockResolvedValue({
    data: { acceptWorkspaceInvite: { workspaceId: "tea-acme" } },
  });
  mocks.acceptOrganization.mockResolvedValue({
    data: { acceptOrganizationInvite: { organizationId: "org-acme" } },
  });
  mocks.query.mockResolvedValue({ data: {} });
});

function invalid() {
  return new CombinedGraphQLErrors({
    errors: [
      {
        message: "invite is invalid",
        extensions: { code: "INVITE_INVALID" },
      },
    ],
  });
}

// w10/m1104: Render's invite dialog after sign-in. Signing in joins nothing;
// a pending invite not dismissed in this browser opens (InviteDialogs picks
// which, w10/078), and the person joins by clicking Join.
describe("pending invite dialog", () => {
  it("opens the invite with Render's words and joins only on Join", async () => {
    renderDialog();
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("alex@example.com invited you to Acme");
    expect(dialog).toHaveTextContent(
      "Join Acme to build and deploy apps with alex@example.com and other team members.",
    );
    expect(dialog).toHaveTextContent("bob@example.com");
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();

    await userEvent.click(
      screen.getByRole("button", { name: "Join workspace" }),
    );
    expect(mocks.acceptWorkspace).toHaveBeenCalledWith({
      variables: { inviteId: "inv-ws" },
    });
    expect(
      await screen.findByText(
        (_, el) =>
          el?.tagName === "H2" &&
          el.textContent === "You’re officially part of Acme!",
      ),
    ).toBeVisible();
  });

  // w28-routine/008: `break-words` replaces the body's `overflow-wrap:
  // anywhere`, and then the longest name or address is the narrowest the
  // dialog can be: on a phone it ran past the screen.
  it("lets a long name or address wrap anywhere instead of widening the dialog", async () => {
    renderDialog();
    const dialog = await screen.findByRole("dialog");
    const shown = ["Acme", "alex@example.com", "bob@example.com"].flatMap(
      (text) => within(dialog).getAllByText(text),
    );
    expect(shown).toHaveLength(5);
    for (const element of shown) {
      expect(element.closest(".break-words, .wrap-break-word")).toBeNull();
    }
  });

  it("Go to workspace selects the joined workspace once the switcher lists it", async () => {
    const { rerender } = renderDialog();
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Go to workspace" }),
    );
    expect(mocks.select).not.toHaveBeenCalled();
    mocks.workspaces = [{ id: "tea-personal" }, { id: "tea-acme" }];
    rerender(<PendingInviteDialog invite={workspaceInvite} onDone={onDone} />);
    await waitFor(() => expect(mocks.select).toHaveBeenCalledWith("tea-acme"));
    expect(mocks.navigate).toHaveBeenCalledWith({ to: "/" });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onDone).toHaveBeenCalledOnce();
  });

  // The dialog accepts by id, which names nothing to anyone but the invitee:
  // someone who switched accounts in another tab, or an invite revoked since.
  it("shows Render's catch-all when the invite is not the signed-in email's", async () => {
    mocks.acceptWorkspace.mockRejectedValueOnce(invalid());
    renderDialog();
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We’re sorry. We weren’t able to add you to this team. Try again?",
    );
    expect(
      screen.getByRole("button", { name: "Join workspace" }),
    ).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Switch accounts" }),
    ).toBeEnabled();
  });

  it("shows Render's catch-all when Join fails otherwise", async () => {
    mocks.acceptWorkspace.mockRejectedValueOnce(new TypeError("offline"));
    renderDialog();
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We’re sorry. We weren’t able to add you to this team. Try again?",
    );
  });

  it("says so and offers Join again when what Join sends will not load", async () => {
    const preload = vi.spyOn(acceptWorkspaceInvite, "preload");
    const send = vi
      .spyOn(acceptWorkspaceInvite, "send")
      .mockRejectedValueOnce(
        new TypeError("Failed to fetch dynamically imported module"),
      );
    renderDialog();
    const join = await screen.findByRole("button", { name: "Join workspace" });
    expect(preload).toHaveBeenCalledOnce();
    await userEvent.click(join);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We’re sorry. We weren’t able to add you to this team. Try again?",
    );
    await userEvent.click(join);
    expect(mocks.acceptWorkspace).toHaveBeenCalledOnce();
    preload.mockRestore();
    send.mockRestore();
  });

  it("Dismiss invite hides that invite in this browser only and ends its turn", async () => {
    renderDialog();
    await userEvent.click(
      await screen.findByRole("button", { name: "Dismiss invite" }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(inviteDismissed("workspace", "inv-ws")).toBe(true);
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();
    expect(onDone).toHaveBeenCalledOnce();
  });

  it("closing the dialog dismisses the invite, as Render's close does", async () => {
    renderDialog();
    await screen.findByRole("dialog");
    await userEvent.keyboard("{Escape}");
    expect(inviteDismissed("workspace", "inv-ws")).toBe(true);
    expect(onDone).toHaveBeenCalledOnce();
  });

  it("Switch accounts signs out", async () => {
    renderDialog();
    await userEvent.click(
      await screen.findByRole("button", { name: "Switch accounts" }),
    );
    expect(mocks.signOut).toHaveBeenCalledOnce();
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();
  });

  it("joins an organization invite by its id and goes to the organization", async () => {
    renderDialog(organizationInvite);
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("You've been invited to join Acme Org");
    expect(dialog).toHaveTextContent(
      "Join Acme Org to build and deploy apps with your other organization members.",
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Join organization" }),
    );
    expect(mocks.acceptOrganization).toHaveBeenCalledWith({
      variables: { inviteId: "inv-org" },
    });
    await userEvent.click(
      await screen.findByRole("button", { name: "Go to organization" }),
    );
    expect(mocks.navigate).toHaveBeenCalledWith({
      to: "/org/$orgId/workspaces",
      params: { orgId: "org-acme" },
    });
    expect(onDone).toHaveBeenCalledOnce();
  });

  it("names an inviter who has a name, with their email beside it, as Render does", async () => {
    renderDialog({ ...workspaceInvite, inviterName: "Alex Admin" });
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("Alex Admin invited you to Acme");
    expect(dialog).toHaveTextContent(
      "Join Acme to build and deploy apps with Alex Admin (alex@example.com) and other team members.",
    );
  });

  it("dismisses an organization invite on Join when the person is already in the org", async () => {
    mocks.acceptOrganization.mockResolvedValueOnce({
      data: {
        acceptOrganizationInvite: { organizationId: "org-acme", joined: false },
      },
    });
    renderDialog(organizationInvite);
    await userEvent.click(
      await screen.findByRole("button", { name: "Join organization" }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(inviteDismissed("organization", "inv-org")).toBe(true);
    expect(onDone).toHaveBeenCalledOnce();
    expect(
      screen.queryByText(
        (_, el) => el?.textContent === "You’re officially part of Acme Org!",
      ),
    ).not.toBeInTheDocument();
  });
});

describe("invite dismissals", () => {
  it("are kept per kind and id, and signing out forgets only them", () => {
    window.localStorage.setItem("bex-required-2fa-dismissed", "1");
    dismissInvite("workspace", "inv-1");
    dismissInvite("organization", "inv-2");
    expect(inviteDismissed("workspace", "inv-1")).toBe(true);
    expect(inviteDismissed("organization", "inv-1")).toBe(false);
    forgetInviteDismissals();
    expect(inviteDismissed("workspace", "inv-1")).toBe(false);
    expect(inviteDismissed("organization", "inv-2")).toBe(false);
    expect(window.localStorage.getItem("bex-required-2fa-dismissed")).toBe("1");
  });

  it("pass over a dismissed invite to the next pending one of its kind", () => {
    const invites = {
      viewerWorkspaceInvites: [
        {
          __typename: "ReceivedWorkspaceInvite" as const,
          id: "ws-1",
          workspaceId: "tea-acme",
          workspaceName: "Acme",
          role: "DEVELOPER",
          inviterEmail: "alex@example.com",
          inviterName: "Alex Admin",
          expiresAt: null,
          avatarDownload: null,
        },
        {
          __typename: "ReceivedWorkspaceInvite" as const,
          id: "ws-2",
          workspaceId: "tea-beta",
          workspaceName: "Beta",
          role: "DEVELOPER",
          inviterEmail: "alex@example.com",
          inviterName: null,
          expiresAt: null,
          avatarDownload: null,
        },
      ],
      viewerOrganizationInvites: [
        {
          __typename: "ReceivedOrganizationInvite" as const,
          id: "org-1",
          organizationId: "org-acme",
          organizationName: "Acme Org",
          role: "MEMBER",
          inviterEmail: "alex@example.com",
          inviterName: null,
          expiresAt: null,
        },
      ],
    };
    expect(firstUndismissedInvite("workspace", invites)).toEqual({
      kind: "workspace",
      id: "ws-1",
      targetId: "tea-acme",
      name: "Acme",
      inviterEmail: "alex@example.com",
      inviterName: "Alex Admin",
      avatarUrl: undefined,
    });
    expect(firstUndismissedInvite("organization", invites)).toMatchObject({
      kind: "organization",
      id: "org-1",
      targetId: "org-acme",
      name: "Acme Org",
    });

    dismissInvite("workspace", "ws-1");
    dismissInvite("organization", "org-1");
    expect(firstUndismissedInvite("workspace", invites)?.id).toBe("ws-2");
    expect(firstUndismissedInvite("organization", invites)).toBeNull();
    expect(firstUndismissedInvite("workspace", undefined)).toBeNull();
  });
});
