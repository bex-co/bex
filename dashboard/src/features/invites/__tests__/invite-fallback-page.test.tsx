import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { INVITE_TOKEN_STORAGE_KEY } from "@/common/lib/invite-token";

const router = vi.hoisted(() => ({ navigate: vi.fn() }));
vi.mock("@tanstack/react-router", () => ({
  useNavigate: () => router.navigate,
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
  window.history.replaceState(null, "", `/invite#invite=${TOKEN}`);
  vi.clearAllMocks();
});

// w10/m1115: the emailed link is a browser handoff. Signed in, it opens
// Render's dialog over the dashboard home; signed out, it offers sign-up and
// sign-in without the token ever entering an auth URL.
describe("the emailed link's handoff", () => {
  it("signed in, stores the token, scrubs the URL and replaces itself with the dashboard home", async () => {
    render(<InviteFallbackPage authenticated />);
    await waitFor(() =>
      expect(router.navigate).toHaveBeenCalledWith({ to: "/", replace: true }),
    );
    expect(window.location.hash).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });

  it("signed in, an organization link waits in this tab for the dialog too", async () => {
    window.history.replaceState(null, "", `/invite#org-invite=${TOKEN}`);
    render(<InviteFallbackPage authenticated />);
    await waitFor(() =>
      expect(router.navigate).toHaveBeenCalledWith({ to: "/", replace: true }),
    );
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(
      `org:${TOKEN}`,
    );
  });

  it("signed in, a malformed link stores nothing and cannot fall back to an older invite", async () => {
    window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
    window.history.replaceState(null, "", "/invite?invite=invalid");
    render(<InviteFallbackPage authenticated />);
    await waitFor(() =>
      expect(router.navigate).toHaveBeenCalledWith({ to: "/", replace: true }),
    );
    expect(window.location.search).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
  });

  it("signed out, offers sign-up and sign-in while keeping the token out of auth URLs", async () => {
    render(<InviteFallbackPage authenticated={false} />);
    const signUp = await screen.findByRole("link", { name: "Sign up" });
    expect(signUp).toHaveAttribute("href", "/auth/sign-up?next=/invite");
    const signIn = screen.getByRole("link", { name: "Sign in" });
    expect(signIn).toHaveAttribute("href", "/auth/login?next=/invite");
    for (const link of [signUp, signIn])
      expect(link.getAttribute("href")).not.toContain(TOKEN);
    expect(window.location.hash).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
    expect(router.navigate).not.toHaveBeenCalled();
  });

  it("signed out, Not now drops the token and goes on to the dashboard", async () => {
    render(<InviteFallbackPage authenticated={false} />);
    await userEvent.click(
      await screen.findByRole("button", { name: "Not now" }),
    );
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
    expect(router.navigate).toHaveBeenCalledWith({ to: "/", replace: true });
  });

  it("signed out, asks to sign in for an organization invite and keeps it", async () => {
    window.history.replaceState(null, "", `/invite#org-invite=${TOKEN}`);
    render(<InviteFallbackPage authenticated={false} />);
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

  it("signed out, a malformed link says it is invalid", async () => {
    window.history.replaceState(null, "", "/invite?invite=invalid");
    render(<InviteFallbackPage authenticated={false} />);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "invalid or was revoked",
    );
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });
});
