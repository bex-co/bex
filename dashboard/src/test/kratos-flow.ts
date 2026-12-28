import { onTestFinished } from "vitest";
import { screen } from "@testing-library/react";

/** A form node as Kratos sends it. */
export const kratosNode = (
  group: string,
  name: string,
  type: string,
  value = "",
  messages: unknown[] = [],
) => ({
  type: "input",
  group,
  attributes: { node_type: "input", name, type, value, disabled: false },
  messages,
  meta: { label: { id: 1070004, type: "info", text: name } },
});

/** Sign-in's form, with the email Kratos fills in after a refusal. */
export const signInNodes = (email = "") => [
  kratosNode("default", "csrf_token", "hidden", "csrf-1"),
  kratosNode("default", "identifier", "text", email),
  kratosNode("password", "password", "password"),
  kratosNode("password", "method", "submit", "password"),
];

/** A self-service flow as Kratos sends it to a browser. */
export function kratosFlow(
  kind: string,
  state: string,
  nodes: unknown[],
  messages: unknown[] = [],
) {
  return {
    id: "flow-1",
    type: "browser",
    state,
    active:
      state === "choose_method" && (kind === "login" || kind === "registration")
        ? undefined
        : "code",
    ui: {
      action: `https://auth.bex.co/self-service/${kind}?flow=flow-1`,
      method: "POST",
      nodes,
      messages,
    },
  };
}

/** An input of the Ory form on the page. */
export const oryField = (name: string) =>
  screen.getByTestId<HTMLInputElement>(`ory/form/node/input/${name}`);

/**
 * For the rest of the test an element that gets disabled loses the focus, as
 * in a browser: jsdom leaves it there, and does nothing for its `blur()`.
 */
export function blurDisabledFields(): void {
  const observer = new MutationObserver(() => {
    const focused = document.activeElement;
    if (!focused?.matches(":disabled")) return;
    const elsewhere = document.body.appendChild(
      document.createElement("input"),
    );
    elsewhere.focus();
    elsewhere.remove();
  });
  observer.observe(document.body, {
    subtree: true,
    attributeFilter: ["disabled"],
  });
  onTestFinished(() => observer.disconnect());
}
