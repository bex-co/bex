import type { UiText } from "@ory/client-fetch";
import { isFlow, refusedSubmit, submitOf } from "./flow-submit";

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
 * is sent as usual. Anything else, including a 429 the flow cannot be read back
 * for, passes through untouched.
 */

/**
 * bex's id for the message. Kratos leaves the 41xxxxx range to integrations
 * (4100008 and 4100009 are submit-unanswered.ts's, the others are bex-api's
 * Kratos web hooks'), so no Kratos message and no Ory translation shares it;
 * `ory-message-text.ts` words it.
 */
export const SUBMIT_THROTTLED_MESSAGE_ID = 4100003;

const throttledMessage: UiText = {
  id: SUBMIT_THROTTLED_MESSAGE_ID,
  type: "error",
  text: "Too many attempts. Please try again in a few minutes.",
};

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

    let flow: unknown;
    try {
      const current = await fetchFn(
        `${submit.origin}/self-service/${submit.kind}/flows?id=${encodeURIComponent(submit.flowId)}`,
        {
          method: "GET",
          headers: { Accept: "application/json" },
          credentials: init?.credentials,
          signal: init?.signal,
        },
      );
      if (!current.ok) return response;
      flow = await current.json();
    } catch {
      return response;
    }
    return isFlow(flow)
      ? refusedSubmit(flow, init?.body, throttledMessage)
      : response;
  };
}
