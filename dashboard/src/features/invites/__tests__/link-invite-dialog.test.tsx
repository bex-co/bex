import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  AcceptWorkspaceInviteDocument,
  OrganizationInvitePreviewDocument,
  OrganizationsDocument,
  ViewerCapabilitiesDocument,
  WorkspaceInvitePreviewDocument,
  WorkspacesDocument,
} from "@/graphql/definitions";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";
import { memoryStorage } from "@/test/mocks/storage";

type Preview = { data: unknown; loading: boolean; error: unknown };

const mocks = vi.hoisted(() => ({
  workspacePreview: null as unknown as Preview,
  organizationPreview: null as unknown as Preview,
  refetch: vi.fn(),
  acceptWorkspace: vi.fn(),
  acceptOrganization: vi.fn(),
  query: vi.fn(),
  navigate: vi.fn(),
  signOut: vi.fn(),
  signOutNext: undefined as string | undefined,
  select: vi.fn(),
  workspaces: [{ id: "tea-personal" }, { id: "tea-acme" }],
}));
vi.mock("@apollo/client/react", () => ({
  useQuery: (doc: unknown) => ({
    ...(doc === WorkspaceInvitePreviewDocument
      ? mocks.workspacePreview
      : doc === OrganizationInvitePreviewDocument
        ? mocks.organizationPreview
        : { data: undefined, loading: false, error: undefined }),
    refetch: mocks.refetch,
  }),
  useApolloClient: () => ({
    query: mocks.query,
    mutate: ({ mutation, ...options }: { mutation: unknown }) =>
      mutation === AcceptWorkspaceInviteDocument
        ? mocks.acceptWorkspace(options)
        : mocks.acceptOrganization(options),
  }),
}));
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => mocks.navigate,
}));
vi.mock("@/common/hooks/use-sign-out", () => ({
  useSignOut: (next?: string) => {
    mocks.signOutNext = next;
    return { signOut: mocks.signOut, signingOut: false };
  },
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
import { LinkInviteDialog } from "../link-invite-dialog";
import { inviteDismissed } from "../invite-dismissal";

// A well-formed capability built by expression, so no literal looks like a key.
const TOKEN = "ab".repeat(16);

function gqlError(code: string) {
  return new CombinedGraphQLErrors({
    errors: [{ message: "copy may change", extensions: { code } }],
  });
}

function workspacePreview(fields: Record<string, unknown> = {}): Preview {
  return {
    data: {
      workspaceInvitePreview: {
        inviteId: "inv-ws",
        workspaceId: "tea-acme",
        workspaceName: "Acme",
        role: "DEVELOPER",
        inviterEmail: "alex@example.com",
        inviterName: "Alex Admin",
        alreadyMember: false,
        ...fields,
      },
    },
    loading: false,
    error: undefined,
  };
}

function organizationPreview(fields: Record<string, unknown> = {}): Preview {
  return {
    data: {
      organizationInvitePreview: {
        inviteId: "inv-org",
        organizationId: "org-acme",
        organizationName: "Acme Org",
        role: "MEMBER",
        inviterEmail: "alex@example.com",
        inviterName: "Alex Admin",
        alreadyMember: false,
        ...fields,
      },
    },
    loading: false,
    error: undefined,
  };
}

function refused(code: string): Preview {
  return { data: undefined, loading: false, error: gqlError(code) };
}

function openLink(kind: "workspace" | "organization" = "workspace") {
  window.sessionStorage.setItem(
    INVITE_TOKEN_STORAGE_KEY,
    kind === "organization" ? `org:${TOKEN}` : TOKEN,
  );
  const onDone = vi.fn();
  render(<LinkInviteDialog invite={{ kind, token: TOKEN }} onDone={onDone} />);
  return onDone;
}

const stored = () => window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY);

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal("localStorage", memoryStorage());
  window.sessionStorage.clear();
  window.history.replaceState(null, "", "/");
  mocks.workspacePreview = workspacePreview();
  mocks.organizationPreview = organizationPreview();
  mocks.refetch.mockResolvedValue({ data: undefined });
  mocks.workspaces = [{ id: "tea-personal" }, { id: "tea-acme" }];
  mocks.acceptWorkspace.mockResolvedValue({
    data: { acceptWorkspaceInvite: { workspaceId: "tea-acme" } },
  });
  mocks.acceptOrganization.mockResolvedValue({
    data: {
      acceptOrganizationInvite: { organizationId: "org-acme", joined: true },
    },
  });
  mocks.query.mockImplementation(({ query }: { query: unknown }) =>
    Promise.resolve({
      data:
        query === WorkspacesDocument
          ? { workspaces: [{ id: "tea-personal" }, { id: "tea-acme" }] }
          : query === ViewerCapabilitiesDocument
            ? { viewerCapabilities: { canView: true } }
            : query === OrganizationsDocument
              ? { organizations: [{ id: "org-acme" }] }
              : {},
    }),
  );
});

