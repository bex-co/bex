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
}));
import { InviteFallbackPage } from "../invite-fallback-page";
const TOKEN = "0123456789abcdef0123456789abcdef";
const SIGN_UP = {
  to: "/auth/sign-up",
  search: { next: "/invite", flow: undefined, login_challenge: undefined },
  replace: true,
};

beforeEach(() => {
  window.sessionStorage.clear();
  window.history.replaceState(null, "", `/invite#invite=${TOKEN}`);
  vi.clearAllMocks();
});

// w10/m1115: the emailed link is a browser handoff. Signed in, it opens
// Render's dialog over the dashboard home; signed out, it lands on sign-up as
// Render's does (w10/m1207), without the token ever entering an auth URL.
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

  it("signed out, stores the token, scrubs the URL and replaces itself with sign-up, the token out of its URL", async () => {
    render(<InviteFallbackPage authenticated={false} />);
    await waitFor(() => expect(router.navigate).toHaveBeenCalledWith(SIGN_UP));
    expect(JSON.stringify(router.navigate.mock.calls)).not.toContain(TOKEN);
    expect(window.location.hash).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(TOKEN);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });

  it("signed out, an organization link lands on sign-up and waits in this tab", async () => {
    window.history.replaceState(null, "", `/invite#org-invite=${TOKEN}`);
    render(<InviteFallbackPage authenticated={false} />);
    await waitFor(() => expect(router.navigate).toHaveBeenCalledWith(SIGN_UP));
    expect(window.location.hash).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBe(
      `org:${TOKEN}`,
    );
  });

  it("signed out, a malformed link lands on the ordinary sign-up page and stores nothing", async () => {
    window.sessionStorage.setItem(INVITE_TOKEN_STORAGE_KEY, TOKEN);
    window.history.replaceState(null, "", "/invite?invite=invalid");
    render(<InviteFallbackPage authenticated={false} />);
    await waitFor(() => expect(router.navigate).toHaveBeenCalledWith(SIGN_UP));
    expect(window.location.search).toBe("");
    expect(window.sessionStorage.getItem(INVITE_TOKEN_STORAGE_KEY)).toBeNull();
  });

  it.each([true, false])(
    "a browser that cannot keep the token is told so and goes nowhere (signed in: %s)",
    async (authenticated) => {
      const setItem = vi
        .spyOn(Storage.prototype, "setItem")
        .mockImplementation(() => {
          throw new Error("QuotaExceededError");
        });
      try {
        render(<InviteFallbackPage authenticated={authenticated} />);
        expect(await screen.findByRole("alert")).toHaveTextContent(
          "couldn’t save your invitation",
        );
        expect(window.location.hash).toBe("");
        expect(router.navigate).not.toHaveBeenCalled();
        await userEvent.click(
          screen.getByRole("button", { name: "Continue to bex" }),
        );
        expect(router.navigate).toHaveBeenCalledWith({
          to: "/",
          replace: true,
        });
      } finally {
        setItem.mockRestore();
      }
    },
  );
});
