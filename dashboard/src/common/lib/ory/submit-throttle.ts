import type { UiNode, UiText } from "@ory/client-fetch";

/**
 * Traefik refuses a client's Kratos self-service submit past its budget
 * (w7/m1091, `deploy/gitops/charts/kratos-submit-limits`): `429` with
 * `Retry-After` and the plain text "Too Many Requests", before Kratos sees
 * it. That answer is not a flow, so Ory Elements throws on it and the page
 * shows nothing. Render shows "Too many attempts. Please try again in a few
 * minutes." on the form instead
 * (docs/render-artifacts/account-sign-in-throttling.md).
 *
 * This turns the edge's 429 on a submit into the answer Kratos gives a
 * refused submit: `400` with the flow, here the flow as Kratos holds it, read
 * back with one GET (reads are never throttled), with Render's words as its
 * only flow-level message. Ory Elements then renders it the way it renders
 * any flow-level error and keeps the form, so the next submit after the wait
 * is sent as usual. What the person typed to say who they are stays in its
 * field; a password or code is never copied back. Anything else, including a
 * 429 the flow cannot be read back for, passes through untouched.
 */

/**
 * bex's id for the message. Kratos leaves the 41xxxxx range to integrations
 * (4100001, 4100002 and 4100004 are the settings guard's), so no Kratos message and
 * no Ory translation shares it; `ory-message-text.ts` words it.
 */
export const SUBMIT_THROTTLED_MESSAGE_ID = 4100003;

const SUBMIT_PATH =
  /^\/self-service\/(login|registration|recovery|verification)$/;

const throttledMessage: UiText = {
  id: SUBMIT_THROTTLED_MESSAGE_ID,
  type: "error",
  text: "Too many attempts. Please try again in a few minutes.",
};

/** The fields whose submitted value survives the refusal. */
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

function parseBody(body: BodyInit | null | undefined): unknown {
  if (typeof body !== "string") return undefined;
  try {
    return JSON.parse(body);
  } catch {
    return undefined;
  }
}

/** The submit's flow kind and id, or null when the request is not a self-service submit. */
function submitOf(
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

export function createSubmitThrottleFetch(fetchFn: typeof fetch): typeof fetch {
  return async (input, init) => {
    const response = await fetchFn(input, init);
    // Kratos itself never throttles; a JSON 429 is not the edge's.
    if (
      response.status !== 429 ||
      (response.headers.get("content-type") ?? "").includes("json")
    ) {
      return response;
    }
    const submit = submitOf(input, init);
    if (!submit) return response;

    let flow: { ui?: { nodes?: UiNode[]; messages?: UiText[] } };
    try {
      const current = await fetchFn(
        `${submit.origin}/self-service/${submit.kind}/flows?id=${encodeURIComponent(submit.flowId)}`,
        {
          method: "GET",
          headers: { Accept: "application/json" },
          credentials: init?.credentials,
        },
      );
      if (!current.ok) return response;
      flow = (await current.json()) as typeof flow;
    } catch {
      return response;
    }
    const ui = flow?.ui;
    if (!ui || !Array.isArray(ui.nodes)) return response;

    const submitted = parseBody(init?.body);
    const nodes = ui.nodes.map((node) => {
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
    return new Response(
      JSON.stringify({
        ...flow,
        ui: { ...ui, nodes, messages: [throttledMessage] },
      }),
      {
        status: 400,
        statusText: "Bad Request",
        headers: { "content-type": "application/json; charset=utf-8" },
      },
    );
  };
}
