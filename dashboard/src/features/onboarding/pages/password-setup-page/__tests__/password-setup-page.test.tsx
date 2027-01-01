import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import type { Session } from "@ory/client-fetch";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RouterContext } from "@/common/types/router-context";
import { blurDisabledFields } from "@/test/kratos-flow";
import { rememberOAuthContinue } from "../../../lib/password-setup";
import PasswordSetupPage from "..";

const calls = vi.hoisted(() => ({
  setPassword: vi.fn(),
  confirmEmailAgain: vi.fn(),
}));
vi.mock("../../../lib/set-password", () => calls);

const EMAIL = "dev@example.com";
const assign = vi.fn();

function router(
  next: string | undefined,
  signedInAt: number,
  sessionId = "ses-1",
) {
  const session = {
    id: sessionId,
    authenticated_at: new Date(signedInAt).toISOString(),
    authentication_methods: [{ method: "code", aal: "aal1" }],
    identity: { id: "id-1", traits: { email: EMAIL } },
  } as unknown as Session;
  const rootRoute = createRootRouteWithContext<RouterContext>()();
  const step = createRoute({
    getParentRoute: () => rootRoute,
    path: "/setup/password",
    validateSearch: (search: Record<string, unknown>) => ({
      next: typeof search.next === "string" ? search.next : undefined,
    }),
    component: PasswordSetupPage,
  });
  const logout = createRoute({
    getParentRoute: () => rootRoute,
    path: "/auth/logout",
  });
  return createRouter({
    routeTree: rootRoute.addChildren([step, logout]),
    history: createMemoryHistory({
      initialEntries: [
        `/setup/password${next ? `?next=${encodeURIComponent(next)}` : ""}`,
      ],
    }),
    context: { client: {} as never, session },
  });
}
const renderStep = (
  next?: string,
  signedInAt = Date.now(),
  sessionId?: string,
) => render(<RouterProvider router={router(next, signedInAt, sessionId)} />);

beforeEach(() => {
  vi.resetAllMocks();
  sessionStorage.clear();
  window.history.replaceState(null, "");
  vi.stubGlobal("location", { ...window.location, assign });
});
afterEach(() => vi.unstubAllGlobals());

