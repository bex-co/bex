import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { kratosFlow, kratosNode as node, oryField } from "@/test/kratos-flow";

// The sign-up page with its real form, flow hook and Ory client; Kratos, the
// router and the sign-out are the test's.
const navigate = vi.fn();
const endBrowserSession = vi.fn<() => Promise<void>>();
let search: { login_challenge?: string; next?: string };
let session: object | null;
let invalidate: () => Promise<void>;
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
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

import RegisterPage from "@/features/auth/pages/register-page";

const OTHER = { identity: { traits: { email: "ada@example.com" } } };
const CODE_STEP = [
  node("default", "csrf_token", "hidden", "csrf-1"),
  node("default", "traits.email", "hidden", "dev@example.com"),
  node("code", "code", "text"),
  node("code", "method", "submit", "code"),
];
const HREF = "https://dashboard.bex.co/auth/sign-up?here=1";
const assign = vi.fn();

beforeEach(() => {
  navigate.mockReset();
  assign.mockReset();
  endBrowserSession.mockReset().mockResolvedValue();
  search = {};
  session = null;
  const { origin, pathname, search: query } = new URL(HREF);
  vi.stubGlobal("location", {
    href: HREF,
    origin,
    pathname,
    search: query,
    hash: "",
    assign,
  });
  // Kratos v26.2.0 in a browser that another tab signed in: the form it gave is
  // still drawn, and it takes nothing from it.
  vi.stubGlobal("fetch", async (_url: string, init?: RequestInit) =>
    init?.method === "POST"
      ? Response.json(
          { error: { id: "session_already_available", code: 400 } },
          { status: 400 },
        )
      : Response.json({
          ...kratosFlow("registration", "sent_email", CODE_STEP),
          oauth2_login_challenge: search.login_challenge,
        }),
  );
});

const heading = () =>
  screen.findByRole("heading", { name: "Already signed in" });

/** The right code, entered once `account` is signed in from another tab. */
async function enterCode(account: object | null) {
  const page = render(<RegisterPage />);
  await screen.findByTestId("ory/form/node/input/code");
  invalidate = async () => {
    session = account;
    page.rerender(<RegisterPage />);
  };
  // The last digit submits.
  fireEvent.change(oryField("code"), { target: { value: "123456" } });
}

describe("a sign-up's code in a browser signed in meanwhile", () => {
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

  it.each([
    ["the dashboard", {}, "/"],
    ["the page it was for", { next: "/billing?tab=plan" }, "/billing?tab=plan"],
    ["no other site", { next: "https://evil.example/" }, "/"],
    [
      "the app that began it",
      { login_challenge: "challenge-1", next: "/billing" },
      "/auth/login?login_challenge=challenge-1",
    ],
  ])("goes on to %s as that account on a click", async (_to, from, href) => {
    search = from;
    await enterCode(OTHER);
    await heading();

    fireEvent.click(
      screen.getByRole("button", { name: "Continue as ada@example.com" }),
    );

    expect(assign).toHaveBeenCalledExactlyOnceWith(href);
    expect(endBrowserSession).not.toHaveBeenCalled();
  });

  it("starts the same sign-up again, signed out, for another account", async () => {
    await enterCode(OTHER);
    await heading();

    fireEvent.click(
      screen.getByRole("button", { name: "Use another account" }),
    );

    await waitFor(() =>
      expect(assign).toHaveBeenCalledExactlyOnceWith("/auth/sign-up?here=1"),
    );
    expect(endBrowserSession).toHaveBeenCalledOnce();
  });

  it("says so on the form when the account cannot be named", async () => {
    await enterCode(null);
    expect(
      await screen.findByText(
        "This browser is already signed in. Please reload the page.",
      ),
    ).toBeInTheDocument();
  });
});

// Hydra's challenge in the address: Kratos gives a form here to someone signed
// in, one that no sign-up can go through.
it("names the account when an app's sign-up is loaded again", async () => {
  search = { login_challenge: "challenge-1" };
  session = OTHER;
  render(<RegisterPage />);
  expect(await heading()).toBeInTheDocument();
});
