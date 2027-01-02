import type { Session } from "@ory/client-fetch";
import { createIsomorphicFn } from "@tanstack/react-start";
import { createFrontendApi } from "@/common/lib/ory/frontend";
import { oryErrorInfo } from "@/common/lib/ory/errors";

/**
 * The incoming request's Cookie header when rendering on the server; in the
 * browser, fetch sends cookies itself (`credentials: "include"`). An
 * isomorphic fn (not a bare `import.meta.env.SSR` guard) so the compiler
 * strips the server-only import from the client bundle — otherwise
 * TanStack Start's import-protection warns on every dev-server boot.
 */
const getRequestCookie = createIsomorphicFn()
  .server(() =>
    import("@tanstack/react-start/server").then((m) =>
      m.getRequestHeader("cookie"),
    ),
  )
  .client(() => undefined);

/**
 * What Kratos answered about the browser behind this request. `session` is null
 * whenever `whoami` refuses — but *why* it refused matters: under the
 * `highest_available` AAL policy (docs/ADR012-auth.md § MFA) someone who signed in
 * with a password but still owes a second factor holds a perfectly live aal1
 * session that `whoami` nonetheless 403s, with `session_aal2_required`. That is a
 * step-up, not a sign-in, and this call is the only place that can tell the two
 * apart — so it says which it is, instead of leaving the login page to
 * rediscover it by minting a trial flow (w4/m17).
 */
export type KnownSession = {
  session: Session | null;
  /** A live aal1 session owing its second factor: challenge, don't sign in. */
  aal2Required: boolean;
  /**
   * When the live session expires, as epoch ms (Kratos's `expires_at`), or
   * undefined when there is no session or Kratos omits it. Used to evict a
   * lapsed session from the browser memo the instant it passes, so the app
   * never reports "authenticated" for a session that has actually expired
   * (w3/m80 t004) — the sliding-session config (docs/ADR012-auth.md § Sessions)
   * keeps this moving forward for an active user.
   */
  expiresAt?: number;
};

/**
 * `"unknown"` when the check itself failed (w39/m3): Kratos answered a 5xx or a
 * 429, was unreachable, or stalled. It says nothing about the browser, so it is
 * neither a sign-out nor a session, and a caller that grants or shows anything
 * on it is wrong. A bare string rather than a flag, so a caller cannot read
 * `session` before handling it.
 */
export type SessionState = KnownSession | "unknown";

const SIGNED_OUT: KnownSession = { session: null, aal2Required: false };

/** Kratos's session cookie under the names bex-api reads it by: production's
 * host-only one, then Kratos's default, which a local Kratos on plain HTTP
 * issues. Kratos decides whose it is (scripts/gitops-checks/
 * session-cookie-named-alike-everywhere.sh). */
const SESSION_COOKIE_NAMES = [
  "__Host-ory_kratos_session",
  "ory_kratos_session",
] as const;
const SESSION_COOKIE = new RegExp(
  `(?:^|;)\\s*(?:${SESSION_COOKIE_NAMES.join("|")})=`,
);

/**
 * How long `whoami` may take, and on the server any call about a person's
 * sessions (`kratos-sessions.ts`). Node's fetch waits 300 s on its own, and the
 * pods' liveness probe allows a page 5 s. A browser gets longer, since its own
 * network may be the slow part.
 */
export const SERVER_DEADLINE_MS = 2_500;
const BROWSER_DEADLINE_MS = 10_000;

/**
 * How long a browser-side `whoami` answer is reused before asking Kratos
 * again. The root route's `beforeLoad` calls `fetchSession()` on every
 * navigation *and* every hover-triggered preload (`defaultPreload: "intent"`),
 * so without this memo a mouse pass over the sidebar fires a burst of
 * identical `/sessions/whoami` requests. Auth transitions don't wait out the
 * TTL: login/register/logout call `invalidateSessionCache()` first.
 */
const SESSION_CACHE_TTL_MS = 60_000;

type SessionCacheEntry = {
  at: number;
  state: Promise<SessionState>;
  /** Filled once the promise resolves; drives early eviction on expiry. */
  expiresAt?: number;
};

let sessionCache: SessionCacheEntry | null = null;

/**
 * Drop the memoized browser session so the next `fetchSession()` asks Kratos.
 * Call before `router.invalidate()` whenever the session itself changed
 * (sign-in, sign-up, sign-out) — invalidating the router re-runs the root
 * `beforeLoad`, and that re-run must not be answered from the memo.
 */
export function invalidateSessionCache(): void {
  sessionCache = null;
}

