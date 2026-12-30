import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  kratosFlow,
  kratosNode as node,
  oryField,
  signInNodes,
} from "@/test/kratos-flow";

// The sign-in, sign-up and forgot-password pages with their real form, flow hook
// and Ory client, in a browser that another tab signed in; Kratos, the router and
// the sign-out are the test's.
const navigate = vi.fn();
const endBrowserSession = vi.fn<() => Promise<void>>();
let search: { login_challenge?: string; next?: string };
let session: object | null;
let invalidate: () => Promise<void>;
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
  useLoaderData: () => [],
  useNavigate: () => navigate,
  useRouteContext: () => ({ session }),
  useRouter: () => ({ invalidate: () => invalidate() }),
  useSearch: () => search,
}));
vi.mock("@/features/invites/use-signed-out-invite", () => ({
  useSignedOutInviteName: () => null,
}));
vi.mock("@/common/lib/ory/logout", () => ({
  endBrowserSession: () => endBrowserSession(),
}));

import ForgotPasswordPage from "@/features/auth/pages/forgot-password-page";
import LoginPage from "@/features/auth/pages/login-page";
import RegisterPage from "@/features/auth/pages/register-page";

const OTHER = { identity: { traits: { email: "ada@example.com" } } };
const ORIGIN = "https://dashboard.bex.co";
const assign = vi.fn();

function openAt(path: string) {
  vi.stubGlobal("location", {
    href: ORIGIN + path,
    origin: ORIGIN,
    pathname: path.split("?")[0],
    search: "?here=1",
    hash: "",
    assign,
  });
}

/** Kratos v26.2.0 in that browser: it gives `form`, or none where that is a
 *  Response, and `refuse` answers each submit. `whoami` is what it says about the
 *  browser. */
function kratos(
  form: () => object,
  refuse: () => object,
  whoami: () => Response = () => Response.json(session),
) {
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    if (init?.method === "POST")
      return Response.json(refuse(), { status: 400 });
    if (url.endsWith("/sessions/whoami")) return whoami();
    const given = form();
    return given instanceof Response ? given : Response.json(given);
  });
}

/** Another tab signs `account` in, which the root route learns when it asks. */
function signInElsewhere(
  page: ReturnType<typeof render>,
  drawn: React.ReactElement,
  account: object | null,
) {
  invalidate = async () => {
    session = account;
    page.rerender(drawn);
  };
}

const heading = () =>
  screen.findByRole("heading", { name: "Already signed in" });
const click = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

const PLACES: [string, typeof search, string][] = [
  ["the dashboard", {}, "/"],
  ["the page it was for", { next: "/billing?tab=plan" }, "/billing?tab=plan"],
  ["no other site", { next: "https://evil.example/" }, "/"],
  [
    "the app that began it",
    { login_challenge: "challenge-1", next: "/billing" },
    "/auth/login?login_challenge=challenge-1",
  ],
];
const RELOAD = "This browser is already signed in. Please reload the page.";

beforeEach(() => {
  navigate.mockReset();
  assign.mockReset();
  endBrowserSession.mockReset().mockResolvedValue();
  search = {};
  session = null;
});

describe("a sign-up's code in a browser signed in meanwhile", () => {
  const CODE_STEP = [
    node("default", "csrf_token", "hidden", "csrf-1"),
    node("default", "traits.email", "hidden", "dev@example.com"),
    node("code", "code", "text"),
    node("code", "method", "submit", "code"),
  ];

  beforeEach(() => {
    openAt("/auth/sign-up?here=1");
    kratos(
      () => ({
        ...kratosFlow("registration", "sent_email", CODE_STEP),
        oauth2_login_challenge: search.login_challenge,
      }),
      () => ({ error: { id: "session_already_available", code: 400 } }),
    );
  });

  /** The right code, entered once `account` is signed in from another tab. */
  async function enterCode(account: object | null) {
    const page = render(<RegisterPage />);
    await screen.findByTestId("ory/form/node/input/code");
    signInElsewhere(page, <RegisterPage />, account);
    // The last digit submits.
    fireEvent.change(oryField("code"), { target: { value: "123456" } });
  }

  it("names the account that is signed in, and signs nobody out by itself", async () => {
    await enterCode(OTHER);

    expect(await heading()).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This browser is signed in as ada@example.com, so this sign-up can't continue.",
    );
    expect(endBrowserSession).not.toHaveBeenCalled();
    expect(assign).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
  });

  it.each(PLACES)(
    "goes on to %s as that account on a click",
    async (_to, from, href) => {
      search = from;
      await enterCode(OTHER);
      await heading();

      click("Continue as ada@example.com");

      expect(assign).toHaveBeenCalledExactlyOnceWith(href);
      expect(endBrowserSession).not.toHaveBeenCalled();
    },
  );

  it("starts the same sign-up again, signed out, for another account", async () => {
    await enterCode(OTHER);
    await heading();

    click("Use another account");

    await waitFor(() =>
      expect(assign).toHaveBeenCalledExactlyOnceWith("/auth/sign-up?here=1"),
    );
    expect(endBrowserSession).toHaveBeenCalledOnce();
  });

  it("says so on the form when the account cannot be named", async () => {
    await enterCode(null);
    expect(await screen.findByText(RELOAD)).toBeInTheDocument();
  });

  // Hydra's challenge in the address: Kratos gives a form here to someone signed
  // in, one that no sign-up can go through.
  it("names the account when an app's sign-up is loaded again", async () => {
    search = { login_challenge: "challenge-1" };
    session = OTHER;
    render(<RegisterPage />);
    expect(await heading()).toBeInTheDocument();
  });
});

