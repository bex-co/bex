import { createStart, createMiddleware } from "@tanstack/react-start";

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

export const startInstance = createStart(() => ({
  requestMiddleware: [i18nRequestMiddleware],
}));
