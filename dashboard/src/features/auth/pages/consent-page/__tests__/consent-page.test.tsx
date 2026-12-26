import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderToString } from "react-dom/server";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type {
  ConsentErrorCode,
  ConsentErrorResult,
  ConsentView,
} from "@/common/server-fn/hydra-consent";

// The page is a pure render of the loader data the route's GET handler produced
// (docs/ADR012-auth.md §7, w4/m16) — mock the route accessor so the test drives
// that data directly, with no router mount and no Hydra.
const routeData = vi.hoisted(() => ({
  consent: null as ConsentView | null,
  consentError: null as ConsentErrorResult | null,
  challenge: undefined as string | undefined,
}));
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  getRouteApi: () => ({
    useLoaderData: () => ({
      consent: routeData.consent,
      consentError: routeData.consentError,
    }),
    useSearch: () => ({ consent_challenge: routeData.challenge }),
  }),
}));

const endBrowserSession = vi.hoisted(() => vi.fn(async () => {}));
vi.mock("@/common/lib/ory/logout", () => ({ endBrowserSession }));

import ConsentPage from "@/features/auth/pages/consent-page";
import { stashDeviceCode } from "@/features/auth/lib/device-code";

const SWITCH_URL = "https://oauth.bex.co/oauth2/auth?state=s&prompt=login";

const view = (overrides: Partial<ConsentView> = {}): ConsentView => ({
  challenge: "challenge-1",
  clientId: "51fb9b2c-agent",
  clientName: "Claude Code",
  platformClient: false,
  deviceLogin: false,
  redirectOrigin: "https://agent.example",
  scopes: ["openid", "offline_access"],
  audiences: ["https://api.bex.co/mcp"],
  csrfToken: "csrf-token-1",
  retryAfterFailure: false,
  remembered: true,
  account: { email: "ada@example.com", name: "Ada" },
  switchAccountUrl: SWITCH_URL,
  chooseAccount: false,
  ...overrides,
});

const replace = vi.fn();
const reload = vi.fn();
const assign = vi.fn();

beforeEach(() => {
  routeData.consent = null;
  routeData.consentError = null;
  routeData.challenge = undefined;
  replace.mockClear();
  reload.mockClear();
  assign.mockClear();
  endBrowserSession.mockReset();
  sessionStorage.clear();
  vi.stubGlobal("location", {
    href: "https://dashboard.bex.co/auth/consent?consent_challenge=challenge-1",
    replace,
    reload,
    assign,
  });
});

