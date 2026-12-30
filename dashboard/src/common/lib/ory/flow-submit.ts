import type { UiNode, UiText } from "@ory/client-fetch";
import { ACCOUNT_SETTINGS_PATH } from "@/common/lib/account-settings-anchors";
import { appSignInChallenge } from "@/common/lib/auth/auth";
import { nextFromReturnTo } from "@/common/lib/safe-next";
import { parseBody } from "./json-body";

/** A Kratos flow, as far as this app's own answers to its form read it. */
export type Flow = {
  id?: string;
  /** `browser`, or `api` for a client without a browser. */
  type?: string;
  state?: string;
  active?: string;
  /** Set on a login that asks someone signed in for the password again. */
  refresh?: boolean;
  /** `aal2` on a login that asks for the second factor. */
  requested_aal?: string;
  /** Where the page that opened the flow goes on after it. */
  return_to?: string;
  /** Hydra's, when an app's sign-in began the flow. */
  oauth2_login_challenge?: string;
  expires_at?: string;
  ui: { nodes: UiNode[]; messages?: UiText[]; [key: string]: unknown };
  [key: string]: unknown;
};

export function isFlow(answer: unknown): answer is Flow {
  return Array.isArray((answer as Partial<Flow> | null | undefined)?.ui?.nodes);
}

/**
 * Kratos's own address for a change to the account, made too long after the
 * sign-in, that waits for the password. Account Settings is where it was made.
 */
const PENDING_SAVE = /^[^?#]*\/self-service\/settings\?/;

/**
 * What the form is for, as its page's address says it. The address can have lost
 * both: Kratos names only the flow when it sends the browser on to a second
 * factor, or from a reset to Account Settings.
 *
 * A reset has no challenge of its own. One that an app's sign-in began goes on
 * to that sign-in's address.
 */
export function purposeOf(
  flow: Pick<Flow, "oauth2_login_challenge" | "return_to"> | undefined,
): { login_challenge?: string; next?: string } {
  const next = PENDING_SAVE.test(flow?.return_to ?? "")
    ? ACCOUNT_SETTINGS_PATH
    : nextFromReturnTo(flow?.return_to, window.location.origin);
  const resetFor = appSignInChallenge(next);
  return {
    login_challenge: flow?.oauth2_login_challenge ?? resetFor,
    next: resetFor ? undefined : next,
  };
}

const SUBMIT_PATH =
  /^\/self-service\/(login|registration|recovery|verification|settings)$/;

/** The submit's flow kind and id, or null when the request is not a self-service submit. */
export function submitOf(
  input: RequestInfo | URL,
  init: RequestInit | undefined,
): { origin: string; kind: string; flowId: string } | null {
  const request = input instanceof Request ? input : undefined;
  const method = (init?.method ?? request?.method ?? "GET").toUpperCase();
  if (method !== "POST") return null;
  let url: URL;
  try {
    url = new URL(request ? request.url : String(input));
  } catch {
    return null;
  }
  const kind = SUBMIT_PATH.exec(url.pathname)?.[1];
  const flowId = url.searchParams.get("flow");
  return kind && flowId ? { origin: url.origin, kind, flowId } : null;
}

/** The fields whose submitted value stays in the form. */
function keepsValue(name: string): boolean {
  return (
    name === "identifier" || name === "email" || name.startsWith("traits.")
  );
}

/** `traits.email` → body.traits.email: Ory Elements nests dotted field names. */
function valueAt(body: unknown, path: string): unknown {
  return path
    .split(".")
    .reduce<unknown>(
      (value, key) =>
        value && typeof value === "object"
          ? (value as Record<string, unknown>)[key]
          : undefined,
      body,
    );
}

/**
 * The answer Kratos gives a refused submit, `400` with the flow, with `message`
 * as its only one: Ory Elements shows it on the form and keeps the form. What
 * the person typed to say who they are stays in its field; a password or code is
 * never copied back.
 */
export function refusedSubmit(
  flow: Flow,
  submittedBody: BodyInit | null | undefined,
  message: UiText,
): Response {
  const submitted = parseBody(submittedBody);
  const nodes = flow.ui.nodes.map((node) => {
    // An earlier refusal's field errors would read as this submit's.
    const kept = {
      ...node,
      messages: node.messages.filter((m) => m.type !== "error"),
    };
    const attributes = node.attributes as {
      node_type?: string;
      name?: string;
    };
    if (attributes.node_type !== "input" || !attributes.name) return kept;
    if (!keepsValue(attributes.name)) return kept;
    const value = valueAt(submitted, attributes.name);
    return typeof value === "string"
      ? {
          ...kept,
          attributes: { ...node.attributes, value } as UiNode["attributes"],
        }
      : kept;
  });
  return Response.json(
    { ...flow, ui: { ...flow.ui, nodes, messages: [message] } },
    { status: 400, statusText: "Bad Request" },
  );
}
