import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import type { LoginFlow } from "@ory/client-fetch";
import { Login } from "@ory/elements-react/theme";
import { KRATOS_PUBLIC_URL, oryConfig } from "@/common/lib/ory/config";
import {
  kratosFlow,
  kratosNode as node,
  signInNodes,
} from "@/test/kratos-flow";

const endBrowserSession = vi.fn<() => Promise<void>>();
vi.mock("@/common/lib/ory/logout", () => ({
  endBrowserSession: () => endBrowserSession(),
}));

import { oryLoginFormOverrides } from "@/common/lib/ory/login-form-overrides";

// Ory's real form as the sign-in page draws it; Kratos and the sign-out are the
// test's.
const ORIGIN = "https://dashboard.bex.co";
const assign = vi.fn();
/** Where Ory gets the address for its "Logout". */
let logoutAddress: () => Promise<Response>;

const PASSWORD_AGAIN = { refresh: true, requested_aal: "aal1" };
const SECOND_FACTOR = { requested_aal: "aal2" };
const csrf = node("default", "csrf_token", "hidden", "csrf-1");
const totp = [
  node("totp", "totp_code", "text"),
  node("totp", "method", "submit", "totp"),
];
const recoveryCode = [
  node("lookup_secret", "lookup_secret", "text"),
  node("lookup_secret", "method", "submit", "lookup_secret"),
];

async function draw(asks: object, nodes: unknown[] = signInNodes()) {
  const flow = {
    ...kratosFlow("login", "choose_method", nodes),
    ...asks,
  } as unknown as LoginFlow;
  const root = createRootRoute({
    component: () => (
      <Login
        flow={flow}
        config={oryConfig}
        components={oryLoginFormOverrides}
      />
    ),
  });
  const router = createRouter({
    routeTree: root,
    history: createMemoryHistory(),
  });
  render(<RouterProvider router={router} />);
  await screen.findByRole("heading");
}

const reset = () => screen.queryByRole("link", { name: "Forgot Password?" });
const logout = () => screen.getByText("Logout");

beforeEach(() => {
  assign.mockReset();
  endBrowserSession.mockReset().mockResolvedValue();
  vi.stubGlobal("location", {
    href: `${ORIGIN}/auth/login`,
    origin: ORIGIN,
    pathname: "/auth/login",
    search: "",
    hash: "",
    assign,
  });
  logoutAddress = () =>
    Promise.resolve(
      Response.json({
        logout_url: `${KRATOS_PUBLIC_URL}/self-service/logout?token=t`,
      }),
    );
  vi.stubGlobal("fetch", () => logoutAddress());
});

// What Kratos says that the form is for, and how the pages' addresses say it.
const PURPOSES: [string, object, string][] = [
  ["nothing else", { return_to: `${ORIGIN}/` }, ""],
  [
    "an app",
    { oauth2_login_challenge: "challenge-1", return_to: `${ORIGIN}/` },
    "?login_challenge=challenge-1",
  ],
  [
    "a page",
    { return_to: `${ORIGIN}/billing?tab=plan` },
    "?next=%2Fbilling%3Ftab%3Dplan",
  ],
  [
    "a Save in Account Settings",
    { return_to: `${KRATOS_PUBLIC_URL}/self-service/settings?flow=settings-1` },
    "?next=%2Fsettings",
  ],
  ["no other site", { return_to: "https://evil.example/billing" }, ""],
];

describe("the password again", () => {
  it.each(PURPOSES)(
    "offers a reset that is for %s too",
    async (_what, wasFor, search) => {
      await draw({ ...PASSWORD_AGAIN, ...wasFor });
      expect(reset()).toHaveAttribute("href", `/auth/forgot-password${search}`);
    },
  );

  it.each(PURPOSES)(
    "signs out and starts again for %s",
    async (_what, wasFor, search) => {
      await draw({ ...PASSWORD_AGAIN, ...wasFor });
      fireEvent.click(logout());
      await waitFor(() =>
        expect(assign).toHaveBeenCalledExactlyOnceWith(`/auth/login${search}`),
      );
      expect(endBrowserSession).toHaveBeenCalledOnce();
    },
  );

  // Ory's link leads to the page itself until then, signed in as before.
  it("signs out before Kratos has given its logout address", async () => {
    logoutAddress = () => new Promise(() => {});
    await draw(PASSWORD_AGAIN);
    fireEvent.click(logout());
    await waitFor(() => expect(assign).toHaveBeenCalledOnce());
    expect(endBrowserSession).toHaveBeenCalledOnce();
  });

  it("stays on the form when the sign-out fails", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    endBrowserSession.mockRejectedValueOnce(new Error("503"));
    await draw(PASSWORD_AGAIN);
    fireEvent.click(logout());
    await waitFor(() => expect(console.error).toHaveBeenCalled());
    expect(assign).not.toHaveBeenCalled();

    fireEvent.click(logout());
    await waitFor(() => expect(assign).toHaveBeenCalledOnce());
  });

  it("leaves a click for another tab to the browser", async () => {
    await draw(PASSWORD_AGAIN);
    fireEvent.click(logout(), { metaKey: true });
    expect(endBrowserSession).not.toHaveBeenCalled();
  });
});

describe("the second factor", () => {
  it.each([
    ["alone", SECOND_FACTOR],
    ["after the password again", { ...SECOND_FACTOR, refresh: true }],
  ])("%s offers no reset, and its Logout keeps the app", async (_, asks) => {
    await draw({ ...asks, oauth2_login_challenge: "challenge-1" }, [
      csrf,
      ...totp,
    ]);
    expect(reset()).not.toBeInTheDocument();
    fireEvent.click(logout());
    await waitFor(() =>
      expect(assign).toHaveBeenCalledExactlyOnceWith(
        "/auth/login?login_challenge=challenge-1",
      ),
    );
  });

  it("goes back to its other methods without a sign-out", async () => {
    await draw({ ...SECOND_FACTOR, active: "totp" }, [
      csrf,
      ...totp,
      ...recoveryCode,
    ]);
    fireEvent.click(
      screen.getByRole("button", { name: "Choose another method" }),
    );
    expect(logout()).toBeInTheDocument();
    expect(endBrowserSession).not.toHaveBeenCalled();
  });
});

it("someone signed out keeps Ory's own way to a reset, and no Logout", async () => {
  await draw({ refresh: false, requested_aal: "aal1" });
  expect(
    screen.getByRole("link", { name: "Recover Account" }),
  ).toBeInTheDocument();
  expect(reset()).not.toBeInTheDocument();
  expect(screen.queryByText("Logout")).not.toBeInTheDocument();
});
