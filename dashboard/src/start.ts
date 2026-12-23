import { createStart, createMiddleware } from "@tanstack/react-start";
import { CSP_NONCE_HEADER } from "../server/security-headers";
import { createCspNonce } from "@/common/lib/csp-nonce";
import type { DocumentStatus } from "@/common/lib/document-status";

/**
 * Whether a request renders a document. Server functions (`/_serverFn/*`) and
 * the server routes (`/healthz`, `/api/*`) answer from their own handlers and
 * render nothing, so they skip the per-request i18n scope.
 */
function rendersDocument({
  pathname,
  handlerType,
}: {
  pathname: string;
  handlerType: "serverFn" | "router";
}): boolean {
  return (
    handlerType === "router" &&
    pathname !== "/healthz" &&
    !pathname.startsWith("/api/")
  );
}

/**
 * Give every SSR document request its own i18n scope so a concurrent request's
 * language can never bleed into this one's rendered HTML (w6/m103 Bug B). The
 * request middleware wraps the entire render — `beforeLoad`, loaders, `head()`
 * title/metadata resolvers, and the React render — in an AsyncLocalStorage
 * scope; `getActiveI18n()` (i18n/request-scope) returns the scope's instance
 * everywhere on the server, a read-only per-language instance the root
 * `beforeLoad` selects. The ALS lives behind a dynamic `import()` inside the
 * server handler so node:async_hooks stays out of the client bundle.
 */
const i18nRequestMiddleware = createMiddleware({
  type: "request",
}).server(async ({ next, pathname, handlerType }) => {
  if (!rendersDocument({ pathname, handlerType })) return next();
  const { runWithRequestI18n } = await import("@/i18n/request-scope/server");
  return runWithRequestI18n(() => next());
});

/**
 * Give every SSR document its own script nonce. The router stamps it on each
 * script it renders (`router.tsx` `ssr.nonce`), and the response names it in
 * CSP_NONCE_HEADER, from which the response-header plugin writes it into the
 * document's strict policy (`server/plugins/security-headers-on-every-response.ts`).
 */
const cspNonceMiddleware = createMiddleware({
  type: "request",
}).server(async ({ next, pathname, handlerType }) => {
  if (!rendersDocument({ pathname, handlerType })) return next();
  const cspNonce = createCspNonce();
  const result = await next({ context: { cspNonce } });
  const { headers } = result.response;
  if (/\btext\/html\b/i.test(headers.get("content-type") ?? "")) {
    headers.set(CSP_NONCE_HEADER, cspNonce);
  }
  return result;
});

/**
 * Answer a document with the status its render chose (`setDocumentStatus`): 503
 * for a page a failed dependency kept from drawing, where the router says 500.
 */
const documentStatusMiddleware = createMiddleware({
  type: "request",
}).server(async ({ next, pathname, handlerType }) => {
  if (!rendersDocument({ pathname, handlerType })) return next();
  const documentStatus: DocumentStatus = {};
  const result = await next({ context: { documentStatus } });
  const { code } = documentStatus;
  if (code === undefined) return result;
  const { body, headers } = result.response;
  return {
    ...result,
    response: new Response(body, { status: code, headers }),
  };
});

export const startInstance = createStart(() => ({
  requestMiddleware: [
    i18nRequestMiddleware,
    documentStatusMiddleware,
    cspNonceMiddleware,
  ],
}));
