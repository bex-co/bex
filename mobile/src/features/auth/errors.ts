export type AuthFailureCode =
  | "cancelled"
  | "configuration"
  | "discovery"
  /** The person took longer than the server or the app waits. */
  | "expired"
  | "invalid_grant"
  | "invalid_redirect"
  | "invalid_response"
  | "offline"
  | "replay"
  | "storage"
  | "unavailable";

export class AuthFailure extends Error {
  constructor(
    readonly code: AuthFailureCode,
    message = code,
  ) {
    super(message);
    this.name = "AuthFailure";
  }
}

export function authFailureCode(error: unknown): AuthFailureCode {
  if (error instanceof AuthFailure) return error.code;
  if (
    typeof error === "object" &&
    error !== null &&
    "code" in error &&
    error.code === "ERR_NETWORK"
  ) {
    return "offline";
  }
  return "unavailable";
}

/** The failures with advice of their own. The others say to try again. */
const SIGN_IN_FAILURES: Partial<Record<AuthFailureCode, string>> = {
  expired: "auth.signInExpired",
  offline: "auth.signInOffline",
  storage: "auth.signInUnsaved",
};

/** What a sign-in screen says about a failure; null for the person's cancel. */
export function signInFailureKey(error: unknown): string | null {
  const code = authFailureCode(error);
  if (code === "cancelled") return null;
  return SIGN_IN_FAILURES[code] ?? "auth.signInError";
}
