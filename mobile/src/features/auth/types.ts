import type { DiscoveryDocument } from "expo-auth-session";

export type StoredSession = {
  version: 1;
  sessionId: string;
  subject: string;
  issuer: string;
  clientId: string;
  accessToken: string;
  refreshToken: string;
  expiresAt: number;
  scope: string;
};

export type OAuthTokenSet = {
  subject: string;
  accessToken: string;
  refreshToken: string;
  expiresAt: number;
  scope: string;
};

/** What ends a grant at the server. Either token ends all of it. */
export type RevocableGrant = {
  accessToken?: string;
  refreshToken?: string;
  /** When the access token ends. Unknown counts as not yet. */
  expiresAt?: number;
};

/**
 * Short-lived PKCE material needed to finish a browser authorization after the
 * OS recreates the app. It is sensitive even though it is not a token, so the
 * production implementation stores it only in the device-bound secure store.
 */
export type PendingOAuthAuthorization = {
  version: 1;
  issuer: string;
  clientId: string;
  redirectUri: string;
  state: string;
  codeVerifier: string;
  nonce: string;
  createdAt: number;
};

export type AuthState =
  | { status: "loading" }
  /**
   * `unrevoked`: a Log out did not reach the server, which may still accept its
   * tokens. `unsaved`: nobody logged out, but the phone could not keep them.
   */
  | { status: "signedOut"; unrevoked?: boolean; unsaved?: boolean }
  /**
   * The session waits for a refresh that got no answer. `open`: the one whose
   * pages stay, covered, until then; null at a start, which has shown none.
   */
  | { status: "expired"; open: StoredSession | null }
  | { status: "signedIn"; session: StoredSession };

/**
 * Whose pages are mounted, also while the session is closed. It names them, and
 * is no evidence that anything may be read or sent.
 */
export function openSession(state: AuthState): StoredSession | null {
  if (state.status === "signedIn") return state.session;
  return state.status === "expired" ? state.open : null;
}

/** Rejects with `storage`, and then holds no session any more. */
export interface AuthStorage {
  load(): Promise<StoredSession | null>;
  /** A store that refuses is asked again while the session is `wanted`. */
  save(session: StoredSession, wanted?: () => boolean): Promise<void>;
  clear(): Promise<void>;
}

export interface PendingOAuthStorage {
  load(): Promise<PendingOAuthAuthorization | null>;
  save(value: PendingOAuthAuthorization): Promise<void>;
  clear(): Promise<void>;
}

/** Public provider metadata only. The reader validates what `load` returns. */
export interface DiscoveryStorage {
  load(): Promise<DiscoveryDocument | null>;
  save(value: DiscoveryDocument): Promise<void>;
}

/**
 * Whether the next sign-in asks which account to use. Log out ends the app's
 * own session and leaves the browser's, so the sign-in after it would offer the
 * previous account's Approve at once. No method rejects: a mark that cannot be
 * kept must not stop a sign-in or a sign-out.
 */
export interface AccountChoice {
  needed(): Promise<boolean>;
  mark(): Promise<void>;
  clear(): Promise<void>;
}

export interface OAuthTransport {
  /** `chooseAccount` asks the browser for a choice of account first. */
  authorize(options?: { chooseAccount?: boolean }): Promise<OAuthTokenSet>;
  completeAuthorization(redirectUrl: string): Promise<OAuthTokenSet>;
  /**
   * `onReplaced` gets the refresh token that the server takes from now on, as
   * soon as it came: before anyone has said whose it is, and also when it came
   * after this call had failed.
   */
  refresh(
    refreshToken: string,
    onReplaced: (refreshToken: string) => void,
  ): Promise<OAuthTokenSet>;
  /**
   * Resolves when the server has ended the grant. Rejects with `offline` or
   * `unavailable` when asking again can help.
   */
  revoke(grant: RevocableGrant): Promise<void>;
  /**
   * Drops any memoized callback completion, and what `releaseRotation` does.
   * Called on every terminal session boundary (sign-out, forced account
   * clear, a sign-in that could not be stored) so a replayed deep link cannot
   * resurrect the previous login's token set. A pending authorization stays: a
   * refused session must not cancel the sign-in that replaces it. Optional, as
   * the next two are, so test fakes stay minimal.
   */
  reset?(): RevocableGrant | undefined;
  /**
   * Gives up the rotation of a session that ended or was replaced, one still
   * being answered included. Returns the grant it held, for the caller to
   * revoke.
   */
  releaseRotation?(): RevocableGrant | undefined;
  /**
   * Clears the pending authorization, and one still being prepared never opens
   * the browser. For a Log out, which `reset` alone does not mean.
   */
  forgetAuthorization?(): Promise<void>;
}

/** What outlives the screens of a session and has to end with it. */
export interface SessionCleanup {
  /** Removes what the phone stored for a session; null when it holds none. */
  clearLocal(session: StoredSession | null): Promise<void>;
  /**
   * Stops the alerts the session registered; for null, any that a session the
   * phone no longer holds left behind. `accessToken` is one the server may
   * still accept, or null. Resolves when the server answered or its time was
   * up, so the caller can then revoke that token.
   */
  release(
    session: StoredSession | null,
    accessToken: string | null,
  ): Promise<void>;
}