/**
 * Seed the browser memo with the live session the server rendered this
 * document for (w22/m1222/t005). Hydration does not rerun the root
 * `beforeLoad`, so the memo starts empty, and the first in-app navigation
 * after a page load waited for its own `whoami` (0.25 to 0.56 s from a host
 * far from bex) before any route resolved: long enough for a pending
 * skeleton to draw and be held, and the page's reads waited behind it. Only
 * a live session is seeded, and only into an empty memo; it then ages out by
 * the TTL and its own expiry like any answer the browser got itself.
 */
export function primeSessionCache(session: Session | null | undefined): void {
  if (import.meta.env.SSR || session == null || sessionCache !== null) return;
  const expiresAt = sessionTimeMs(session.expires_at);
  sessionCache = {
    at: Date.now(),
    state: Promise.resolve({ session, aal2Required: false, expiresAt }),
    expiresAt,
  };
}

async function fetchSessionUncached(cookie?: string): Promise<SessionState> {
  const onServer = import.meta.env.SSR || cookie !== undefined;
  const sent = cookie ?? (await getRequestCookie());
  // No session cookie is a signed-out browser, whatever state Kratos is in. A
  // browser cannot see its own (HttpOnly) cookie, so there Kratos is asked.
  if (onServer && !SESSION_COOKIE.test(sent ?? "")) return SIGNED_OUT;
  try {
    const session = await createFrontendApi(sent).toSession(undefined, {
      signal: AbortSignal.timeout(
        onServer ? SERVER_DEADLINE_MS : BROWSER_DEADLINE_MS,
      ),
    });
    return {
      session,
      aal2Required: false,
      expiresAt: sessionTimeMs(session.expires_at),
    };
  } catch (err) {
    const status = (err as { response?: Response } | null)?.response?.status;
    if (status === 401) return SIGNED_OUT;
    if (status === 403) {
      const { id } = await oryErrorInfo(err);
      if (id === "session_aal2_required") {
        return { session: null, aal2Required: true };
      }
    }
    return "unknown";
  }
}

/** A Kratos session timestamp (`expires_at`, `authenticated_at`) as epoch ms,
 *  or undefined when absent/unparseable. The Ory SDK types it as a `Date`, but
 *  tolerate an ISO string too for safety. */
export function sessionTimeMs(
  value: Date | string | undefined,
): number | undefined {
  if (!value) return undefined;
  const ms = value instanceof Date ? value.getTime() : Date.parse(value);
  return Number.isNaN(ms) ? undefined : ms;
}

/**
 * Whether the memo can answer for `now`: present, within the dedup TTL, and not
 * already past its own `expires_at`. The expiry check is what stops a session
 * that lapsed mid-TTL from being reported "authenticated" for up to a minute —
 * the next read re-consults Kratos, which 401s, and the auth guard redirects.
 */
function isCacheUsable(now: number): boolean {
  if (!sessionCache) return false;
  if (now - sessionCache.at > SESSION_CACHE_TTL_MS) return false;
  if (sessionCache.expiresAt != null && sessionCache.expiresAt <= now) {
    return false;
  }
  return true;
}

/**
 * The Kratos session behind the current request. Pass `cookie` explicitly from a
 * server route handler, which holds the `Request` itself (`hydra-consent.ts`);
 * omit it and the ambient request's Cookie header is used.
 *
 * In the browser the answer is memoized for a short TTL (and concurrent calls
 * share one in-flight request). Never on the server: module state there
 * outlives a request, so a memo would leak one visitor's session into
 * another's render — every SSR call consults Kratos with the request's own
 * Cookie header. An "unknown" is not memoized, so the next call asks again.
 */
export async function fetchSession(cookie?: string): Promise<SessionState> {
  if (import.meta.env.SSR || cookie !== undefined) {
    return fetchSessionUncached(cookie);
  }
  const now = Date.now();
  if (!isCacheUsable(now)) {
    const entry: SessionCacheEntry = { at: now, state: fetchSessionUncached() };
    // Record the resolved expiry so `isCacheUsable` can evict a lapsed session
    // on the very next read (the fetch never rejects — it resolves "unknown"
    // on failure).
    void entry.state.then((s) => {
      if (s !== "unknown") entry.expiresAt = s.expiresAt;
      else if (sessionCache === entry) sessionCache = null;
    });
    sessionCache = entry;
  }
  return sessionCache!.state;
}

/** A server route's answer when the session check came back "unknown". */
export function sessionUnavailable(): Response {
  return new Response("could not check the session", { status: 503 });
}

/** A server route's answer to a person whose email is not verified, who can use
 * nothing in bex (ADR075 D8). */
export function emailUnverified(): Response {
  return new Response("verify your email address first", { status: 403 });
}
