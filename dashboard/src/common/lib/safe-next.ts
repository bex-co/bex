/**
 * Same-origin normalizer for a login `?next=` (and any Ory `return_to`) target.
 *
 * The login route accepts an arbitrary `next` string. It is fed to Kratos as the
 * flow's `return_to` (Kratos 30x's a browser to it) and to `navigate({ to: "/",
 * href: next })` — and TanStack Router treats an external http(s) `href` as a
 * full-page navigation. So an unchecked `next` is an open redirect to any origin
 * right after a trusted auth endpoint. Every caller must route the raw value
 * through here first.
 *
 * The result is ALWAYS a same-origin, root-relative `pathname+search+hash`
 * (never an origin), or `/` when the input is anything else. Only a value that
 *
 *   - is a non-empty string,
 *   - begins with a single "/" that does not start a protocol-relative ("//")
 *     or backslash-obfuscated ("/\") authority, and
 *   - resolves to *this* origin,
 *
 * survives. That rejects absolute URLs (`https://evil.com`), protocol-relative
 * (`//evil.com`), percent-encoded (`%2f%2fevil.com`, `https:%2f%2f…`), backslash
 * (`/\evil.com`, `\/\/evil.com`), and mixed-case-scheme values — all collapse to
 * `/` — while preserving legitimate internal routes with their query and hash.
 *
 * The leading-slash whitelist runs before the URL parser on purpose: the WHATWG
 * parser normalizes backslashes to forward slashes for special schemes, so
 * `/\evil.com` parses with `evil.com` as its authority — the origin check below
 * would still catch it, but rejecting on the raw string is the clearer guard.
 */
export function safeNext(
  next: string | null | undefined,
  origin: string = defaultOrigin(),
): string {
  const FALLBACK = "/";
  if (typeof next !== "string" || next.length === 0) return FALLBACK;

  // Only a single leading slash that isn't the start of an authority.
  if (next[0] !== "/" || next[1] === "/" || next[1] === "\\") return FALLBACK;

  let base: URL;
  let resolved: URL;
  try {
    base = new URL(origin);
    resolved = new URL(next, base);
  } catch {
    return FALLBACK;
  }
  // Belt and suspenders: a leading-"/" value can still resolve cross-origin
  // under the backslash rule, so require the resolved origin to match.
  if (resolved.origin !== base.origin) return FALLBACK;

  const path = `${resolved.pathname}${resolved.search}${resolved.hash}`;
  // `new URL` collapses dot segments after the guard above ran, so "/.//evil.com"
  // resolves to the path "//evil.com": a protocol-relative authority to anything
  // that uses the result as an href.
  return path.startsWith("//") ? FALLBACK : path;
}

/**
 * Reduce a Kratos `return_to` to the app's own `?next=`.
 *
 * `return_to` is always absolute, and `safeNext` rejects absolute values
 * outright (anything not starting with a single "/" collapses to "/"), so the
 * URL must be reduced to `pathname+search+hash` FIRST and only then re-validated
 * through `safeNext`. Handing it the raw value would silently flatten every deep
 * link to "/".
 */
export function nextFromReturnTo(
  returnTo: string | null | undefined,
  origin: string,
): string | undefined {
  if (!returnTo) return undefined;
  let url: URL;
  try {
    // Parsed WITHOUT a base on purpose. `return_to` is always absolute here
    // (Kratos builds it; so does use-ory-flow), and resolving against a base
    // would launder values that are not: `https:%2f%2fevil.com` throws standalone
    // but base-resolves to a same-origin `/%2f%2fevil.com`, and `//evil.com` /
    // `/\evil.com` base-resolve to evil.com outright. One rule rejects all three.
    url = new URL(returnTo);
  } catch {
    return undefined;
  }
  // Kratos allowlists other origins too (oauth.bex.co) — those are not ours to
  // route, and a client-side navigation could never reach them anyway.
  if (url.origin !== origin) return undefined;
  const relative = safeNext(`${url.pathname}${url.search}${url.hash}`, origin);
  return relative === "/" ? undefined : relative; // "/" is the default — no ?next= noise
}

/** `path` carrying the guarded deep link as `?next=`, left off when it is "/". */
export function withNext(
  path: string,
  next: string | null | undefined,
): string {
  const target = safeNext(next);
  return target === "/" ? path : `${path}?next=${encodeURIComponent(target)}`;
}

/**
 * The current location as a root-relative href (`pathname + search + hash`) —
 * the value handed to a login `?next=` so sign-in returns the user to exactly
 * where they were. Browser-only; empty string on the server (no `window`).
 */
export function currentHref(): string {
  if (typeof window === "undefined") return "";
  const { pathname, search, hash } = window.location;
  return pathname + search + hash;
}

/** This page's address again, with `params` where it does not name them. */
export function currentHrefWith(
  params: Record<string, string | undefined>,
): string {
  const { pathname, search } = window.location;
  const all = new URLSearchParams(search);
  for (const [name, value] of Object.entries(params))
    if (value && !all.has(name)) all.set(name, value);
  return all.size ? `${pathname}?${all}` : pathname;
}

/**
 * The origin to resolve against. In the browser this is the real app origin; on
 * the server (SSR render of the login page) `window` is absent, but a
 * placeholder is safe because only the relative `pathname+search+hash` is ever
 * returned — so the server and client agree, avoiding a hydration mismatch.
 */
function defaultOrigin(): string {
  if (typeof window !== "undefined" && window.location?.origin) {
    return window.location.origin;
  }
  return "http://localhost";
}
