import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { SettingsFlow } from "@ory/client-fetch";
import { KRATOS_PUBLIC_URL } from "@/common/lib/ory/config";
import { settingsTransientPayload } from "@/features/auth/lib/settings-transient-payload";
import { AccountSettingsFlow } from "../account-settings-flow";

// w7/085: Render refuses only disconnecting Google while a member belongs to a
// workspace that requires Google login. bex-api's settings guard learns which
// provider an unlink removes only from the settings flow's transient payload,
// so the account settings page must send it with every unlink.

const FLOW_ID = "settings-1";
const SUBMIT = `${KRATOS_PUBLIC_URL}/self-service/settings?flow=${FLOW_ID}`;

function input(
  group: string,
  name: string,
  type: string,
  value: string,
  label?: string,
  messages: unknown[] = [],
) {
  return {
    type: "input",
    group,
    attributes: { name, type, value, node_type: "input", disabled: false },
    messages,
    meta: label
      ? {
          label: {
            id: name === "unlink" ? 1050003 : 1050002,
            type: "info",
            text: `${name === "unlink" ? "Unlink" : "Link"} ${label}`,
            context: { provider: label, provider_id: value },
          },
        }
      : {},
  };
}

/** A settings flow as Kratos v26.2.0 sends it to a member with GitHub and
 *  Google linked: the profile form and the connected accounts. */
function settingsFlow(): SettingsFlow {
  return {
    id: FLOW_ID,
    type: "browser",
    state: "show_form",
    expires_at: new Date("2030-01-01T00:00:00Z"),
    issued_at: new Date("2026-11-17T00:00:00Z"),
    request_url: `${KRATOS_PUBLIC_URL}/self-service/settings/browser`,
    identity: {
      id: "identity-1",
      schema_id: "default",
      schema_url: "",
      traits: { email: "person@acme.example" },
    },
    ui: {
      action: SUBMIT,
      method: "POST",
      nodes: [
        input("default", "csrf_token", "hidden", "csrf-1"),
        input("profile", "traits.email", "email", "person@acme.example"),
        input("profile", "traits.name", "text", "Pat"),
        input("profile", "method", "submit", "profile"),
        input("oidc", "link", "submit", "gitlab", "GitLab"),
        input("oidc", "unlink", "submit", "github", "GitHub"),
        input("oidc", "unlink", "submit", "google", "Google"),
      ],
    },
  } as unknown as SettingsFlow;
}

/** The JSON bodies the page POSTs to the settings flow. */
let submits: Record<string, unknown>[] = [];

