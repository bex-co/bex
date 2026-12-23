import { isUiNodeInputAttributes, type UiNode } from "@ory/client-fetch";

/** The anti-CSRF token of a Kratos flow, which its submit carries back. */
export function csrfToken(flow: {
  ui: { nodes: UiNode[] };
}): string | undefined {
  for (const { attributes } of flow.ui.nodes) {
    if (
      isUiNodeInputAttributes(attributes) &&
      attributes.name === "csrf_token"
    ) {
      return typeof attributes.value === "string"
        ? attributes.value
        : undefined;
    }
  }
  return undefined;
}
