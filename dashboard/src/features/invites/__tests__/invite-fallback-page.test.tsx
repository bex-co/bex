import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";
import { rememberInviteReturn } from "../invite-return";
import { inviteDismissed } from "../invite-dismissal";
import { memoryStorage } from "@/test/mocks/storage";

const state = vi.hoisted(() => ({
  details: {
    inviteId: "inv-ws",
    workspaceId: "tea-target",
    workspaceName: "Acme",
    role: "DEVELOPER",
    inviterEmail: "alex@example.com",
    alreadyMember: false,
  },
  loading: false,
  expired: false,
  errorKey: null as string | null,
  busy: false,
  joined: false,
  retryable: true,
  accept: vi.fn(),
  open: vi.fn(),
  retry: vi.fn(),
}));
vi.mock("@/features/team/hooks/use-invite-redemption", () => ({
  useInviteRedemption: () => state,
}));
const orgState = vi.hoisted(() => ({
  details: {
    inviteId: "inv-org",
    organizationId: "org-target",
    organizationName: "Acme Org",
    role: "OWNER",
    inviterEmail: "alex@example.com",
    alreadyMember: false,
  },
  loading: false,
  expired: false,
  errorKey: null as string | null,
  busy: false,
  joined: false,
  retryable: true,
  accept: vi.fn(),
  open: vi.fn(),
  retry: vi.fn(),
  onOpened: null as ((organizationId: string) => void) | null,
}));
vi.mock(
  "@/features/organizations/hooks/use-organization-invite-redemption",
  () => ({
    useOrganizationInviteRedemption: (
      _token: string,
      onOpened: (organizationId: string) => void,
    ) => {
      orgState.onOpened = onOpened;
      return orgState;
    },
  }),
);
const signOut = vi.hoisted(() => ({
  next: undefined as string | undefined,
  signOut: vi.fn(),
}));
vi.mock("@/common/hooks/use-sign-out", () => ({
  useSignOut: (next?: string) => {
    signOut.next = next;
    return { signOut: signOut.signOut, signingOut: false };
  },
}));
vi.mock("@tanstack/react-router", () => ({
  useLocation: () => ({
    href: window.location.pathname + window.location.search,
  }),
  Link: ({
    to,
    search,
    children,
  }: {
    to: string;
    search: { next?: string };
    children: React.ReactNode;
  }) => <a href={`${to}?next=${search.next}`}>{children}</a>,
}));
import { InviteFallbackPage } from "../invite-fallback-page";
const TOKEN = "0123456789abcdef0123456789abcdef";

beforeEach(() => {
  window.sessionStorage.clear();
  vi.stubGlobal("localStorage", memoryStorage());
  window.history.replaceState(null, "", `/invite#invite=${TOKEN}`);
  state.busy = false;
  state.joined = false;
  state.expired = false;
  state.errorKey = null;
  orgState.joined = false;
  orgState.expired = false;
  orgState.errorKey = null;
  orgState.onOpened = null;
  vi.clearAllMocks();
});