// w10/m1115: the emailed link opens Render's dialog over the dashboard home,
// not a separate page; a link with nothing to offer opens nothing.
describe("the emailed link's workspace dialog", () => {
  it("names the inviter by name, with their email beside it, and joins nothing until Join", async () => {
    openLink();
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("Alex Admin invited you to Acme");
    expect(dialog).toHaveTextContent(
      "Join Acme to build and deploy apps with Alex Admin (alex@example.com) and other team members.",
    );
    expect(dialog).toHaveTextContent("bob@example.com");
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();
    expect(stored()).toBe(TOKEN);
  });

  it("names an inviter with no name by their email, as Render does", async () => {
    mocks.workspacePreview = workspacePreview({ inviterName: null });
    openLink();
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("alex@example.com invited you to Acme");
    expect(dialog).toHaveTextContent(
      "Join Acme to build and deploy apps with alex@example.com and other team members.",
    );
  });

  it("Join shows the joined dialog; Go to workspace selects it and opens the home", async () => {
    const onDone = openLink();
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    expect(mocks.acceptWorkspace).toHaveBeenCalledWith({
      variables: { token: TOKEN },
    });
    expect(
      await screen.findByText(
        (_, el) =>
          el?.tagName === "H2" &&
          el.textContent === "You’re officially part of Acme!",
      ),
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "Go to workspace" }),
    );
    await waitFor(() => expect(mocks.select).toHaveBeenCalledWith("tea-acme"));
    expect(mocks.navigate).toHaveBeenCalledWith({ to: "/" });
    expect(onDone).toHaveBeenCalledWith(true);
    expect(stored()).toBeNull();
  });

  it("an invitee already in the workspace reads as joined on Join, accepting nothing", async () => {
    mocks.workspacePreview = workspacePreview({ alreadyMember: true });
    openLink();
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    expect(
      await screen.findByRole("button", { name: "Go to workspace" }),
    ).toBeVisible();
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();
  });

  it("Dismiss invite stores the dismissal, drops the token and stays on the home", async () => {
    const onDone = openLink();
    await userEvent.click(
      await screen.findByRole("button", { name: "Dismiss invite" }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(inviteDismissed("workspace", "inv-ws")).toBe(true);
    expect(stored()).toBeNull();
    expect(onDone).toHaveBeenCalledWith(true);
    expect(mocks.navigate).not.toHaveBeenCalled();
    expect(mocks.acceptWorkspace).not.toHaveBeenCalled();
  });

  it("closing the dialog dismisses the invite, as Render's ✕ does", async () => {
    openLink();
    await screen.findByRole("dialog");
    await userEvent.keyboard("{Escape}");
    expect(inviteDismissed("workspace", "inv-ws")).toBe(true);
    expect(stored()).toBeNull();
  });

  it("Switch accounts signs out and keeps the token for the link's return", async () => {
    openLink();
    await userEvent.click(
      await screen.findByRole("button", { name: "Switch accounts" }),
    );
    expect(mocks.signOut).toHaveBeenCalledOnce();
    expect(mocks.signOutNext).toBe("/team-invite");
    expect(stored()).toBe(TOKEN);
  });

  it("shows Render's sentence when another email is signed in", async () => {
    mocks.acceptWorkspace.mockRejectedValueOnce(
      gqlError("INVITE_EMAIL_MISMATCH"),
    );
    openLink();
    await userEvent.click(
      await screen.findByRole("button", { name: "Join workspace" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This invite was sent to a different email address. Please switch accounts to accept the invite.",
    );
  });

  it("a lapsed invite shows Render's expired dialog, and Close drops the token", async () => {
    mocks.workspacePreview = refused("INVITE_EXPIRED");
    const onDone = openLink();
    expect(
      await screen.findByRole("heading", {
        name: "This invitation is no longer valid",
      }),
    ).toBeVisible();
    // The dialog's own Close, not its ✕ (which is labelled Close too).
    const close = screen
      .getAllByRole("button", { name: "Close" })
      .find((button) => button.dataset.slot !== "dialog-close");
    await userEvent.click(close!);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(stored()).toBeNull();
    expect(onDone).toHaveBeenCalledWith(true);
  });

  it.each(["INVITE_INVALID", "INVITE_ALREADY_ACCEPTED", "FORBIDDEN"])(
    "an unknown, revoked or used link (%s) opens nothing and spends the token",
    async (code) => {
      mocks.workspacePreview = refused(code);
      const onDone = openLink();
      await waitFor(() => expect(onDone).toHaveBeenCalledWith(false));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(stored()).toBeNull();
    },
  );

  it("waits for the preview before opening anything", () => {
    mocks.workspacePreview = {
      data: undefined,
      loading: true,
      error: undefined,
    };
    const onDone = openLink();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onDone).not.toHaveBeenCalled();
    expect(stored()).toBe(TOKEN);
  });

  it("offers a retry when the preview could not be read, keeping the token", async () => {
    mocks.workspacePreview = {
      data: undefined,
      loading: false,
      error: new TypeError("offline"),
    };
    const onDone = openLink();
    expect(await screen.findByRole("dialog")).toHaveTextContent(
      "Invitation unavailable",
    );
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(mocks.refetch).toHaveBeenCalled();
    expect(stored()).toBe(TOKEN);
    expect(onDone).not.toHaveBeenCalled();
  });
});

describe("the emailed link's organization dialog", () => {
  it("shows Render's organization dialog and goes to the organization once joined", async () => {
    const onDone = openLink("organization");
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("You've been invited to join Acme Org");
    await userEvent.click(
      screen.getByRole("button", { name: "Join organization" }),
    );
    expect(mocks.acceptOrganization).toHaveBeenCalledWith({
      variables: { token: TOKEN },
    });
    await userEvent.click(
      await screen.findByRole("button", { name: "Go to organization" }),
    );
    await waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({
        to: "/org/$orgId/workspaces",
        params: { orgId: "org-acme" },
      }),
    );
    expect(onDone).toHaveBeenCalledWith(true);
    expect(stored()).toBeNull();
  });

  it("Join for someone already in the org dismisses the invite and closes, as Render's does", async () => {
    mocks.organizationPreview = organizationPreview({ alreadyMember: true });
    const onDone = openLink("organization");
    await userEvent.click(
      await screen.findByRole("button", { name: "Join organization" }),
    );
    expect(mocks.acceptOrganization).not.toHaveBeenCalled();
    expect(inviteDismissed("organization", "inv-org")).toBe(true);
    expect(stored()).toBeNull();
    expect(onDone).toHaveBeenCalledWith(true);
  });

  it("a used organization link opens nothing", async () => {
    mocks.organizationPreview = refused("INVITE_ALREADY_ACCEPTED");
    const onDone = openLink("organization");
    await waitFor(() => expect(onDone).toHaveBeenCalledWith(false));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(stored()).toBeNull();
  });
});
