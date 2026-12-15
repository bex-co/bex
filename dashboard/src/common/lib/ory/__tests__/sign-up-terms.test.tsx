import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, within } from "@testing-library/react";
import type { LoginFlow, RegistrationFlow } from "@ory/client-fetch";
import { Login, Registration } from "@ory/elements-react/theme";
import i18n, { switchLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { KRATOS_PUBLIC_URL, useOryConfig } from "@/common/lib/ory/config";
import { oryAuthFormOverrides } from "@/common/lib/ory/auth-form-overrides";
import { oryRegistrationFormOverrides } from "@/common/lib/ory/registration-form-overrides";

/**
 * w7/109: Render's sign-up form reads "By signing up you agree to our terms of
 * service and privacy policy." directly above its submit button, each phrase a
 * link opening in a new tab. bex's sign-up card (Ory's `<Registration>` under
 * the sign-up page's overrides) carries the same line above "Sign up" on both
 * of Kratos's steps, and the sign-in card does not.
 */

function node(
  group: string,
  name: string,
  type: string,
  label?: { id: number; text: string },
  value = "",
) {
  return {
    type: "input",
    group,
    attributes: { name, type, value, node_type: "input", disabled: false },
    messages: [],
    meta: label ? { label: { ...label, type: "info" } } : {},
  };
}

const CSRF = node("default", "csrf_token", "hidden", undefined, "csrf-1");
const GITHUB = node(
  "oidc",
  "provider",
  "submit",
  { id: 1040002, text: "Sign up with GitHub" },
  "github",
);

function flow(kind: string, nodes: unknown[], messages: unknown[] = []) {
  return {
    id: `${kind}-1`,
    type: "browser",
    state: "choose_method",
    refresh: false,
    requested_aal: "aal1",
    expires_at: new Date("2030-01-01T00:00:00Z"),
    issued_at: new Date("2026-12-14T00:00:00Z"),
    request_url: `${KRATOS_PUBLIC_URL}/self-service/${kind}/browser`,
    ui: {
      action: `${KRATOS_PUBLIC_URL}/self-service/${kind}?flow=${kind}-1`,
      method: "POST",
      nodes,
      messages,
    },
  };
}

/** Kratos's first sign-up step: e-mail and name, "Sign up", and a provider. */
const PROFILE_STEP = flow("registration", [
  GITHUB,
  CSRF,
  node("default", "traits.email", "email", { id: 1070002, text: "E-Mail" }),
  node("default", "traits.name", "text", { id: 1070002, text: "Name" }),
  node(
    "profile",
    "method",
    "submit",
    { id: 1040001, text: "Sign up" },
    "profile",
  ),
]) as unknown as RegistrationFlow;

/** The second step, as dev-7's Kratos v26.2.0 answered the first (read
 *  2026-12-14): the traits hidden, the password, "Sign up" and "Back". */
const PASSWORD_STEP = flow(
  "registration",
  [
    CSRF,
    node("default", "traits.email", "hidden", undefined, "a@example.com"),
    node("password", "password", "password", { id: 1070001, text: "Password" }),
    node("default", "traits.name", "hidden", undefined, "A"),
    node(
      "password",
      "method",
      "submit",
      { id: 1040001, text: "Sign up" },
      "password",
    ),
    node(
      "profile",
      "screen",
      "submit",
      { id: 1040008, text: "Back" },
      "previous",
    ),
  ],
  [
    {
      id: 1040009,
      text: "Please choose a credential to authenticate yourself with.",
      type: "info",
    },
  ],
) as unknown as RegistrationFlow;

const LOGIN = flow("login", [
  CSRF,
  node("default", "identifier", "text", { id: 1070002, text: "E-Mail" }),
  node("password", "password", "password", { id: 1070001, text: "Password" }),
  node(
    "password",
    "method",
    "submit",
    { id: 1010022, text: "Sign in with password" },
    "password",
  ),
]) as unknown as LoginFlow;

function SignUp({ flow }: { flow: RegistrationFlow }) {
  return (
    <Registration
      flow={flow}
      config={useOryConfig()}
      components={oryRegistrationFormOverrides}
    />
  );
}

function SignIn() {
  return (
    <Login
      flow={LOGIN}
      config={useOryConfig()}
      components={oryAuthFormOverrides}
    />
  );
}

const terms = (container: HTMLElement) =>
  container.querySelectorAll('[data-testid="sign-up-terms"]');

afterEach(async () => {
  cleanup();
  await i18n.changeLanguage("en");
});

describe("the sign-up form carries Render's terms line (w7/109)", () => {
  it("reads Render's sentence directly above Sign up, inside the e-mail form, and links both pages in a new tab", () => {
    const { container } = render(<SignUp flow={PROFILE_STEP} />);
    const lines = terms(container);
    expect(lines).toHaveLength(1);
    const line = lines[0] as HTMLElement;
    expect(line).toHaveTextContent(
      "By signing up you agree to our terms of service and privacy policy.",
    );
    expect(line.nextElementSibling).toBe(
      container.querySelector('[data-testid="ory/form/node/button/method"]'),
    );
    expect(line.nextElementSibling).toHaveTextContent("Sign up");
    expect(line.closest("form")).toContainElement(
      container.querySelector<HTMLElement>(
        '[data-testid="ory/form/node/input/traits.email"]',
      ),
    );
    const view = within(line);
    for (const [name, href] of [
      ["terms of service", "https://bex.co/terms-of-service"],
      ["privacy policy", "https://bex.co/privacy-policy"],
    ]) {
      const link = view.getByRole("link", { name });
      expect(link).toHaveAttribute("href", href);
      expect(link).toHaveAttribute("target", "_blank");
      expect(link).toHaveAttribute("rel", "noreferrer");
    }
  });

  it("sits above the password step's Sign up and not above Back", () => {
    const { container } = render(<SignUp flow={PASSWORD_STEP} />);
    const lines = terms(container);
    expect(lines).toHaveLength(1);
    const next = lines[0]!.nextElementSibling;
    expect(next).toHaveAttribute("name", "method");
    expect(next).toHaveAttribute("value", "password");
    const back = container.querySelector('button[name="screen"]');
    expect(back?.previousElementSibling).not.toBe(lines[0]);
  });

  it("is not on the sign-in card", () => {
    const { container } = render(<SignIn />);
    expect(
      container.querySelector('[data-testid="ory/form/node/button/method"]'),
    ).not.toBeNull();
    expect(terms(container)).toHaveLength(0);
  });

  it.each(SUPPORTED_LANGUAGES)(
    "%s: the sentence is translated whole and links bex.co's pages in that language",
    async (lang) => {
      await switchLanguage(lang);
      const { container } = render(<SignUp flow={PROFILE_STEP} />);
      const line = terms(container)[0] as HTMLElement;
      expect(line.textContent).not.toMatch(/<|>|legal\./);
      const prefix = lang === "en" ? "" : `/${lang}`;
      const links = Array.from(line.querySelectorAll("a"));
      expect(links.map((link) => link.getAttribute("href"))).toEqual([
        `https://bex.co${prefix}/terms-of-service`,
        `https://bex.co${prefix}/privacy-policy`,
      ]);
      for (const link of links) expect(link.textContent).toBeTruthy();
    },
  );
});