describe("the password step (ADR075 D8)", () => {
  it("names the confirmed email, saves the password and goes on", async () => {
    calls.setPassword.mockResolvedValue({ status: "done" });
    renderStep("/services");
    expect(await screen.findByText(new RegExp(EMAIL))).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Password"), "pw-123456");
    await userEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(calls.setPassword).toHaveBeenCalledWith(EMAIL, "pw-123456");
    expect(assign).toHaveBeenCalledWith("/setup/payment?next=%2Fservices");
  });

  // w42-routine/106: Chrome on Android comes back with the page's history
  // state and without its sessionStorage.
  it.each([
    ["goes on to the app", "ses-1", "https://oauth.bex.co/oauth2/auth?v=1"],
    ["leaves the app to the account that asked", "ses-2", "/setup/payment"],
  ])(
    "%s when the browser was ended on this page",
    async (_what, sessionId, goesTo) => {
      calls.setPassword.mockResolvedValue({ status: "done" });
      rememberOAuthContinue("https://oauth.bex.co/oauth2/auth?v=1", "ses-1");
      const ended = renderStep();
      await screen.findByLabelText("Password");
      ended.unmount();
      sessionStorage.clear();

      renderStep(undefined, Date.now(), sessionId);
      await userEvent.type(await screen.findByLabelText("Password"), "pw-1234");
      await userEvent.click(screen.getByRole("button", { name: "Continue" }));
      expect(assign).toHaveBeenCalledWith(goesTo);
    },
  );

  it("leaves the app's address to the tab when the person goes to sign out", async () => {
    rememberOAuthContinue("https://oauth.bex.co/oauth2/auth?v=1", "ses-1");
    renderStep();
    const signOut = await screen.findByRole("link", { name: "Sign out" });
    await vi.waitFor(() =>
      expect(JSON.stringify(window.history.state)).toContain("oauth2/auth"),
    );
    await userEvent.click(signOut);
    expect(JSON.stringify(window.history.state)).not.toContain("oauth2/auth");
    expect(sessionStorage.getItem("bex.auth.oauth-continue")).not.toBeNull();
  });

  it("says why Kratos refused the password and stays", async () => {
    calls.setPassword.mockResolvedValue({
      status: "refused",
      message: {
        id: 4000032,
        type: "error",
        text: "too short",
        context: { min_length: 8, actual_length: 2 },
      },
    });
    renderStep();
    await userEvent.type(await screen.findByLabelText("Password"), "pw");
    await userEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "at least 8 characters",
    );
    expect(screen.getByLabelText("Password")).toBeInvalid();
    expect(assign).not.toHaveBeenCalled();
  });

  // w28-routine/010
  it.each<[string, () => Promise<unknown>]>([
    ["Enter", () => userEvent.keyboard("{Enter}")],
    [
      "a click",
      () => userEvent.click(screen.getByRole("button", { name: "Continue" })),
    ],
  ])(
    "takes the next password in place of the one refused by %s",
    async (_, submit) => {
      blurDisabledFields();
      calls.setPassword.mockImplementation(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20));
        return { status: "refused", message: null };
      });
      renderStep();
      const field = await screen.findByLabelText("Password");
      await userEvent.type(field, "refused");
      await submit();
      const alert = await screen.findByRole("alert");
      expect(field).toHaveAccessibleDescription(alert.textContent!);
      // The focus moves in an effect, which can run after the alert is there.
      await waitFor(() => expect(field).toHaveFocus());
      await userEvent.keyboard("another");
      expect(field).toHaveValue("another");
    },
  );

  it("says so when the save failed for no reason Kratos gave", async () => {
    calls.setPassword.mockResolvedValue({ status: "refused", message: null });
    renderStep();
    await userEvent.type(await screen.findByLabelText("Password"), "pw-1");
    await userEvent.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Try again");
  });

  it("offers a new emailed code when Kratos says the session is too old", async () => {
    calls.setPassword.mockResolvedValue({ status: "expired" });
    renderStep();
    await userEvent.type(await screen.findByLabelText("Password"), "pw-1");
    await userEvent.click(screen.getByRole("button", { name: "Continue" }));
    await userEvent.click(
      await screen.findByRole("button", { name: "Email me a code" }),
    );
    expect(calls.confirmEmailAgain).toHaveBeenCalledWith(EMAIL);
    expect(assign).toHaveBeenCalledWith("/auth/forgot-password");
  });

  it("starts with that offer on a visit an hour later", async () => {
    renderStep(undefined, Date.now() - 2 * 60 * 60_000);
    expect(
      await screen.findByRole("button", { name: "Email me a code" }),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText("Password")).not.toBeInTheDocument();
  });

  it("keeps the person here when signing out for that code failed", async () => {
    calls.confirmEmailAgain.mockRejectedValue(new Error("offline"));
    renderStep(undefined, Date.now() - 2 * 60 * 60_000);
    await userEvent.click(
      await screen.findByRole("button", { name: "Email me a code" }),
    );
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(assign).not.toHaveBeenCalled();
  });

  // The server's HTML is a plain form until the page is hydrated: a browser
  // that submitted it would put a named field in the URL.
  it("cannot send the password as a plain form before the page is ready", async () => {
    const served = router(undefined, Date.now());
    await served.load();
    const page = document.createElement("div");
    page.innerHTML = renderToString(<RouterProvider router={served} />);
    const form = page.querySelector("form")!;
    expect(form.querySelector("[name]")).toBeNull();
    expect(form.querySelector('button[type="submit"]')).toBeDisabled();
  });
});
