import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { kratosFlow, oryField, signInNodes } from "@/test/kratos-flow";
import { css } from "@/test/theme-tokens";

// w28-routine/016: on the sign-in page one control is ringed at a time, the one
// that has the keyboard, and around the whole of its box. The real page, form
// and Ory client; only Kratos's answer is the test's. jsdom loads no
// stylesheet, so this asks which elements style.css's own rule selects.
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

import LoginPage from "@/features/auth/pages/login-page";

/** The rule that rings a field: its selector list and its declarations. */
function ringRule() {
  const rules = [
    ...css
      .replace(/\/\*[\s\S]*?\*\//g, "")
      .matchAll(/([^{}]+)\{([^{}]*box-shadow:[^;]*var\(--ring\)[^{}]*)\}/g),
  ];
  expect(rules).toHaveLength(1);
  return { selector: rules[0][1].trim(), body: rules[0][2] };
}

const ringed = () => [...document.querySelectorAll(ringRule().selector)];

/** The box a person sees as the password field: the input and the eye. */
const passwordBox = () => oryField("password").parentElement!;

beforeEach(async () => {
  vi.stubGlobal("fetch", async () =>
    Response.json(kratosFlow("login", "choose_method", signInNodes())),
  );
  render(<LoginPage />);
  await screen.findByTestId("ory/form/node/input/identifier");
  await waitFor(() => expect(oryField("identifier")).toHaveFocus());
});

describe("the focus ring of the sign-in page's fields (w28-routine/016)", () => {
  it("is around the field for the email", () => {
    expect(ringed()).toEqual([oryField("identifier")]);
  });

  it("is around the whole password field, the eye included, with its border", async () => {
    await userEvent.click(oryField("password"));
    expect(ringed()).toEqual([passwordBox()]);
    expect(passwordBox()).toContainElement(
      screen.getByRole("button", { name: "Show password" }),
    );
    expect(ringRule().body).toContain(
      "border-color: var(--input-border-focus)",
    );
  });

  it("leaves the password field when the keyboard goes on to the eye", async () => {
    await userEvent.click(oryField("password"));
    await userEvent.tab();
    expect(screen.getByRole("button", { name: "Show password" })).toHaveFocus();
    expect(ringed()).toEqual([]);
    // Ory's class turns the border green for whatever in the box has the focus.
    expect(passwordBox()).not.toHaveClass(
      "focus-within:border-input-border-focus",
    );
  });

  it("leaves the email when the keyboard goes back to Recover Account", async () => {
    await userEvent.tab({ shift: true });
    expect(screen.getByRole("link", { name: "Recover Account" })).toHaveFocus();
    expect(ringed()).toEqual([]);
  });
});
