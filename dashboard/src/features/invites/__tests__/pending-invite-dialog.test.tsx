import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  AcceptOrganizationInviteDocument,
  AcceptWorkspaceInviteDocument,
} from "@/graphql/definitions";
import { memoryStorage } from "@/test/mocks/storage";

const mocks = vi.hoisted(() => ({
  workspaceInvites: [] as {
    id: string;
    workspaceId: string;
    workspaceName: string;
    role: string;
    inviterEmail: string | null;
    inviterName?: string | null;
    expiresAt: string;
    avatarDownload: null;
  }[],
  organizationInvites: [] as {
    id: string;
    organizationId: string;
    organizationName: string;
    role: string;
    inviterEmail: string | null;
    expiresAt: string;
  }[],
  acceptWorkspace: vi.fn(),
  acceptOrganization: vi.fn(),
  query: vi.fn(),
  navigate: vi.fn(),
  signOut: vi.fn(),
  select: vi.fn(),
  workspaces: [{ id: "tea-personal" }] as { id: string }[],
}));
vi.mock("@apollo/client/react", () => ({
  useQuery: () => ({
    loading: false,
    data: {
      viewerWorkspaceInvites: mocks.workspaceInvites,
      viewerOrganizationInvites: mocks.organizationInvites,
    },
  }),
  useMutation: (doc: unknown) => [
    doc === AcceptWorkspaceInviteDocument
      ? mocks.acceptWorkspace
      : doc === AcceptOrganizationInviteDocument
        ? mocks.acceptOrganization
        : vi.fn(),
  ],
  useApolloClient: () => ({ query: mocks.query }),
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
import { PendingInviteDialog } from "../pending-invite-dialog";
import {
  dismissInvite,
  forgetInviteDismissals,
  inviteDismissed,
} from "../invite-dismissal";

const workspaceInvite = {
  id: "inv-ws",
  workspaceId: "tea-acme",
  workspaceName: "Acme",
  role: "DEVELOPER",
  inviterEmail: "alex@example.com",
  expiresAt: "2026-12-21T00:00:00Z",
  avatarDownload: null,
};
const organizationInvite = {
  id: "inv-org",
  organizationId: "org-acme",
  organizationName: "Acme Org",
  role: "MEMBER",
  inviterEmail: "alex@example.com",
  expiresAt: "2026-12-21T00:00:00Z",
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal("localStorage", memoryStorage());
  mocks.workspaceInvites = [workspaceInvite];
  mocks.organizationInvites = [organizationInvite];
  mocks.workspaces = [{ id: "tea-personal" }];
  mocks.acceptWorkspace.mockResolvedValue({
    data: { acceptWorkspaceInvite: { workspaceId: "tea-acme" } },
  });
  mocks.acceptOrganization.mockResolvedValue({
    data: { acceptOrganizationInvite: { organizationId: "org-acme" } },
  });
  mocks.query.mockResolvedValue({ data: {} });
});

function mismatch() {
  return new CombinedGraphQLErrors({
    errors: [
      {
        message: "This invite was sent to a different email address.",
        extensions: { code: "INVITE_EMAIL_MISMATCH" },
      },
    ],
  });
}

// w10/m1104: Render's invite dialog after sign-in. Signing in joins nothing;
// the first pending invite not dismissed in this browser opens, and the person
// joins by clicking Join.
describe("pending invite dialog", () => {
  it("opens the first pending invite with Render's words and joins only on Join", async () => {
    render(<PendingInviteDialog />);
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

  it("Go to workspace selects the joined workspace once the switcher lists it", async () => {
    const { rerender } = render(<PendingInviteDialog />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Go to workspace" }),
    );
    expect(mocks.select).not.toHaveBeenCalled();
    mocks.workspaces = [{ id: "tea-personal" }, { id: "tea-acme" }];
    rerender(<PendingInviteDialog />);
    await waitFor(() => expect(mocks.select).toHaveBeenCalledWith("tea-acme"));
    expect(mocks.navigate).toHaveBeenCalledWith({ to: "/" });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("shows Render's sentence when the signed-in email is not the invited one", async () => {
    mocks.acceptWorkspace.mockRejectedValueOnce(mismatch());
    render(<PendingInviteDialog />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This invite was sent to a different email address. Please switch accounts to accept the invite.",
    );
    expect(
      screen.getByRole("button", { name: "Join workspace" }),
    ).toBeEnabled();
  });

  it("shows Render's catch-all when Join fails otherwise", async () => {
    mocks.acceptWorkspace.mockRejectedValueOnce(new TypeError("offline"));
    render(<PendingInviteDialog />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We’re sorry. We weren’t able to add you to this team. Try again?",
    );
  });

  it("Dismiss invite hides that invite in this browser only, and the next load offers the next one", async () => {
    const { unmount } = render(<PendingInviteDialog />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Dismiss invite" }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(inviteDismissed("workspace", "inv-ws")).toBe(true);
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();
    unmount();

    render(<PendingInviteDialog />);
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("You've been invited to join Acme Org");
    expect(dialog).toHaveTextContent(
      "Join Acme Org to build and deploy apps with your other organization members.",
    );
  });

  it("closing the dialog dismisses the invite, as Render's close does", async () => {
    render(<PendingInviteDialog />);
    await screen.findByRole("dialog");
    await userEvent.keyboard("{Escape}");
    expect(inviteDismissed("workspace", "inv-ws")).toBe(true);
  });

  it("Switch accounts signs out", async () => {
    render(<PendingInviteDialog />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Switch accounts" }),
    );
    expect(mocks.signOut).toHaveBeenCalledOnce();
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();
  });

  it("joins an organization invite by its id and goes to the organization", async () => {
    dismissInvite("workspace", "inv-ws");
    render(<PendingInviteDialog />);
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
  });

  it("names an inviter who has a name, with their email beside it, as Render does", async () => {
    mocks.workspaceInvites = [
      { ...workspaceInvite, inviterName: "Alex Admin" },
    ];
    render(<PendingInviteDialog />);
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("Alex Admin invited you to Acme");
    expect(dialog).toHaveTextContent(
      "Join Acme to build and deploy apps with Alex Admin (alex@example.com) and other team members.",
    );
  });

  it("dismisses an organization invite on Join when the person is already in the org", async () => {
    dismissInvite("workspace", "inv-ws");
    mocks.acceptOrganization.mockResolvedValueOnce({
      data: {
        acceptOrganizationInvite: { organizationId: "org-acme", joined: false },
      },
    });
    render(<PendingInviteDialog />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Join organization" }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(inviteDismissed("organization", "inv-org")).toBe(true);
    expect(
      screen.queryByText(
        (_, el) => el?.textContent === "You’re officially part of Acme Org!",
      ),
    ).not.toBeInTheDocument();
  });

  it("opens nothing when every pending invite was dismissed or there are none", () => {
    dismissInvite("workspace", "inv-ws");
    dismissInvite("organization", "inv-org");
    const { container } = render(<PendingInviteDialog />);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(container).toBeEmptyDOMElement();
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
});