beforeEach(() => {
  submits = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = input instanceof Request ? input.url : String(input);
      if (url === SUBMIT && init?.method === "POST") {
        submits.push(JSON.parse(String(init.body)));
        return new Response(JSON.stringify(settingsFlow()), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      // The session Ory's SessionProvider reads; nothing here needs it.
      return new Response("{}", {
        status: 401,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("the account settings flow names the provider an unlink removes", () => {
  it.each(["github", "google"])(
    "unlinking %s sends it in the flow's transient payload",
    async (provider) => {
      render(<AccountSettingsFlow flow={settingsFlow()} />);

      const label = provider === "github" ? "GitHub" : "Google";
      fireEvent.click(
        await screen.findByRole("button", { name: `Unlink ${label}` }),
      );

      await waitFor(() => expect(submits).toHaveLength(1));
      expect(submits[0]).toMatchObject({
        method: "oidc",
        unlink: provider,
        transient_payload: { unlink: provider },
      });
    },
  );
});

describe("the account email in the settings flow", () => {
  it("is shown read-only with the reason", async () => {
    render(<AccountSettingsFlow flow={settingsFlow()} />);

    const email = await screen.findByTestId("ory/form/node/input/traits.email");
    expect(email).toHaveValue("person@acme.example");
    expect(email).toHaveAttribute("readonly");
    expect(email).toHaveAccessibleDescription(
      "Your email address can't be changed at the moment.",
    );
    expect(
      screen.getByTestId("ory/form/node/input/traits.name"),
    ).not.toHaveAttribute("readonly");
  });

  it("is sent unchanged when the name is saved", async () => {
    render(<AccountSettingsFlow flow={settingsFlow()} />);

    const name = await screen.findByTestId("ory/form/node/input/traits.name");
    fireEvent.change(name, { target: { value: "Sam" } });
    fireEvent.submit(name.closest("form")!);

    await waitFor(() => expect(submits).toHaveLength(1));
    expect(submits[0]).toMatchObject({
      method: "profile",
      traits: { email: "person@acme.example", name: "Sam" },
    });
  });
});

// w28-routine/010: Ory draws the message under the field and links it to nothing.
it("a refused password is announced and named by its field", async () => {
  const flow = settingsFlow();
  const words = "The password is too short.";
  flow.ui.nodes.push(
    ...([
      input("password", "password", "password", "", undefined, [
        { id: 4100099, type: "error", text: words },
      ]),
      input("password", "method", "submit", "password"),
    ] as unknown as SettingsFlow["ui"]["nodes"]),
  );
  render(<AccountSettingsFlow flow={flow} />);

  expect(await screen.findByRole("alert")).toHaveTextContent(words);
  const password = screen.getByTestId("ory/form/node/input/password");
  expect(password).toHaveAttribute("aria-invalid", "true");
  expect(password).toHaveAccessibleDescription(words);
  expect(
    screen.getByTestId("ory/form/node/input/traits.name"),
  ).not.toHaveAttribute("aria-invalid");
});

describe("adding a security key", () => {
  const add = vi.fn();

  /** Opens the section with these keys registered; returns the name's field. */
  async function openSecurityKeys(...registered: string[]) {
    // What Kratos's own script puts there for the button to call.
    vi.stubGlobal("oryWebAuthnRegistration", add);
    const trigger = input(
      "webauthn",
      "webauthn_register_trigger",
      "button",
      "",
      "Add security key",
    );
    Object.assign(trigger.attributes, {
      onclickTrigger: "oryWebAuthnRegistration",
    });
    const flow = settingsFlow();
    flow.ui.nodes.push(
      ...([
        ...registered.map((key) =>
          input("webauthn", "webauthn_remove", "submit", key),
        ),
        input("webauthn", "webauthn_register_displayname", "text", ""),
        trigger,
      ] as unknown as SettingsFlow["ui"]["nodes"]),
    );
    render(<AccountSettingsFlow flow={flow} />);
    const name = await screen.findByTestId(
      "ory/form/node/input/webauthn_register_displayname",
    );
    await waitFor(() => expect(name).toBeEnabled());
    return name;
  }

  beforeEach(() => add.mockClear());

  // w28-routine/013: Enter presses a form's first submit button, and Ory's are
  // the ones that remove a registered key.
  it.each([
    ["no key", []],
    ["a key", ["key-1"]],
  ])("Enter in the name adds it with %s registered", async (_, registered) => {
    await userEvent.type(await openSecurityKeys(...registered), "Spare{Enter}");

    expect(add).toHaveBeenCalledOnce();
    expect(submits).toEqual([]);
  });

  it("Enter that ends an input method's composition adds nothing", async () => {
    const name = await openSecurityKeys("key-1");
    fireEvent.keyDown(name, { key: "Enter", isComposing: true });
    // Safari's, which ends the composition first.
    fireEvent.keyDown(name, { key: "Enter", keyCode: 229 });

    expect(add).not.toHaveBeenCalled();
  });

  it("a held Enter does nothing more", async () => {
    const name = await openSecurityKeys("key-1");

    // False: the browser is told not to press the first submit button either.
    expect(fireEvent.keyDown(name, { key: "Enter", repeat: true })).toBe(false);
    expect(add).not.toHaveBeenCalled();
  });

  // w28-routine/014: Kratos refuses it only after the person touched the key.
  it.each(["", "  "])(
    "is refused with the name %j before the browser asks for the key",
    async (empty) => {
      const name = await openSecurityKeys("key-1");
      if (empty) await userEvent.type(name, empty);

      await userEvent.click(
        screen.getByTestId("ory/form/node/button/webauthn_register_trigger"),
      );
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Please enter the name of the security key and try again.",
      );
      expect(name).toHaveAccessibleDescription(
        "Please enter the name of the security key and try again.",
      );
      expect(name).toHaveAttribute("aria-invalid", "true");
      expect(name).toHaveFocus();
      await userEvent.keyboard("{Enter}");
      expect(add).not.toHaveBeenCalled();
      expect(submits).toEqual([]);

      await userEvent.keyboard("Spare");
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      await userEvent.keyboard("{Enter}");
      expect(add).toHaveBeenCalledOnce();
    },
  );

  it("an empty name does not stop the removal of a key", async () => {
    await openSecurityKeys("key-1");

    await userEvent.click(
      document.querySelector('button[name="webauthn_remove"]')!,
    );
    await waitFor(() => expect(submits).toHaveLength(1));
    expect(submits[0]).toMatchObject({
      method: "webauthn",
      webauthn_remove: "key-1",
    });
  });
});

describe("settingsTransientPayload", () => {
  it("names the provider of an oidc unlink", () => {
    expect(
      settingsTransientPayload({ method: "oidc", unlink: "github" }),
    ).toEqual({ unlink: "github" });
  });

  it.each([
    ["a link", { method: "oidc", link: "gitlab" }],
    ["a profile change", { method: "profile", "traits.email": "x@y.z" }],
    ["an empty unlink", { method: "oidc", unlink: "" }],
    ["an unlink under another method", { method: "totp", unlink: "github" }],
  ])("sends nothing for %s", (_, values) => {
    expect(settingsTransientPayload(values)).toEqual({});
  });
});