describe("a password in a browser signed in meanwhile", () => {
  const signInFlow = (messages: unknown[] = [], refresh = false) => ({
    ...kratosFlow("login", "choose_method", signInNodes(), messages),
    oauth2_login_challenge: search.login_challenge,
    return_to: new URL(search.next ?? "/", ORIGIN).href,
    requested_aal: "aal1",
    refresh,
  });
  const DEVELOPERS =
    "A valid session was detected and thus login is not possible. Did you forget to set `?refresh=true`?";
  const refusal = () =>
    signInFlow([{ id: 4000001, type: "error", text: DEVELOPERS }]);

  beforeEach(() => openAt("/auth/login?here=1"));

  /** `email`'s right password, entered once `account` is signed in from another
   *  tab; without one Kratos says that it owes its second factor. */
  async function enterPassword(email: string, account: object | null) {
    kratos(signInFlow, refusal, () =>
      account
        ? Response.json(account)
        : Response.json(
            { error: { id: "session_aal2_required" } },
            { status: 403 },
          ),
    );
    const page = render(<LoginPage />);
    await screen.findByTestId("ory/form/node/input/password");
    signInElsewhere(page, <LoginPage />, account);
    fireEvent.change(oryField("identifier"), { target: { value: email } });
    fireEvent.change(oryField("password"), { target: { value: "hunter2" } });
    fireEvent.click(screen.getByTestId("ory/form/node/button/method"));
  }

  it.each([
    ["the page it was for", { next: "/billing" }, `${ORIGIN}/billing`],
    [
      "the app that began it",
      { login_challenge: "challenge-1" },
      "/auth/login?login_challenge=challenge-1",
    ],
  ])(
    "goes on to %s without a question when it is that account's",
    async (_to, from, href) => {
      search = from;
      await enterPassword("ada@example.com", OTHER);

      await waitFor(() => expect(assign).toHaveBeenCalledExactlyOnceWith(href));
      expect(screen.queryByText("Already signed in")).not.toBeInTheDocument();
      expect(screen.queryByText(DEVELOPERS)).not.toBeInTheDocument();
    },
  );

  it("names the account that is signed in when it is another one's", async () => {
    await enterPassword("dev@example.com", OTHER);

    expect(await heading()).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This browser is signed in as ada@example.com, so this sign-in can't continue.",
    );
    expect(endBrowserSession).not.toHaveBeenCalled();
    expect(assign).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
  });

  it.each(PLACES)(
    "then goes on to %s as that account on a click",
    async (_to, from, href) => {
      search = from;
      await enterPassword("dev@example.com", OTHER);
      await heading();

      click("Continue as ada@example.com");

      expect(assign).toHaveBeenCalledExactlyOnceWith(href);
      expect(endBrowserSession).not.toHaveBeenCalled();
    },
  );

  it("then starts the same sign-in again, signed out, for another account", async () => {
    await enterPassword("dev@example.com", OTHER);
    await heading();

    click("Use another account");

    await waitFor(() =>
      expect(assign).toHaveBeenCalledExactlyOnceWith("/auth/login?here=1"),
    );
    expect(endBrowserSession).toHaveBeenCalledOnce();
  });

  // Kratos sends the browser on to it with nothing but the flow in the address.
  describe("at a second factor", () => {
    const FACTOR = [
      node("default", "csrf_token", "hidden", "csrf-1"),
      node("totp", "totp_code", "text"),
      node("totp", "method", "submit", "totp"),
    ];

    /** The right code, entered once another tab has signed someone else in. */
    async function enterCode(wasFor: object) {
      const factor = {
        ...kratosFlow("login", "choose_method", FACTOR),
        requested_aal: "aal2",
        ...wasFor,
      };
      kratos(
        () => factor,
        () => ({ error: { id: "security_csrf_violation", code: 403 } }),
      );
      const page = render(<LoginPage />);
      await screen.findByTestId("ory/form/node/input/totp_code");
      signInElsewhere(page, <LoginPage />, OTHER);
      fireEvent.change(oryField("totp_code"), { target: { value: "123456" } });
      await heading();
    }

    it.each([
      [
        "the page it was for",
        { return_to: `${ORIGIN}/billing?tab=plan` },
        "/billing?tab=plan",
        "next=%2Fbilling%3Ftab%3Dplan",
      ],
      [
        "the app that began it",
        { oauth2_login_challenge: "challenge-1" },
        "/auth/login?login_challenge=challenge-1",
        "login_challenge=challenge-1",
      ],
    ])(
      "knows %s, which the address does not",
      async (_what, wasFor, on, again) => {
        await enterCode(wasFor);

        click("Continue as ada@example.com");
        expect(assign).toHaveBeenCalledExactlyOnceWith(on);

        click("Use another account");
        await waitFor(() =>
          expect(assign).toHaveBeenLastCalledWith(
            `/auth/login?here=1&${again}`,
          ),
        );
      },
    );
  });

  it("says so on the form when the account cannot be named", async () => {
    await enterPassword("dev@example.com", null);
    expect(await screen.findByText(RELOAD)).toBeInTheDocument();
    expect(screen.queryByText(DEVELOPERS)).not.toBeInTheDocument();
  });

  it("asks someone signed in for the password when an app wants it again", async () => {
    search = { login_challenge: "challenge-1" };
    session = OTHER;
    kratos(() => signInFlow([], true), refusal);
    render(<LoginPage />);
    expect(
      await screen.findByTestId("ory/form/node/input/password"),
    ).toBeInTheDocument();
    expect(screen.queryByText("Already signed in")).not.toBeInTheDocument();

    // Nothing asks for a sign-out but the click, and the app is kept after it.
    expect(endBrowserSession).not.toHaveBeenCalled();
    fireEvent.click(screen.getByText("Logout"));
    await waitFor(() =>
      expect(assign).toHaveBeenCalledExactlyOnceWith(
        "/auth/login?here=1&login_challenge=challenge-1",
      ),
    );
    expect(endBrowserSession).toHaveBeenCalledOnce();
  });
});

