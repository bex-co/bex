import type { PendingOAuthAuthorization, StoredSession } from "./types";
import { AuthFailure, type AuthFailureCode } from "./errors";

type IdTokenClaims = {
  iss?: unknown;
  aud?: unknown;
  azp?: unknown;
  exp?: unknown;
  nonce?: unknown;
  sub?: unknown;
};

function decodeBase64Url(value: string): string {
  const normalized = value.replace(/-/g, "+").replace(/_/g, "/");
  const padded = normalized.padEnd(Math.ceil(normalized.length / 4) * 4, "=");
  const binary = atob(padded);
  const escaped = Array.from(
    binary,
    (character) => `%${character.charCodeAt(0).toString(16).padStart(2, "0")}`,
  ).join("");
  return decodeURIComponent(escaped);
}

/** Answers the subject the ID token names, for the caller to compare. */
export function validateIdTokenCorrelation(
  token: string,
  expected: { issuer: string; clientId: string; nonce: string; now: number },
): string {
  const parts = token.split(".");
  if (parts.length !== 3) throw new AuthFailure("invalid_response");
  let claims: IdTokenClaims;
  try {
    claims = JSON.parse(decodeBase64Url(parts[1])) as IdTokenClaims;
  } catch {
    throw new AuthFailure("invalid_response");
  }
  const audiences = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
  const authorizedPartyIsValid =
    audiences.length === 1 || claims.azp === expected.clientId;
  if (
    claims.iss !== expected.issuer ||
    !audiences.includes(expected.clientId) ||
    !authorizedPartyIsValid ||
    claims.nonce !== expected.nonce ||
    typeof claims.exp !== "number" ||
    claims.exp <= expected.now ||
    typeof claims.sub !== "string" ||
    claims.sub.length === 0
  ) {
    throw new AuthFailure("invalid_response");
  }
  return claims.sub;
}

/** What the dashboard answers with when the person taps Deny. */
export const USER_DENIED_DESCRIPTION = "The user denied the request";

/**
 * Only the person's own Deny is a cancel. bex refuses with the same code for
 * other reasons, such as an email that is not verified, and those need a
 * message: so does a refusal that does not say why. `request_unauthorized` is
 * how Hydra ends a sign-in that took longer than its half an hour.
 */
function refusal(
  error: string | undefined,
  description: string | null | undefined,
): "cancelled" | "expired" | "unavailable" {
  if (error === "request_unauthorized") return "expired";
  return error === "access_denied" && description === USER_DENIED_DESCRIPTION
    ? "cancelled"
    : "unavailable";
}

export function authResponseFailure(
  type: string,
  error?: { code?: string; description?: string } | null,
): "cancelled" | "expired" | "replay" | "unavailable" | null {
  if (type === "success") return null;
  if (type === "cancel" || type === "dismiss") return "cancelled";
  if (error?.code === "state_mismatch") return "replay";
  return refusal(error?.code, error?.description);
}

export function parseStoredSession(
  raw: unknown,
  expected: { issuer: string; clientId: string },
): StoredSession | null {
  if (typeof raw !== "object" || raw === null) return null;
  const session = raw as Partial<StoredSession>;
  if (
    session.version !== 1 ||
    session.issuer !== expected.issuer ||
    session.clientId !== expected.clientId ||
    typeof session.sessionId !== "string" ||
    session.sessionId.length < 16 ||
    typeof session.subject !== "string" ||
    session.subject.length === 0 ||
    typeof session.accessToken !== "string" ||
    session.accessToken.length === 0 ||
    typeof session.refreshToken !== "string" ||
    session.refreshToken.length === 0 ||
    typeof session.expiresAt !== "number" ||
    !Number.isFinite(session.expiresAt) ||
    typeof session.scope !== "string"
  ) {
    return null;
  }
  return session as StoredSession;
}

export function parsePendingOAuthAuthorization(
  raw: unknown,
  expected: { issuer: string; clientId: string; redirectUri: string },
): PendingOAuthAuthorization | null {
  if (typeof raw !== "object" || raw === null) return null;
  const pending = raw as Partial<PendingOAuthAuthorization>;
  if (
    pending.version !== 1 ||
    pending.issuer !== expected.issuer ||
    pending.clientId !== expected.clientId ||
    pending.redirectUri !== expected.redirectUri ||
    typeof pending.state !== "string" ||
    pending.state.length < 16 ||
    typeof pending.codeVerifier !== "string" ||
    pending.codeVerifier.length < 43 ||
    typeof pending.nonce !== "string" ||
    pending.nonce.length < 16 ||
    typeof pending.createdAt !== "number" ||
    !Number.isFinite(pending.createdAt)
  ) {
    return null;
  }
  return pending as PendingOAuthAuthorization;
}

export function isExactAuthRedirect(url: string, redirectUri: string): boolean {
  return url === redirectUri || url.startsWith(`${redirectUri}?`);
}

export type PendingOAuthCallbackResult =
  | { ok: true; code: string }
  | {
      ok: false;
      failure: AuthFailureCode;
      consumePending: boolean;
    };

export function validatePendingOAuthCallback(
  redirectUrl: string,
  pending: PendingOAuthAuthorization,
  now: number,
  maxAgeMs: number,
): PendingOAuthCallbackResult {
  if (!isExactAuthRedirect(redirectUrl, pending.redirectUri)) {
    return {
      ok: false,
      failure: "invalid_redirect",
      consumePending: false,
    };
  }
  const expired = pending.createdAt > now || now - pending.createdAt > maxAgeMs;
  const callback = new URL(redirectUrl);
  const returnedState = callback.searchParams.get("state");
  if (!returnedState || returnedState !== pending.state) {
    return { ok: false, failure: "replay", consumePending: expired };
  }
  if (expired) return { ok: false, failure: "expired", consumePending: true };
  const oauthError = callback.searchParams.get("error");
  if (oauthError) {
    return {
      ok: false,
      failure: refusal(
        oauthError,
        callback.searchParams.get("error_description"),
      ),
      consumePending: true,
    };
  }
  const code = callback.searchParams.get("code");
  if (!code) return { ok: false, failure: "replay", consumePending: true };
  return { ok: true, code };
}
