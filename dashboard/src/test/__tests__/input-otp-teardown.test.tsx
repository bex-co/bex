import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, within } from "@testing-library/react";
import type { SettingsFlow } from "@ory/client-fetch";
import { KRATOS_PUBLIC_URL } from "@/common/lib/ory/config";
import { AccountSettingsFlow } from "@/features/auth/pages/settings-page/account-settings-flow";

// Regression test for the `input-otp@1.4.2` teardown flake:
// `OTPInput` schedules uncleared 0ms/10ms/50ms `syncTimeouts` in `useEffect`
// and injects `#input-otp-style` into `document.head` without removing it.
// `src/test/setup.ts` detects `#input-otp-style`, removes it, and drains 60ms
// before jsdom teardown so `setMirrorSelectionStart` never fires after `window`
// is torn down.

function minimalTotpFlow(): SettingsFlow {
  return {
    id: "settings-otp",
    type: "browser",
    state: "show_form",
    expires_at: new Date("2030-01-01T00:00:00Z"),
    issued_at: new Date("2026-12-03T00:00:00Z"),
    request_url: `${KRATOS_PUBLIC_URL}/self-service/settings/browser`,
    identity: {
      id: "identity-otp",
      schema_id: "default",
      schema_url: "",
      traits: { email: "person@acme.example" },
    },
    ui: {
      action: `${KRATOS_PUBLIC_URL}/self-service/settings?flow=settings-otp`,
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
              text: "This is your authenticator app secret.",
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

describe("input-otp teardown drain in src/test/setup.ts", () => {
  beforeEach(() => {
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
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("injects #input-otp-style when mounting an Ory TOTP form", async () => {
    const { container } = render(
      <AccountSettingsFlow flow={minimalTotpFlow()} />,
    );
    const card = container.querySelector(
      'form[data-testid="ory/screen/settings/group/totp"]',
    ) as HTMLElement;
    await within(card).findByRole("button", { name: "Save" });
    expect(document.getElementById("input-otp-style")).not.toBeNull();
  });

  it("removes #input-otp-style and drains pending syncTimeouts before the next test", () => {
    expect(document.getElementById("input-otp-style")).toBeNull();
  });
});
