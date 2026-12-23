import {
  ApolloClient,
  ApolloLink,
  HttpLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { BatchHttpLink } from "@apollo/client/link/batch-http";
import { config } from "@/config/config";
import { apolloCacheConfig } from "./cache";
import { apolloDefaultOptions } from "./default-options";
import { createRetryLink } from "./retry-link";
import { bypassesBatch } from "./batch-split";
import { logServerError } from "@/common/lib/server-log";
import { UnavailableError } from "@/common/lib/unavailable-error";

import { getRequestHeader } from "@tanstack/react-start/server";

// Stateless and shared across the per-request SSR clients — one instance, not
// one per render.
const retryLink = createRetryLink();

/** DEV-only: verbose operation + variable dump. Never enable in production. */
const loggingLink = new ApolloLink((operation, forward) => {
  const start = Date.now();
  console.log(`[Apollo SSR] ${operation.operationName} →`, operation.variables);
  return new Observable((observer) => {
    const sub = forward(operation).subscribe({
      next: (result) => {
        console.log(
          `[Apollo SSR] ${operation.operationName} ← ${Date.now() - start}ms`,
          result.errors ?? "ok",
        );
        observer.next(result);
      },
      error: (err) => {
        console.log(`[Apollo SSR] ${operation.operationName} ✗`, err);
        observer.error(err);
      },
      complete: () => observer.complete(),
    });
    return () => sub.unsubscribe();
  });
});

/**
 * Prod (and DEV): transport failures only — operation name + error message,
 * never variables/cookies (w4/m88). GraphQL result.errors still ride the
 * normal SSR error page path via reportRouteError.
 */
const errorOnlyLink = new ApolloLink((operation, forward) => {
  return new Observable((observer) => {
    const sub = forward(operation).subscribe({
      next: (result) => observer.next(result),
      error: (err) => {
        const name = operation.operationName || "anonymous";
        const detail =
          err instanceof Error && err.message
            ? err.message
            : "apollo_ssr_transport_error";
        logServerError({
          msg: `apollo_ssr ${name}: ${detail}`,
          status: 502,
        });
        observer.error(err);
      },
      complete: () => observer.complete(),
    });
    return () => sub.unsubscribe();
  });
});

/** The browser request's headers an SSR query carries to bex-api. */
const FORWARDED_HEADERS = [
  ["cookie", "Cookie"],
  ["user-agent", "User-Agent"],
  ["true-client-ip", "True-Client-IP"],
] as const;

/**
 * What an SSR query tells bex-api about the browser request it renders: the
 * Cookie, so the ory_kratos_session cookie reaches Kratos whoami and
 * authenticated SSR queries return real data on first paint
 * (docs/ADR012-auth.md), and where the person is (w9/m450), so an audit row an
 * SSR query causes names their client and not the dashboard pod: the
 * User-Agent, and the True-Client-IP bex's edge set on this request. bex-api
 * believes that header only from a trusted proxy, which the dashboard pod is.
 * An absent header is omitted: no cookie is an unauthenticated request.
 */
export function ssrForwardedHeaders(
  header: (name: string) => string | undefined,
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [incoming, outgoing] of FORWARDED_HEADERS) {
    const value = header(incoming);
    if (value) out[outgoing] = value;
  }
  return out;
}

/**
 * How long one document may wait on bex-api, over all its reads (w39/m3).
 * Measured on production on 2026-12-22: of 32,761 GraphQL requests in five
 * days 8 took over 5 s and 2 over 10 s, and the slowest read a loader makes,
 * Usage, always answered within 5 s (6 s with the network, from outside the
 * cluster). bex-api's own budgets (25 s and up) are for a caller that shows
 * progress; here the browser shows nothing until the document answers.
 */
const DOCUMENT_DEADLINE_MS = 8_000;

/**
 * A `fetch` whose requests all end at one deadline, counted from its creation.
 * The deadline rides here and not in an operation's context, where a signal
 * would take the read out of its batch (`bypassesBatch`).
 */
function fetchWithDeadline(ms: number): typeof fetch {
  const deadline = new AbortController();
  setTimeout(
    () => deadline.abort(new UnavailableError(`bex-api over ${ms}ms`)),
    ms,
  ).unref();
  return (input, init) =>
    fetch(input, {
      ...init,
      signal: init?.signal
        ? AbortSignal.any([init.signal, deadline.signal])
        : deadline.signal,
    });
}

/**
 * One HTTP request for the reads a loader starts together. bex-api admits and
 * authenticates each request once, a Kratos whoami and a rate-limit row lock
 * apiece, so the overview's five parallel reads cost one of each instead of
 * five (w36/m1147). The reads that go alone in the browser go alone here too
 * (`bypassesBatch`).
 */
function createTerminatingLink() {
  const options: HttpLink.Options = {
    uri: config.ssrApiUrl,
    fetch: fetchWithDeadline(DOCUMENT_DEADLINE_MS),
    headers: ssrForwardedHeaders((name) => getRequestHeader(name)),
  };
  return ApolloLink.split(
    bypassesBatch,
    new HttpLink(options),
    new BatchHttpLink({
      ...options,
      batchMax: 32,
      // The shortest wait there is: it gathers what the same task enqueues (a
      // loader's `Promise.all`) and holds a lone read no longer than a turn.
      // Not 0, which Apollo reads as its 10ms default (`batchInterval || 10`);
      // Node runs every timer under 1ms at 1ms anyway.
      batchInterval: 1,
    }),
  );
}

/** Create an Apollo client for server-side rendering, one per document. */
export function createApolloSsrClient() {
  // Retry transient read failures (w1/m52 t003) on the SSR side too, so a
  // page rendered mid-roll dehydrates data instead of a stranded error state.
  const links = [errorOnlyLink, retryLink, createTerminatingLink()];
  return new ApolloClient({
    ssrMode: true,
    link: ApolloLink.from(
      import.meta.env.DEV ? [loggingLink, ...links] : links,
    ),
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
}
