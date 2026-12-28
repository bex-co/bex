import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { SettingsFlow } from "@ory/client-fetch";
import {
  blurDisabledFields,
  kratosFlow,
  kratosNode,
  oryField,
} from "@/test/kratos-flow";
import { AccountSettingsFlow } from "../account-settings-flow";

// w28-routine/011: after a Save the keyboard is where the person left it. The
// real forms and Ory client; only Kratos's answers are the test's.
const flow = (accounts: [string, string][], messages: unknown[] = []) =>
  kratosFlow("settings", "show_form", [
    kratosNode("default", "csrf_token", "hidden", "csrf-1"),
    kratosNode("profile", "traits.email", "email", "dev@example.com"),
    kratosNode("profile", "traits.name", "text", "Pat"),
    kratosNode("profile", "method", "submit", "profile"),
    kratosNode("password", "password", "password", "", messages),
    kratosNode("password", "method", "submit", "password"),
    ...accounts.map(([name, provider]) =>
      kratosNode("oidc", name, "submit", provider),
    ),
  ]);
const LINKED: [string, string][] = [
  ["unlink", "github"],
  ["unlink", "google"],
];

const open = (given: unknown = flow(LINKED)) =>
  render(<AccountSettingsFlow flow={given as SettingsFlow} />);

/** Kratos gives `answer` to every submit. */
function kratos(answer: unknown, status = 200) {
  const submitted = vi.fn();
  vi.stubGlobal("fetch", async (_url: string, init?: RequestInit) => {
    if (init?.method !== "POST") return Response.json({});
    // An answer takes longer than drawing the form as submitted.
    await new Promise((resolve) => setTimeout(resolve, 20));
    submitted();
    return Response.json(answer, { status });
  });
  return submitted;
}

const section = (group: string) =>
  within(screen.getByTestId(`ory/screen/settings/group/${group}`));
const account = (name: string, provider: string) =>
  section("oidc")
    .getAllByRole("button")
    .find((button) => button.matches(`[name=${name}][value=${provider}]`));

/** Types in the field and sends it by Enter, or by its section's button. */
async function save(how: string, group: string, name: string, value: string) {
  await userEvent.type(oryField(name), value);
  if (how === "Enter") await userEvent.keyboard("{Enter}");
  else
    await userEvent.click(
      section(group).getByTestId("ory/form/node/button/method"),
    );
}

beforeEach(blurDisabledFields);

describe.each(["Enter", "a click"])("a Save by %s", (how) => {
  it("of the name leaves the focus there on the page it loads", async () => {
    // Ory follows this with a page load, which jsdom has none of.
    const submitted = kratos({
      ...flow(LINKED),
      state: "success",
      continue_with: [
        { action: "redirect_browser_to", redirect_browser_to: "#saved" },
      ],
    });
    const { unmount } = open();
    await save(how, "profile", "traits.name", " Sam");
    await waitFor(() => expect(submitted).toHaveBeenCalled());
    await waitFor(() => expect(window.location.hash).toBe("#saved"));
    unmount();

    const again = open();
    await waitFor(() => expect(oryField("traits.name")).toHaveFocus());

    // Once: a later visit starts at the top.
    again.unmount();
    open();
    await waitFor(() => expect(oryField("traits.name")).toBeEnabled());
    expect(document.body).toHaveFocus();
  });

  it("of a refused password leaves it to type again", async () => {
    const words = { id: 4000032, type: "error", text: "Too short." };
    kratos(flow(LINKED, [words]), 400);
    open();
    await save(how, "password", "password", "short1");

    await screen.findByRole("alert");
    await waitFor(() => expect(oryField("password")).toHaveFocus());
  });
});

it("a Save leaves the focus where the person moved it meanwhile", async () => {
  kratos(flow(LINKED, [{ id: 4000032, type: "error", text: "Short." }]), 400);
  open();
  await save("Enter", "password", "password", "short1");
  const toggle = screen.getByRole("button", { name: "Show password" });
  toggle.focus();
  await screen.findByRole("alert");
  await waitFor(() => expect(oryField("password")).toBeEnabled());
  expect(toggle).toHaveFocus();
});

describe("disconnecting an account", () => {
  it("leaves the focus on its section, not on the next account's button", async () => {
    kratos(
      flow([
        ["link", "github"],
        ["unlink", "google"],
      ]),
    );
    open();
    await userEvent.click(account("unlink", "github")!);
    await waitFor(() => expect(account("link", "github")).toBeDefined());
    await waitFor(() =>
      expect(section("oidc").getByRole("heading")).toHaveFocus(),
    );
  });

  it("that is refused leaves the focus on its button", async () => {
    kratos(flow(LINKED), 400);
    open();
    await userEvent.click(account("unlink", "github")!);
    await waitFor(() => expect(account("unlink", "github")).toBeDisabled());
    await waitFor(() => expect(account("unlink", "github")).toHaveFocus());
  });
});
