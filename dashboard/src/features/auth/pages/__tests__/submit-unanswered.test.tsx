import type { ReactNode } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  kratosFlow,
  kratosNode as node,
  oryField as field,
  signInNodes,
} from "@/test/kratos-flow";
import { withholdAnswers } from "@/test/withhold-answers";

// An app's sign-in and sign-up, with the real pages, forms and Ory client; only
// Kratos's answers are the test's.
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  useLoaderData: () => [],
  useNavigate: () => vi.fn(),
  useRouteContext: () => ({ session: null }),
  useRouter: () => ({}),
  useSearch: () => ({ login_challenge: "challenge-1" }),
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));
vi.mock("@/features/invites/use-signed-out-invite", () => ({
  useSignedOutInviteName: () => null,
}));

import LoginPage from "@/features/auth/pages/login-page";
import RegisterPage from "@/features/auth/pages/register-page";

const flow = (...args: Parameters<typeof kratosFlow>) => ({
  ...kratosFlow(...args),
  oauth2_login_challenge: "challenge-1",
});

const CODE_STEP = [
  node("default", "csrf_token", "hidden", "csrf-1"),
  node("default", "traits.email", "hidden", "dev@example.com"),
  node("code", "code", "text"),
  node("code", "method", "submit", "code"),
  node("code", "resend", "submit", "code"),
  node("profile", "screen", "submit", "credential-selection"),
];

const submitted = vi.fn<(body: Record<string, unknown>) => void>();

/** Kratos gives `form` to the page and `refusal` to every submit. */
function kratos(form: unknown, refusal: unknown) {
  vi.stubGlobal("fetch", async (_url: string, init?: RequestInit) => {
    if (init?.method !== "POST") return Response.json(form);
    submitted(JSON.parse(init.body as string) as Record<string, unknown>);
    return Response.json(refusal, { status: 400 });
  });
}

const type = (name: string, value: string) =>
  fireEvent.change(field(name), { target: { value } });
const submit = () =>
  fireEvent.click(screen.getByTestId("ory/form/node/button/method"));

const NO_ANSWER = "No answer came back. Please try again in a moment.";

beforeEach(() => submitted.mockReset());

it("the login form says that no answer came, and takes the next submit", async () => {
  kratos(
    flow("login", "choose_method", signInNodes()),
    flow("login", "choose_method", signInNodes(), [
      { id: 4000006, type: "error", text: "Kratos's own answer" },
    ]),
  );
  render(<LoginPage />);
  await screen.findByTestId("ory/form/node/input/password");
  const answers = globalThis.fetch;

  withholdAnswers("/self-service/login?flow=");
  type("identifier", "dev@example.com");
  type("password", "hunter2");
  submit();

  expect(await screen.findByText(NO_ANSWER)).toBeInTheDocument();
  expect(field("identifier")).toHaveValue("dev@example.com");
  expect(field("password")).toHaveValue("");

  vi.stubGlobal("fetch", answers);
  type("password", "hunter2");
  submit();

  expect(await screen.findByTestId("ory/message/4000006")).toBeInTheDocument();
  expect(screen.queryByText(NO_ANSWER)).not.toBeInTheDocument();
  expect(submitted).toHaveBeenCalledTimes(2);
});

it("the sign-up form says that no answer came, then that the account exists", async () => {
  kratos(
    flow("registration", "sent_email", CODE_STEP),
    // Kratos v26.2.0 to a code it took before.
    flow("registration", "passed_challenge", CODE_STEP, [
      {
        id: 4010003,
        type: "error",
        text: "Could not find a strategy to sign you up with. Did you fill out the form correctly?",
      },
    ]),
  );
  render(<RegisterPage />);
  await screen.findByTestId("ory/form/node/input/code");
  const answers = globalThis.fetch;

  withholdAnswers("/self-service/registration?flow=");
  type("code", "123456"); // the last digit submits

  expect(await screen.findByText(NO_ANSWER)).toBeInTheDocument();
  expect(field("code")).toHaveValue("");

  vi.stubGlobal("fetch", answers);
  type("code", "123456");
  submit();

  expect(
    await screen.findByText(/An account with the same identifier/),
  ).toBeInTheDocument();
  expect(
    screen.getByRole("link", { name: "Reset or set a password" }),
  ).toHaveAttribute("href", "/auth/forgot-password");
  expect(submitted.mock.calls.map(([body]) => body.code)).toEqual([
    "123456",
    "123456",
  ]);
});

// Kratos v26.2.0 once Hydra no longer takes the app's request: an error in place
// of the form, which Ory Elements shows nothing for.
it("the sign-up form goes to the page that says the app's request is over, after a wrong code", async () => {
  const assign = vi.fn();
  const { origin, href } = window.location;
  vi.stubGlobal("location", { origin, href, assign });
  kratos(flow("registration", "sent_email", CODE_STEP), {
    error: {
      code: 400,
      reason: "Unable to get OAuth 2.0 Login Challenge.",
      details: { status_code: 401 },
    },
  });
  render(<RegisterPage />);
  await screen.findByTestId("ory/form/node/input/code");

  type("code", "123456");

  await waitFor(() =>
    expect(assign).toHaveBeenCalledExactlyOnceWith(
      "/auth/login?login_challenge=challenge-1",
    ),
  );
});
