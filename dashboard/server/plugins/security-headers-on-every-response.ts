import { definePlugin } from "nitro";
import { getRouteRules } from "nitro/app";
import type { H3Event } from "nitro/h3";

import {
  CSP_NONCE_HEADER,
  NEVER_STORED,
  SECURITY_HEADER_NAMES,
  withScriptNonce,
} from "../security-headers";

// The headers a response must carry whatever its status: the route rules set
// them on `event.res`, which h3 merges into a rendered page but not into a
// `Response` a handler returns itself, so a redirect, a 401, a 403 or a 404
// answered by a server function left without them (w21/m410 t003). Only the
// SECURITY_HEADER_NAMES are copied: the rule's cache policy is for the path's ok
// answer, so an immutable asset's would keep an error for a year. A response
// that names no cache policy of its own is `NEVER_STORED` instead, and so is
// every answer under `/api`, in any case, as the router matches a path.
// h3 refuses a malformed URL before it matches a rule; that answer takes the
// rules of `/`, whose security headers are every path's. A response with
// immutable headers arrives here as a copy (`middleware/own-response.ts`).
//
// A rendered document names the nonce its scripts carry in CSP_NONCE_HEADER
// (`src/start.ts`). The route rules' policy is the same for every response, so
// the nonce is written into it here, last: h3 merges the rules' headers over a
// rendered page, which would replace a policy the page set itself. A response
// without a nonce keeps a policy that runs no script.

// What Nitro keeps for a matched `headers` route rule at runtime (nitro-nightly
// 3.0.1-20260310): the rule's record, with the header map under `options`. The
// hook's declared event type is `HTTPEvent`, which has no `context`; the event
// is an h3 event at runtime, so the field is read through this shape.
interface EventWithRouteRules {
  context?: {
    routeRules?: { headers?: { options?: Record<string, string> } };
  };
}

const API_PATH = /^\/api(\/|$)/i;

// The nonce `createCspNonce` mints: 16 bytes, base64.
const NONCE = /^[A-Za-z0-9+/]{22}==$/;

export default definePlugin((nitroApp) => {
  nitroApp.hooks?.hook("response", (response, event) => {
    const matched = (event as EventWithRouteRules).context?.routeRules;
    const rules = (matched ?? getRouteRules("GET", "/").routeRules)?.headers
      ?.options;
    for (const [name, value] of Object.entries(rules ?? {})) {
      const lower = name.toLowerCase();
      if (SECURITY_HEADER_NAMES.has(lower) && !response.headers.has(lower)) {
        response.headers.set(lower, value);
      }
    }
    if (
      !response.headers.has("cache-control") ||
      API_PATH.test((event as H3Event).url.pathname)
    ) {
      response.headers.set("cache-control", NEVER_STORED);
    }
    const nonce = response.headers.get(CSP_NONCE_HEADER);
    if (nonce === null) return;
    response.headers.delete(CSP_NONCE_HEADER);
    if (!NONCE.test(nonce)) return;
    const policy = response.headers.get("content-security-policy");
    if (policy) {
      response.headers.set(
        "content-security-policy",
        withScriptNonce(policy, nonce),
      );
    }
  });
});