describe("a reset in a browser that is signed in", () => {
  const CODE_STEP = [
    node("default", "csrf_token", "hidden", "csrf-1"),
    node("code", "code", "text"),
    node("code", "method", "submit", "code"),
  ];
  const SIGN_OUT = "Sign out and reset password";

  beforeEach(() => {
    openAt("/auth/forgot-password?here=1");
    window.sessionStorage.clear();
    window.history.replaceState(null, "");
    // Kratos gives a reset only to a browser that nobody is signed in to, and
    // the other tab's sign-in ended the form that was drawn before.
    kratos(
      () =>
        session
          ? Response.json(
              { error: { id: "session_already_available", code: 400 } },
              { status: 400 },
            )
          : kratosFlow("recovery", "sent_email", CODE_STEP),
      () => ({ error: { id: "security_csrf_violation", code: 403 } }),
    );
  });

  it("names the account after the right code, and signs nobody out by itself", async () => {
    const page = render(<ForgotPasswordPage />);
    await screen.findByTestId("ory/form/node/input/code");
    session = OTHER;
    fireEvent.change(oryField("code"), { target: { value: "123456" } });
    await waitFor(() =>
      expect(assign).toHaveBeenCalledExactlyOnceWith(
        "/auth/forgot-password?here=1&flow=expired",
      ),
    );
    // The browser opens that address, and the hook keeps its mark.
    page.unmount();
    window.history.replaceState(
      { oryFlow: { kind: "recovery", id: "expired" } },
      "",
    );
    assign.mockReset();
    render(<ForgotPasswordPage />);

    expect(await heading()).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This browser is signed in as ada@example.com, so this password reset can't continue.",
    );
    expect(endBrowserSession).not.toHaveBeenCalled();
    expect(assign).not.toHaveBeenCalled();
    expect(navigate).not.toHaveBeenCalled();
  });

  it.each(PLACES)(
    "goes on to %s as that account on a click",
    async (_to, from, href) => {
      search = from;
      session = OTHER;
      render(<ForgotPasswordPage />);
      await heading();

      click("Continue as ada@example.com");

      expect(assign).toHaveBeenCalledExactlyOnceWith(href);
      expect(endBrowserSession).not.toHaveBeenCalled();
    },
  );

  it.each([
    ["", {}],
    ["&login_challenge=challenge-1", { login_challenge: "challenge-1" }],
    ["&next=%2Fbilling", { next: "/billing" }],
  ])("opens the same reset signed out (%s)", async (purpose, from) => {
    search = from;
    session = OTHER;
    render(<ForgotPasswordPage />);
    await heading();

    click(SIGN_OUT);

    await waitFor(() =>
      expect(assign).toHaveBeenCalledExactlyOnceWith(
        `/auth/forgot-password?here=1${purpose}`,
      ),
    );
    expect(endBrowserSession).toHaveBeenCalledOnce();
  });
});
