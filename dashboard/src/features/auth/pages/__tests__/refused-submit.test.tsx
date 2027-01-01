import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  blurDisabledFields,
  kratosFlow,
  kratosNode,
  oryField,
  signInNodes,
} from "@/test/kratos-flow";

// w28-routine/010: after a refused submit the keyboard is in the field to
// correct, and a screen reader hears the message. The real pages, forms and Ory
// client; only Kratos's answers are the test's.
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  useLoaderData: () => [],
  useNavigate: () => vi.fn(),
  useRouter: () => ({}),
  useRouteContext: () => ({ session: null }),
  useSearch: () => ({}),
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));
vi.mock("@/features/invites/use-signed-out-invite", () => ({
  useSignedOutInviteName: () => null,
}));

import ForgotPasswordPage from "@/features/auth/pages/forgot-password-page";
import LoginPage from "@/features/auth/pages/login-page";
import RegisterPage from "@/features/auth/pages/register-page";
import VerificationPage from "@/features/auth/pages/verification-page";

const EMAIL = "dev@example.com";
const CSRF = kratosNode("default", "csrf_token", "hidden", "csrf-1");
const error = (id: number, text: string) => ({ id, type: "error", text });
const GITHUB = {
  ...kratosNode("oidc", "provider", "submit", "github"),
  meta: {
    label: {
      id: 1010002,
      type: "info",
      text: "Sign in with GitHub",
      context: { provider: "GitHub" },
    },
  },
};

/** Kratos gives `form` to the page and `refusal` to every submit. */
function kratos(form: unknown, refusal: unknown) {
  vi.stubGlobal("fetch", async (_url: string, init?: RequestInit) => {
    if (init?.method !== "POST") return Response.json(form);
    // No answer comes before the form is drawn as submitted. After a fixed
    // wait one did on a busy machine, and the focus stayed on the button.
    await vi.waitUntil(() => document.querySelector("form[aria-busy]"));
    return Response.json(refusal, { status: 400 });
  });
}

/** The page once its form takes input, with the focus Ory gives it. */
async function open(page: ReactNode, first: string) {
  render(page);
  await screen.findByTestId(`ory/form/node/input/${first}`);
  await waitFor(() => expect(oryField(first)).toHaveFocus());
}

/** The refused field has the focus, and says why under that name. */
async function expectRefused(name: string, words: RegExp) {
  await waitFor(() =>
    expect(oryField(name)).toHaveAttribute("aria-invalid", "true"),
  );
  const alert = screen.getByRole("alert");
  expect(alert).toHaveTextContent(words);
  expect(oryField(name)).toHaveAccessibleDescription(alert.textContent!);
  await waitFor(() => expect(oryField(name)).toHaveFocus());
  return alert;
}

beforeEach(() => {
  sessionStorage.clear();
  blurDisabledFields();
});

describe("a refused sign-in", () => {
  const signIn = (nodes: unknown[], id: number) =>
    kratos(
      kratosFlow("login", "choose_method", nodes),
      kratosFlow("login", "choose_method", nodes, [error(id, "Refused")]),
    );
  const submitButton = () => screen.getByTestId("ory/form/node/button/method");

  it.each<[string, () => Promise<unknown>]>([
    ["Enter", () => userEvent.keyboard("{Enter}")],
    ["a click", () => userEvent.click(submitButton())],
  ])(
    "by %s leaves the password to type, each time announced",
    async (_, submit) => {
      signIn(signInNodes(EMAIL), 4000006);
      await open(<LoginPage />, "identifier");
      await userEvent.type(oryField("password"), "wrong");
      await submit();
      const first = await expectRefused("password", /credentials are invalid/);

      await userEvent.keyboard("again");
      expect(oryField("password")).toHaveValue("again");
      await submit();
      // The same words are read again only when they arrive as a new alert.
      await waitFor(() => expect(first).not.toBeInTheDocument());
      await expectRefused("password", /credentials are invalid/);
    },
  );

  it("leaves the focus where the person moved it meanwhile", async () => {
    signIn(signInNodes(EMAIL), 4000006);
    await open(<LoginPage />, "identifier");
    await userEvent.type(oryField("password"), "wrong{Enter}");
    const toggle = screen.getByRole("button", { name: "Show password" });
    toggle.focus();
    await screen.findByRole("alert");
    expect(toggle).toHaveFocus();
  });

  it("does not call the password wrong when Kratos did not look at it", async () => {
    signIn(signInNodes(EMAIL), 4010001);
    await open(<LoginPage />, "identifier");
    await userEvent.type(oryField("password"), "right{Enter}");
    await screen.findByRole("alert");
    // The submit emptied it, so it is still the field to type in.
    await waitFor(() => expect(oryField("password")).toHaveFocus());
    expect(oryField("password")).not.toHaveAttribute("aria-invalid");
  });

  it("through a provider returns to its button, not to the email form", async () => {
    signIn([...signInNodes(EMAIL), GITHUB], 4010001);
    await open(<LoginPage />, "identifier");
    const github = screen.getByRole("button", { name: /GitHub/ });
    await userEvent.click(github);
    await screen.findByRole("alert");
    await waitFor(() => expect(github).toHaveFocus());
  });
});

it("a refused sign-up email is the field to correct", async () => {
  const nodes = (messages: unknown[]) => [
    CSRF,
    kratosNode("default", "traits.email", "email", EMAIL, messages),
    kratosNode("profile", "method", "submit", "profile"),
  ];
  kratos(
    kratosFlow("registration", "choose_method", nodes([])),
    kratosFlow(
      "registration",
      "choose_method",
      nodes([error(4000040, "Enter a valid email address")]),
    ),
  );
  await open(<RegisterPage />, "traits.email");
  await userEvent.keyboard("{Enter}");
  const first = await expectRefused("traits.email", /valid email address/);

  await userEvent.keyboard("{Enter}");
  await waitFor(() => expect(first).not.toBeInTheDocument());
  await expectRefused("traits.email", /valid email address/);
});

it.each([
  ["sign-up", "registration", 4040003, <RegisterPage />],
  ["forgot password", "recovery", 4060006, <ForgotPasswordPage />],
  ["verification", "verification", 4070006, <VerificationPage />],
])("a wrong %s code is typed again", async (_, kind, id, page) => {
  const nodes = [
    CSRF,
    kratosNode("code", "code", "text"),
    kratosNode("code", "method", "submit", "code"),
  ];
  kratos(
    kratosFlow(kind, "sent_email", nodes),
    kratosFlow(kind, "sent_email", nodes, [error(id, "Wrong code")]),
  );
  await open(page, "code");
  await userEvent.keyboard("000000"); // the last digit submits
  const first = await expectRefused("code", /code is invalid/);

  await userEvent.keyboard("000001");
  await waitFor(() => expect(first).not.toBeInTheDocument());
  await expectRefused("code", /code is invalid/);
});
