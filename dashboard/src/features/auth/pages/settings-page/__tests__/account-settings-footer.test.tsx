import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import type { SettingsFlow } from "@ory/client-fetch";
import { KRATOS_PUBLIC_URL } from "@/common/lib/ory/config";
import { css } from "@/test/theme-tokens";
import { AccountSettingsFlow } from "../account-settings-flow";
import { AccountSettingsFlowSkeleton } from "../account-settings-flow-skeleton";

// w1/161: at 390px the Authenticator App card's footer squeezed its Save button
// to "S / av / e" (47 × 76 px). Ory's footer is a `justify-between` row of the
// hint and the button, and the body's `overflow-wrap: anywhere` lets every word
// shrink to one glyph, so the long hint took the button down with it.
// style.css gives the hint only the room the button leaves, and the loading
// frame's footer does the same. jsdom has no layout, so this applies that rule
// to the footer Ory renders and reads what it computes; the measured widths in
// eight languages at 1440, 1280 and 390px are in the item.

/** style.css's rule for a settings card footer's hint. */
const footerHintRule =
  /\.account-settings-flow\s+form\[data-testid\^="ory\/screen\/settings\/group\/"\]\s+>\s+div\s+\+\s+div\s+>\s+span:first-child\s*\{[^}]*\}/.exec(
    css,
  )?.[0];

/** The Authenticator App nodes Kratos sends while no app is linked. */
function totpFlow(): SettingsFlow {
  return {
    id: "settings-1",
    type: "browser",
    state: "show_form",
    expires_at: new Date("2030-01-01T00:00:00Z"),
    issued_at: new Date("2026-12-03T00:00:00Z"),
    request_url: `${KRATOS_PUBLIC_URL}/self-service/settings/browser`,
    identity: {
      id: "identity-1",
      schema_id: "default",
      schema_url: "",
      traits: { email: "person@acme.example" },
    },
    ui: {
      action: `${KRATOS_PUBLIC_URL}/self-service/settings?flow=settings-1`,
      method: "POST",
      nodes: [
        {
          type: "input",
          group: "default",
          attributes: {
            name: "csrf_token",
            type: "hidden",
            value: "csrf-1",
            node_type: "input",
            disabled: false,
          },
          messages: [],
          meta: {},
        },
        {
          type: "img",
          group: "totp",
          attributes: {
            src: "data:image/png;base64,iVBORw0KGgo=",
            id: "totp_qr",
            width: 256,
            height: 256,
            node_type: "img",
          },
          messages: [],
          meta: {
            label: {
              id: 1050005,
              text: "Authenticator app QR code",
              type: "info",
            },
          },
        },
        {
          type: "text",
          group: "totp",
          attributes: {
            text: { id: 1050006, text: "SECRET", type: "info" },
            id: "totp_secret_key",
            node_type: "text",
          },
          messages: [],
          meta: {
            label: {
              id: 1050017,
              text: "This is your authenticator app secret. Use it if you can not scan the QR code.",
              type: "info",
            },
          },
        },
        {
          type: "input",
          group: "totp",
          attributes: {
            name: "totp_code",
            type: "text",
            required: true,
            node_type: "input",
            disabled: false,
          },
          messages: [],
          meta: { label: { id: 1070006, text: "Verify code", type: "info" } },
        },
        {
          type: "input",
          group: "totp",
          attributes: {
            name: "method",
            type: "submit",
            value: "totp",
            node_type: "input",
            disabled: false,
          },
          messages: [],
          meta: { label: { id: 1070003, text: "Save", type: "info" } },
        },
      ],
    },
  } as unknown as SettingsFlow;
}

let sheet: HTMLStyleElement;

beforeEach(() => {
  // The session Ory's SessionProvider reads; nothing here needs it.
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response("{}", {
          status: 401,
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
  expect(
    footerHintRule,
    "style.css has no rule for a settings footer's hint",
  ).toBeDefined();
  sheet = document.createElement("style");
  sheet.textContent = footerHintRule!;
  document.head.append(sheet);
});

afterEach(() => {
  sheet.remove();
  vi.unstubAllGlobals();
});

describe("the Authenticator App footer keeps its Save button whole (w1/161)", () => {
  it("its hint takes only the room the Save button leaves", async () => {
    const { container } = render(
      <div className="account-settings-flow">
        <AccountSettingsFlow flow={totpFlow()} />
      </div>,
    );
    const card = container.querySelector(
      'form[data-testid="ory/screen/settings/group/totp"]',
    ) as HTMLElement;
    const save = await within(card).findByRole("button", { name: "Save" });
    expect(
      container.querySelector("#two-factor-authentication"),
    ).toContainElement(save);
    const hint = save.parentElement!.firstElementChild!;
    expect(hint).toHaveTextContent(
      "To enable scan the QR code with your authenticator and enter the code.",
    );

    const style = getComputedStyle(hint);
    expect([style.flexGrow, style.flexShrink, style.flexBasis]).toEqual([
      "1",
      "1",
      "0%",
    ]);
  });

  it("the loading frame's footer gives its hint the same room", () => {
    render(<AccountSettingsFlowSkeleton />);
    const card = screen
      .getByTestId("account-settings-flow-skeleton")
      .querySelector('[data-ory-group="totp"]')!;
    const footer = card.lastElementChild!;
    const [hint, button] = [...footer.children];
    // Tailwind's `flex-1` is `flex: 1`, the rule's `1 1 0%`.
    expect(hint).toHaveClass("flex-1");
    expect(button).toHaveTextContent("Save");
  });
});