describe("ConsentPage", () => {
  it("names the client and lists every requested scope and audience", () => {
    routeData.consent = view();

    render(<ConsentPage />);

    expect(screen.getAllByText("Claude Code").length).toBeGreaterThan(0);
    expect(screen.getByText("51fb9b2c-agent")).toBeInTheDocument();
    expect(screen.getByText("https://agent.example")).toBeInTheDocument();
    expect(screen.getByText("openid")).toBeInTheDocument();
    expect(screen.getByText("offline_access")).toBeInTheDocument();
    expect(screen.getByText("https://api.bex.co/mcp")).toBeInTheDocument();
  });

  it("says an app is not bex's, as Render does, whatever it calls itself", () => {
    routeData.consent = view({ clientName: "bex mobile" });

    render(<ConsentPage />);

    expect(
      screen.getByText("bex mobile is not owned or operated by bex."),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/only if you just started signing in/),
    ).not.toBeInTheDocument();
  });

  it("tells the person when to approve bex's own app, and never that it is verified", () => {
    routeData.consent = view({
      clientId: "bex-mobile",
      clientName: "bex mobile",
      platformClient: true,
      redirectOrigin: "co.bex.mobile:",
    });

    const { container } = render(<ConsentPage />);

    expect(
      screen.getByText(
        "Approve only if you just started signing in from this app.",
      ),
    ).toBeInTheDocument();
    expect(container).not.toHaveTextContent(
      /third.party|verified|not owned or operated/i,
    );
    expect(container.querySelector("[class*=shield]")).toBeNull();
  });

  describe("a CLI sign-in (`bex login`)", () => {
    const cli = () =>
      view({
        clientId: "429024F5E608930E2A65EF92591A25CC",
        clientName: "bex CLI",
        platformClient: true,
        deviceLogin: true,
        redirectOrigin: undefined,
        remembered: false,
        switchAccountUrl: undefined,
      });
    const compare = /this code matches the one in your terminal/;

    it("shows the account and the code to compare with the terminal's", () => {
      stashDeviceCode("ABCD-EFGH");
      routeData.consent = cli();

      render(<ConsentPage />);

      expect(screen.getAllByText("bex CLI").length).toBeGreaterThan(0);
      expect(screen.getByText("ada@example.com")).toBeInTheDocument();
      expect(screen.getByText("ABCD-EFGH")).toBeInTheDocument();
      expect(screen.getByText(compare)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Approve" })).toBeVisible();
      expect(screen.getByRole("button", { name: "Deny" })).toBeVisible();
    });

    it("asks for no comparison in a tab that holds no code", () => {
      routeData.consent = cli();

      render(<ConsentPage />);

      expect(screen.queryByText(compare)).not.toBeInTheDocument();
      expect(
        screen.queryByText("Code of this sign-in"),
      ).not.toBeInTheDocument();
      expect(
        screen.getByText(
          "Approve only if you just started signing in from this app.",
        ),
      ).toBeInTheDocument();
    });

    it("shows another client's request no code the tab still holds", () => {
      stashDeviceCode("ABCD-EFGH");
      routeData.consent = view();

      render(<ConsentPage />);

      expect(screen.queryByText("ABCD-EFGH")).not.toBeInTheDocument();
    });
  });

  it("says the approval is remembered only when the next authorization will skip the page", () => {
    const hint = /remembered for an hour/;
    routeData.consent = view();
    const { unmount } = render(<ConsentPage />);
    expect(screen.getByText(hint)).toBeInTheDocument();
    unmount();

    routeData.consent = view({ remembered: false });
    render(<ConsentPage />);
    expect(screen.queryByText(hint)).not.toBeInTheDocument();
  });

  it("describes granular capabilities and highlights write/sensitive risk", () => {
    routeData.consent = view({
      scopes: ["openid", "bex.read", "bex.write", "bex.sensitive"],
    });

    render(<ConsentPage />);

    expect(
      screen.getByText(
        "Read ordinary workspace resources (services, logs, metrics)",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Change workspace resources (deploy, restart, create, delete, billing)",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Read secrets and connection strings (env vars, database URLs, files)",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("bex.write")).toBeInTheDocument();
    expect(screen.getByText("bex.sensitive")).toBeInTheDocument();
  });

  it("posts the decision back with the challenge and its CSRF token", () => {
    routeData.consent = view();

    const { container } = render(<ConsentPage />);

    const form = container.querySelector("form")!;
    expect(form.getAttribute("method")).toBe("post");
    expect(form.getAttribute("action")).toBe(
      "/auth/consent?consent_challenge=challenge-1",
    );
    expect(
      container.querySelector('input[name="consent_challenge"]'),
    ).toHaveValue("challenge-1");
    expect(container.querySelector('input[name="csrf_token"]')).toHaveValue(
      "csrf-token-1",
    );
    const decisions = [
      ...container.querySelectorAll('button[name="decision"]'),
    ];
    expect(decisions.map((b) => b.getAttribute("value")).sort()).toEqual([
      "approve",
      "deny",
    ]);
  });

  it("still carries the pressed button's decision once the form is submitting", () => {
    // The pressed button IS the decision — it carries `name="decision"`, and the
    // browser reads the entry list only *after* the submit handler returns,
    // excluding any control disabled by then. So disabling the buttons on submit
    // (to guard a double-click) drops the submitter's own field: the POST lands
    // with a challenge, a CSRF token, and no decision at all — a 400 for every
    // real browser, while a scripted client that posts the three fields itself
    // sails through untouched. Found in a real browser (w4/m17 t001).
    routeData.consent = view();

    const { container } = render(<ConsentPage />);
    const form = container.querySelector("form")!;
    const approve = container.querySelector<HTMLButtonElement>(
      'button[value="approve"]',
    )!;
    fireEvent.submit(form, { submitter: approve });

    // The submitter must remain a successful control after the submit handler.
    // FormData(form) excludes submit buttons, so check the decision separately.
    expect(form).toHaveAttribute("aria-busy", "true");
    expect(approve).toBeEnabled();
    expect(approve.form).toBe(form);
    expect(approve).toHaveAttribute("name", "decision");
    expect(approve).toHaveValue("approve");
    const sent = new FormData(form);
    expect(sent.get("consent_challenge")).toBe("challenge-1");
    expect(sent.get("csrf_token")).toBe("csrf-token-1");
  });

  it("loads again when Back restores it as it was left, its buttons spent", () => {
    // The browser's back/forward cache keeps the page's state, `submitting`
    // included: neither button would do anything. The server knows what became
    // of the request.
    routeData.consent = view();
    const show = (persisted: boolean) =>
      fireEvent(window, Object.assign(new Event("pageshow"), { persisted }));

    const { unmount } = render(<ConsentPage />);
    show(false);
    expect(reload).not.toHaveBeenCalled();
    show(true);
    expect(reload).toHaveBeenCalledOnce();

    unmount();
    show(true);
    expect(reload).toHaveBeenCalledOnce();
  });

  it("surfaces a failed decision instead of silently re-asking", () => {
    routeData.consent = view({ retryAfterFailure: true });

    render(<ConsentPage />);

    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("reloads as a document when it arrives by client-side navigation with a challenge", () => {
    // The login-first bounce returns here via the router, which never runs the
    // GET server handler — so there is no consent view to render. Reloading is
    // what makes the handler answer (and the reload is what the user came for).
    routeData.consent = null;
    routeData.challenge = "challenge-1";

    render(<ConsentPage />);

    expect(replace).toHaveBeenCalledWith(
      "https://dashboard.bex.co/auth/consent?consent_challenge=challenge-1",
    );
  });

  it("keeps the request on screen when the loaders run again in the browser, where there is no view", () => {
    // The first workspace a browser resolves invalidates the router.
    routeData.consent = view();
    routeData.challenge = "challenge-1";

    const { rerender } = render(<ConsentPage />);
    routeData.consent = null;
    rerender(<ConsentPage />);

    expect(replace).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Approve" })).toBeEnabled();
  });

  it("shows the expired state — not a reload loop — when there is no challenge at all", () => {
    routeData.consent = null;
    routeData.challenge = undefined;

    render(<ConsentPage />);

    expect(replace).not.toHaveBeenCalled();
    expect(screen.getByRole("link")).toHaveAttribute("href", "/");
  });

  // w10/m8 t002: a recoverable GET/POST failure renders inside AuthPageShell
  // with error-specific copy instead of the bare text body the checks used to
  // return directly.
  it.each([
    ["pkce_required", "Invalid authorization request"],
    ["not_configured", "Authorization unavailable"],
    ["wrong_user", "Signed in as the wrong account"],
    ["expired", "Authorization expired"],
  ] satisfies [ConsentErrorCode, string][])(
    "renders the %s error state with its own copy",
    (code, expectedTitle) => {
      routeData.consent = null;
      routeData.consentError = { errorCode: code };
      routeData.challenge = "challenge-1";

      render(<ConsentPage />);

      expect(screen.getByText(expectedTitle)).toBeInTheDocument();
    },
  );

  it("names the missing capability scopes on a scope_required refusal (round-14 #1)", () => {
    routeData.consent = null;
    routeData.consentError = {
      errorCode: "scope_required",
      requiredScopes: ["bex.read", "bex.write", "bex.sensitive"],
    };
    routeData.challenge = "challenge-1";

    render(<ConsentPage />);

    expect(
      screen.getByText("Invalid authorization request"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/bex\.read, bex\.write, bex\.sensitive/),
    ).toBeInTheDocument();
  });

  it("sends the person with an expired request back to the app", () => {
    routeData.consentError = { errorCode: "expired" };
    routeData.challenge = "challenge-1";

    render(<ConsentPage />);

    expect(
      screen.getByText(
        "Start the connection again from the app that sent you here.",
      ),
    ).toBeInTheDocument();
    expect(replace).not.toHaveBeenCalled();
    expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
    expect(screen.getByRole("link")).toHaveAttribute("href", "/");
  });

  it.each([
    "session_unavailable", // w39/m3
    "provider_unavailable",
  ] satisfies ConsentErrorCode[])(
    "offers a retry of the same URL on %s",
    (errorCode) => {
      routeData.consentError = { errorCode };
      routeData.challenge = "challenge-1";

      render(<ConsentPage />);

      expect(screen.getByText("Authorization unavailable")).toBeInTheDocument();
      expect(reload).not.toHaveBeenCalled();
      fireEvent.click(screen.getByRole("button", { name: "Try again" }));
      expect(reload).toHaveBeenCalledOnce();
    },
  );

  it("never reloads a recovered error code — the handler already answered", () => {
    routeData.consent = null;
    routeData.consentError = { errorCode: "wrong_user" };
    routeData.challenge = "challenge-1";

    render(<ConsentPage />);

    expect(replace).not.toHaveBeenCalled();
    expect(screen.getByRole("link")).toHaveAttribute("href", "/");
  });

  describe("in a browser signed in with another account", () => {
    const useAnother = () =>
      screen.queryByRole("button", { name: "Use another account" });

    it("signs the browser out, then restarts the request", async () => {
      routeData.consentError = {
        errorCode: "wrong_user",
        switchAccountUrl: SWITCH_URL,
      };
      routeData.challenge = "challenge-1";
      let signedOut = () => {};
      endBrowserSession.mockImplementation(
        () => new Promise<void>((resolve) => (signedOut = resolve)),
      );
      render(<ConsentPage />);

      fireEvent.click(useAnother()!);
      expect(endBrowserSession).toHaveBeenCalledOnce();
      expect(useAnother()).toBeDisabled();
      expect(assign).not.toHaveBeenCalled();
      signedOut();
      await waitFor(() => expect(assign).toHaveBeenCalledWith(SWITCH_URL));
    });

    it("has no button for a request that cannot be restarted", () => {
      routeData.consentError = { errorCode: "wrong_user" };
      routeData.challenge = "challenge-1";
      render(<ConsentPage />);
      expect(useAnother()).not.toBeInTheDocument();
    });
  });

  describe("the account that grants the access", () => {
    const switchButton = () =>
      screen.queryByRole("button", {
        name: "Sign out and use a different account",
      });

    it("shows it, and signs the browser out before another account takes over", async () => {
      routeData.consent = view();
      let signedOut = () => {};
      endBrowserSession.mockImplementation(
        () => new Promise<void>((resolve) => (signedOut = resolve)),
      );
      render(<ConsentPage />);
      expect(screen.getByText("Ada")).toBeInTheDocument();
      expect(screen.getByText("ada@example.com")).toBeInTheDocument();

      fireEvent.click(switchButton()!);
      expect(endBrowserSession).toHaveBeenCalledOnce();
      expect(assign).not.toHaveBeenCalled();
      signedOut();
      await waitFor(() => expect(assign).toHaveBeenCalledWith(SWITCH_URL));
    });

    it("stays on the page when the sign-out fails", async () => {
      routeData.consent = view();
      endBrowserSession.mockRejectedValue(new Error("kratos is down"));
      const logged = vi.spyOn(console, "error").mockReturnValue();
      render(<ConsentPage />);

      fireEvent.click(switchButton()!);
      await waitFor(() => expect(logged).toHaveBeenCalled());
      await waitFor(() => expect(switchButton()).toBeEnabled());
      expect(assign).not.toHaveBeenCalled();
      logged.mockRestore();
    });

    it("offers no switch for an authorization that cannot be restarted", () => {
      routeData.consent = view({
        switchAccountUrl: undefined,
        chooseAccount: true,
      });
      render(<ConsentPage />);
      expect(screen.getByText("ada@example.com")).toBeInTheDocument();
      expect(switchButton()).not.toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Approve" }),
      ).toBeInTheDocument();
    });
  });

  describe("a client that asked for a choice of account", () => {
    const approve = () => screen.queryByRole("button", { name: "Approve" });

    it("asks before it offers Approve", () => {
      routeData.consent = view({ chooseAccount: true });
      render(<ConsentPage />);
      expect(approve()).not.toBeInTheDocument();

      fireEvent.click(
        screen.getByRole("button", { name: "Continue as ada@example.com" }),
      );
      expect(approve()).toBeInTheDocument();
      expect(endBrowserSession).not.toHaveBeenCalled();
    });

    it("offers no button that does nothing before the page's script runs", () => {
      routeData.consent = view({ chooseAccount: true });
      const html = renderToString(<ConsentPage />);
      const buttons = html.match(/<button[^>]*>/g) ?? [];
      const own = buttons.filter((b) => !b.includes("aria-haspopup"));
      expect(own).toHaveLength(2);
      // The attribute: every button's classes say `disabled:` too.
      for (const button of own) expect(button).toContain('disabled=""');
    });

    it("signs the browser out for another account", async () => {
      routeData.consent = view({ chooseAccount: true });
      render(<ConsentPage />);
      fireEvent.click(
        screen.getByRole("button", { name: "Use another account" }),
      );
      await waitFor(() => expect(assign).toHaveBeenCalledWith(SWITCH_URL));
      expect(endBrowserSession).toHaveBeenCalledOnce();
    });

    it("does not ask again after a decision that failed", () => {
      routeData.consent = view({
        chooseAccount: true,
        retryAfterFailure: true,
      });
      render(<ConsentPage />);
      expect(approve()).toBeInTheDocument();
    });
  });
});
