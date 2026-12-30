import { useEffect, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { RecoveryFlow } from "@ory/client-fetch";
import { KRATOS_PUBLIC_URL } from "@/common/lib/ory/config";
import { SUBMIT_THROTTLED_MESSAGE_ID } from "@/common/lib/ory/submit-throttle";

// The page renders Ory's real recovery form; only the flow it starts from and
// Kratos's answers to its submits are the test's. The flow arrives after the
// first render, as from the real hook, so the server never draws it.
const kratos = vi.hoisted(() => ({
  flow: null as unknown,
  asked: vi.fn(),
  search: {} as { login_challenge?: string; next?: string },
}));
vi.mock("@/common/hooks/use-ory-flow", () => ({
  useOryFlow: (...ask: unknown[]) => {
    kratos.asked(...ask);
    const [flow, setFlow] = useState<RecoveryFlow | null>(null);
    useEffect(() => setFlow(kratos.flow as RecoveryFlow), []);
    return flow;
  },
}));
vi.mock("@tanstack/react-router", async (orig) => ({
  ...(await orig<typeof import("@tanstack/react-router")>()),
  useSearch: () => kratos.search,
}));

import ForgotPasswordPage from "@/features/auth/pages/forgot-password-page";

const EMAIL = "dev@example.com";

function node(
  name: string,
  type: string,
  value?: string,
  label?: { id: number; text: string },
) {
  return {
    type: "input",
    group: name === "csrf_token" ? "default" : "code",
    attributes: { name, type, value, node_type: "input", disabled: false },
    messages: [],
    meta: label ? { label: { ...label, type: "info" } } : {},
  };
}

type Message = { id: number; type: string; text: string };

function recoveryFlow(
  state: string,
  nodes: ReturnType<typeof node>[],
  messages: Message[],
) {
  return {
    id: "recovery-1",
    type: "browser",
    state,
    active: "code",
    expires_at: "2030-01-01T00:00:00Z",
    issued_at: "2026-12-26T00:00:00Z",
    request_url: `${KRATOS_PUBLIC_URL}/self-service/recovery/browser`,
    ui: {
      action: `${KRATOS_PUBLIC_URL}/self-service/recovery?flow=recovery-1`,
      method: "POST",
      nodes,
      messages,
    },
  };
}

/** The recovery flow as it starts: Kratos v26.2.0 asks for the address. */
function emailStep() {
  return recoveryFlow(
    "choose_method",
    [
      node("email", "email", undefined, { id: 1070007, text: "Email" }),
      node("method", "submit", "code", { id: 1070009, text: "Continue" }),
      node("csrf_token", "hidden", "csrf-1"),
    ],
    [],
  );
}

/** The recovery flow once Kratos v26.2.0 has emailed the code. */
function codeStep(...messages: Message[]) {
  return recoveryFlow(
    "sent_email",
    [
      node("code", "text", undefined, { id: 1070010, text: "Recovery code" }),
      node("method", "submit", "code", { id: 1070009, text: "Continue" }),
      node("email", "submit", EMAIL, { id: 1070008, text: "Resend code" }),
      node("csrf_token", "hidden", "csrf-1"),
    ],
    messages,
  );
}

const WRONG_CODE = {
  id: 4060006,
  type: "error",
  text: "The recovery code is invalid or has already been used. Please try again.",
};

/** The recovery email's text (kratos-email-templates.values.yaml). */
const RECOVERY_EMAIL = `Enter this code on the account recovery page to continue:

Recovery code: 513889
It expires in 60 minutes.

If you didn't request account recovery, you can safely ignore this email —
your password was not changed.`;

const submits: Record<string, unknown>[] = [];

beforeEach(() => {
  submits.length = 0;
  kratos.flow = codeStep();
  kratos.search = {};
  vi.spyOn(globalThis, "fetch").mockImplementation(async (_url, init) => {
    submits.push(JSON.parse(String(init?.body)));
    return new Response(JSON.stringify(codeStep(WRONG_CODE)), {
      status: 400,
      headers: { "content-type": "application/json" },
    });
  });
});

afterEach(() => {
  vi.restoreAllMocks();
});

async function codeField() {
  const field = await screen.findByLabelText("Recovery code");
  await waitFor(() => expect(field).toBeEnabled());
  return field;
}

describe("the forgot-password page's email step (w28-routine/007)", () => {
  it("tells the browser its field takes an email address", async () => {
    kratos.flow = emailStep();
    render(<ForgotPasswordPage />);
    const field = await screen.findByLabelText("Email");
    expect(field).toHaveAttribute("autocomplete", "email");
    // Ory focuses the first field through the ref it hands the input.
    await waitFor(() => expect(field).toHaveFocus());
  });
});

describe("the forgot-password page's code step (w28-routine/001)", () => {
  it("submits the code at its sixth digit, and shows a wrong one's error once", async () => {
    render(<ForgotPasswordPage />);
    const field = await codeField();
    fireEvent.change(field, { target: { value: "51388" } });
    fireEvent.change(field, { target: { value: "513889" } });

    expect(await screen.findAllByText(WRONG_CODE.text)).toHaveLength(1);
    // One submit, through Continue: "Resend code" would send the address.
    expect(submits).toEqual([
      expect.objectContaining({ method: "code", code: "513889", email: "" }),
    ]);

    // The field takes another code, which submits itself too.
    const again = await codeField();
    expect(again).toHaveAttribute("autocomplete", "one-time-code");
    fireEvent.change(again, { target: { value: "204816" } });
    await waitFor(() => expect(submits).toHaveLength(2));
    expect(submits[1]).toMatchObject({ method: "code", code: "204816" });
  });

  it("takes the code out of the whole email, pasted anywhere on the page", async () => {
    render(<ForgotPasswordPage />);
    await codeField();

    fireEvent.paste(document.body, {
      clipboardData: { getData: () => RECOVERY_EMAIL },
    });

    await waitFor(() => expect(submits).toHaveLength(1));
    expect(submits[0]).toMatchObject({ method: "code", code: "513889" });
  });
});

describe("the forgot-password page (w7/m1091)", () => {
  it("shows the edge's refusal of a recovery submit in Render's words", async () => {
    kratos.flow = codeStep({
      id: SUBMIT_THROTTLED_MESSAGE_ID,
      type: "error",
      text: "Too many attempts. Please try again in a few minutes.",
    });
    render(<ForgotPasswordPage />);
    expect(
      await screen.findByTestId(`ory/message/${SUBMIT_THROTTLED_MESSAGE_ID}`),
    ).toHaveTextContent(
      "Too many attempts. Please try again in a few minutes.",
    );
  });
});

describe("the forgot-password page from a sign-in (w42-routine/114, 116)", () => {
  const app = { login_challenge: "a&b" };
  const page = { next: "/billing?tab=plan" };
  const toApp = "/auth/login?login_challenge=a%26b";
  it.each([
    ["to the app's", app, toApp],
    ["to the page it was for", page, page.next],
    ["to the app's where both are named", { ...app, ...page }, toApp],
    ["nowhere of its own without either", {}, undefined],
  ])("goes on %s", (_where, search, returnTo) => {
    kratos.search = search;
    render(<ForgotPasswordPage />);
    expect(kratos.asked).toHaveBeenLastCalledWith("recovery", undefined, {
      returnTo,
    });
  });
});