describe("invitation page", () => {
  it("offers sign-up and sign-in while preserving the token outside auth URLs", async () => {
    const navigate = vi.fn();
    render(<InviteFallbackPage authenticated={false} continueTo={navigate} />);
    expect(
      await screen.findByRole("link", { name: "Sign up" }),
    ).toHaveAttribute("href", "/auth/sign-up?next=/invite");
    expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/auth/login?next=/invite",
    );
    expect(window.location.hash).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
    expect(navigate).not.toHaveBeenCalled();
  });
  it("shows Render's dialog: who invited the signed-in account to what, then joins on Join", async () => {
    render(
      <InviteFallbackPage
        authenticated
        email="bob@example.com"
        continueTo={vi.fn()}
      />,
    );
    expect(
      await screen.findByRole("heading", {
        name: "alex@example.com invited you to Acme",
      }),
    ).toBeVisible();
    expect(
      screen.getByText(
        (_, el) =>
          el?.textContent ===
          "Join Acme to build and deploy apps with alex@example.com and other team members.",
      ),
    ).toBeVisible();
    expect(screen.getByText("bob@example.com")).toBeVisible();
    expect(
      screen.getByText("Need to join with a different account?"),
    ).toBeVisible();
    expect(state.accept).not.toHaveBeenCalled();
    await userEvent.click(
      screen.getByRole("button", { name: "Join workspace" }),
    );
    expect(state.accept).toHaveBeenCalledOnce();
  });
  it("shows Render's sentence when the invite was sent to another email", async () => {
    state.errorKey = "email-mismatch";
    render(<InviteFallbackPage authenticated continueTo={vi.fn()} />);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This invite was sent to a different email address. Please switch accounts to accept the invite.",
    );
    expect(
      screen.getByRole("button", { name: "Join workspace" }),
    ).toBeEnabled();
  });
  it("shows Render's catch-all when Join fails", async () => {
    state.errorKey = "failed";
    render(<InviteFallbackPage authenticated continueTo={vi.fn()} />);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We’re sorry. We weren’t able to add you to this team. Try again?",
    );
  });
  it("Switch accounts signs out and returns to the invite, keeping it in this tab", async () => {
    render(<InviteFallbackPage authenticated continueTo={vi.fn()} />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Switch accounts" }),
    );
    expect(signOut.signOut).toHaveBeenCalledOnce();
    expect(signOut.next).toBe("/invite");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
    expect(state.accept).not.toHaveBeenCalled();
  });
  it("offers Go to workspace once joined, as Render's joined dialog", async () => {
    state.joined = true;
    const navigate = vi.fn();
    render(<InviteFallbackPage authenticated continueTo={navigate} />);
    expect(
      await screen.findByRole("heading", {
        name: "You’re officially part of Acme!",
      }),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Join workspace" }),
    ).not.toBeInTheDocument();
    await userEvent.click(
      screen.getByRole("button", { name: "Go to workspace" }),
    );
    expect(state.open).toHaveBeenCalledOnce();
    await userEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(navigate).toHaveBeenCalledWith("/");
  });
  it("shows Render's expired dialog for a lapsed invite", async () => {
    state.expired = true;
    const navigate = vi.fn();
    render(<InviteFallbackPage authenticated continueTo={navigate} />);
    expect(
      await screen.findByRole("heading", {
        name: "This invitation is no longer valid",
      }),
    ).toBeVisible();
    expect(
      screen.getByText(
        "If you’re still expecting an invitation, contact your administrator for a new one.",
      ),
    ).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(navigate).toHaveBeenCalledWith("/");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
  });
  it("Dismiss invite hides it in this browser and returns to the previous page", async () => {
    rememberInviteReturn("/workspace/settings");
    const navigate = vi.fn();
    render(<InviteFallbackPage authenticated continueTo={navigate} />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Dismiss invite" }),
    );
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
    expect(inviteDismissed("workspace", "inv-ws")).toBe(true);
    expect(navigate).toHaveBeenCalledWith("/workspace/settings");
    expect(state.accept).not.toHaveBeenCalled();
  });
  it("rejects malformed links and cannot fall back to an older pending invitation", async () => {
    window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
    window.history.replaceState(null, "", "/invite?invite=invalid");
    render(<InviteFallbackPage authenticated continueTo={vi.fn()} />);
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(
        "invalid or was revoked",
      ),
    );
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Join workspace" }),
    ).not.toBeInTheDocument();
  });
});

// w7/083, w10/m1104: an organization invite's link is reviewed and joined here
// too.
describe("organization invitation page", () => {
  beforeEach(() => {
    window.history.replaceState(null, "", `/invite#org-invite=${TOKEN}`);
  });

  it("asks a signed-out visitor to sign in and keeps the org invite", async () => {
    render(<InviteFallbackPage authenticated={false} continueTo={vi.fn()} />);
    expect(
      await screen.findByRole("heading", { name: "Organization invitation" }),
    ).toBeVisible();
    expect(
      screen.getByText(
        "Create an account or sign in to review your organization invitation.",
      ),
    ).toBeVisible();
    expect(window.location.hash).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(
      `org:${TOKEN}`,
    );
  });

  it("shows Render's organization dialog, then joins on Join organization", async () => {
    render(
      <InviteFallbackPage
        authenticated
        email="bob@example.com"
        continueTo={vi.fn()}
      />,
    );
    expect(
      await screen.findByRole("heading", {
        name: "You've been invited to join Acme Org",
      }),
    ).toBeVisible();
    expect(
      screen.getByText(
        (_, el) =>
          el?.textContent ===
          "Join Acme Org to build and deploy apps with your other organization members.",
      ),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Join workspace" }),
    ).not.toBeInTheDocument();
    expect(orgState.accept).not.toHaveBeenCalled();
    await userEvent.click(
      screen.getByRole("button", { name: "Join organization" }),
    );
    expect(orgState.accept).toHaveBeenCalledOnce();
    expect(state.accept).not.toHaveBeenCalled();
  });

  it("Dismiss invite remembers the org invite by its id", async () => {
    render(<InviteFallbackPage authenticated continueTo={vi.fn()} />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Dismiss invite" }),
    );
    expect(inviteDismissed("organization", "inv-org")).toBe(true);
    expect(inviteDismissed("workspace", "inv-org")).toBe(false);
  });

  it("opens the organization's Workspaces page from the joined dialog", async () => {
    orgState.joined = true;
    const navigate = vi.fn();
    render(<InviteFallbackPage authenticated continueTo={navigate} />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Go to organization" }),
    );
    expect(orgState.open).toHaveBeenCalledOnce();
    orgState.onOpened?.("org-target");
    expect(navigate).toHaveBeenCalledWith("/org/org-target/workspaces");
  });
});
