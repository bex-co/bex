import { getGlobalStartContext } from "@tanstack/react-start";

/**
 * A document's script nonce: 16 random bytes (CSP asks for at least 128 bits
 * that no one can guess), base64. Every SSR document gets a new one
 * (`src/start.ts`).
 */
export function createCspNonce(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return btoa(String.fromCharCode(...bytes));
}

/**
 * The nonce the current SSR document's scripts carry, for the router's
 * `ssr.nonce`. Undefined on the client, where the router reads it back from
 * the document, and outside a document request (a server function, or a
 * redirect resolved after the request middleware), which renders no script.
 */
export function documentCspNonce(): string | undefined {
  try {
    const context = getGlobalStartContext() as
      { cspNonce?: unknown } | undefined;
    return typeof context?.cspNonce === "string" ? context.cspNonce : undefined;
  } catch {
    return undefined;
  }
}
