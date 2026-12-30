import {
  AuthRequest,
  CodeChallengeMethod,
  ResponseType,
  exchangeCodeAsync,
  fetchDiscoveryAsync,
  fetchUserInfoAsync,
  refreshAsync,
  type DiscoveryDocument,
  type TokenResponse,
} from "expo-auth-session";
import { getRandomBytes } from "expo-crypto";
import { request } from "@/common/request";
import { RequestTimeoutError, withinTimeLimit } from "@/common/time-limit";
import authorizeRequest from "./authorize-request.json";
import { AuthFailure, authFailureCode } from "./errors";
import { mobileConfig, type MobileConfig } from "./config";
import {
  SecureDiscoveryStorage,
  SecurePendingOAuthStorage,
} from "./secure-storage";
import {
  authResponseFailure,
  isExactAuthRedirect,
  validateIdTokenCorrelation,
  validatePendingOAuthCallback,
} from "./session-validation";
import type {
  DiscoveryStorage,
  OAuthTokenSet,
  OAuthTransport,
  PendingOAuthAuthorization,
  PendingOAuthStorage,
  RevocableGrant,
} from "./types";

/**
 * How long the answer of a sign-in is taken. Hydra ends one half an hour after
 * the browser asked for it (`ttl.login_consent_request`, the default), which a
 * browser that opens for the first time does a few minutes after the app.
 */
const AUTHORIZATION_MAX_AGE_MS = 35 * 60 * 1000;
const REVOKE_LIMIT_MS = 8_000;
/** Refusals that both observers of a callback report: a replay would hide them. */
const FINAL_REFUSALS = ["cancelled", "expired"];
/** How long a callback's second observer still gets the first one's answer. */
const CONVERGENCE_MS = 30_000;

// authorize-request.json holds what the app asks Hydra for beyond the protocol's
// own parameters. scripts/auth-oauth21-e2e.sh sends the same file's request to a
// real Hydra, so a parameter Hydra refuses fails there and not on a phone.
//
// OAuth scopes requested at authorize + refresh. `openid`/`offline_access` cover
// identity and refresh; `bex.read`/`bex.write` are the granular API capabilities
// bex-api mandates for every human OAuth token (docs/ADR012 §7, closed vocab
// bex.read/write/sensitive). Without them the bex-mobile token authenticates but
// every read (e.g. workspaces) fails the capability gate with insufficient_scope,
// which surfaces as the "Workspace unavailable" screen. The bex-mobile Hydra
// client is provisioned to grant exactly these (scripts/ops/auth-bootstrap-client.sh).
// Supervision is read + operate only; bex.sensitive is intentionally not requested.
const OAUTH_SCOPES = authorizeRequest.scopes;

function randomHex(bytes = 24): string {
  return Array.from(getRandomBytes(bytes), (value) =>
    value.toString(16).padStart(2, "0"),
  ).join("");
}

function endpointOrigin(endpoint: string | undefined): string | null {
  if (!endpoint) return null;
  try {
    return new URL(endpoint).origin;
  } catch {
    return null;
  }
}

export function validateDiscovery(
  discovery: DiscoveryDocument,
  config: MobileConfig,
): void {
  const metadata = discovery.discoveryDocument;
  const endpoints = [
    discovery.authorizationEndpoint,
    discovery.tokenEndpoint,
    discovery.userInfoEndpoint,
  ];
  if (
    metadata?.issuer !== config.oauthIssuer ||
    endpoints.some(
      (endpoint) => endpointOrigin(endpoint) !== config.oauthIssuer,
    ) ||
    !discovery.authorizationEndpoint ||
    !discovery.tokenEndpoint ||
    !discovery.userInfoEndpoint ||
    // Optional: a document stored by an earlier version does not name it.
    (discovery.revocationEndpoint !== undefined &&
      endpointOrigin(discovery.revocationEndpoint) !== config.oauthIssuer) ||
    !metadata.code_challenge_methods_supported?.includes(
      CodeChallengeMethod.S256,
    )
  ) {
    throw new AuthFailure("discovery");
  }
}

function grantOf(token: TokenResponse): RevocableGrant {
  const { accessToken, refreshToken, issuedAt, expiresIn } = token;
  return {
    accessToken,
    refreshToken,
    expiresAt: expiresIn && (issuedAt + expiresIn) * 1000,
  };
}

function normalizeTokenResponse(
  response: TokenResponse,
  subject: string,
  previousRefreshToken?: string,
): OAuthTokenSet {
  const refreshToken = response.refreshToken ?? previousRefreshToken;
  if (
    !response.accessToken ||
    !refreshToken ||
    !response.expiresIn ||
    response.expiresIn <= 0 ||
    !subject
  ) {
    throw new AuthFailure("invalid_response");
  }
  return {
    subject,
    accessToken: response.accessToken,
    refreshToken,
    expiresAt: (response.issuedAt + response.expiresIn) * 1000,
    scope: response.scope ?? "",
  };
}

function oauthErrorCode(error: unknown): string | undefined {
  if (typeof error !== "object" || error === null) return undefined;
  const record = error as Record<string, unknown>;
  for (const key of ["code", "error", "errorCode"] as const) {
    if (typeof record[key] === "string") return record[key];
  }
  return undefined;
}

// RFC 6749 §5.2. Any other failure of the token endpoint says nothing about the
// refresh token: a wrong address, a proxy or a lost connection answered.
const TOKEN_ERRORS = new Set([
  "invalid_request",
  "invalid_client",
  "invalid_grant",
  "unauthorized_client",
  "unsupported_grant_type",
  "invalid_scope",
]);

/** Null when the endpoint gave neither a token nor an OAuth error. */
function tokenRefusal(error: unknown): "invalid_grant" | "unavailable" | null {
  const code = oauthErrorCode(error);
  if (!code || !TOKEN_ERRORS.has(code)) return null;
  return code === "invalid_grant" ? code : "unavailable";
}

/**
 * Waits for a token request up to the limit. Its tokens are real whenever they
 * come, so an answer after the limit goes to `onLate`.
 */
async function answeredInTime(
  request: Promise<TokenResponse>,
  onLate: (token: TokenResponse) => void,
): Promise<TokenResponse> {
  try {
    return await withinTimeLimit(() => request);
  } catch (error) {
    if (error instanceof RequestTimeoutError)
      request.then(
        (token) => token.accessToken && onLate(token),
        () => undefined,
      );
    throw error;
  }
}

/** What became of one callback. */
type Completion = {
  result: Promise<OAuthTokenSet>;
  /** The refresh token it was answered with. */
  refreshToken?: string;
  /** When that answer is no longer given. */
  endsAt: number;
};

export class ExpoOAuthTransport implements OAuthTransport {
  /** The document the issuer served to this process, never the stored one. */
  private fetched?: Promise<DiscoveryDocument>;
  /** A rotation whose subject UserInfo has not confirmed yet. */
  private unconfirmed?: { replaces: string; token: TokenResponse };
  /** The refresh token whose replacement the session still waits for. */
  private replacing?: string;
  /** Session ends so far. A rotation from before the last one is not kept. */
  private resets = 0;
  /** Log outs so far. An authorization begun before the last one is not opened. */
  private signOuts = 0;
  /** The code of this authorization was sent. */
  private redeemed = false;
  /** The callbacks of this authorization, by what makes two of them one. */
  private completions = new Map<string, Completion>();

  constructor(
    private readonly config = mobileConfig,
    private readonly pendingStorage: PendingOAuthStorage = new SecurePendingOAuthStorage(),
    private readonly discoveryStorage: DiscoveryStorage = new SecureDiscoveryStorage(),
    private readonly now: () => number = Date.now,
  ) {}

  private fetchDiscovery(): Promise<DiscoveryDocument> {
    const request = withinTimeLimit(() =>
      fetchDiscoveryAsync(this.config.oauthIssuer),
    )
      .then((value) => {
        validateDiscovery(value, this.config);
        void this.discoveryStorage.save(value).catch(() => undefined);
        return value;
      })
      .catch((error: unknown) => {
        if (this.fetched === request) this.fetched = undefined;
        throw error instanceof AuthFailure ? error : new AuthFailure("offline");
      });
    this.fetched = request;
    return request;
  }

  private async storedDiscovery(): Promise<DiscoveryDocument | null> {
    try {
      const stored = await this.discoveryStorage.load();
      if (stored) validateDiscovery(stored, this.config);
      return stored;
    } catch {
      return null;
    }
  }

  /**
   * What a refresh starts with: the document from the last launch, while the
   * current one is fetched beside it. Sign-in never uses the stored one.
   */
  private async knownDiscovery(): Promise<DiscoveryDocument> {
    if (this.fetched) return this.fetched;
    const stored = await this.storedDiscovery();
    const fetching = this.fetched ?? this.fetchDiscovery();
    if (!stored) return fetching;
    fetching.catch(() => undefined);
    return stored;
  }

  private async newerDiscovery(
    used: DiscoveryDocument,
  ): Promise<DiscoveryDocument> {
    const fetched = await this.fetched?.catch(() => undefined);
    return fetched && fetched !== used ? fetched : this.fetchDiscovery();
  }

  private async subjectFor(
    response: Pick<TokenResponse, "accessToken">,
    discovery: DiscoveryDocument,
  ): Promise<string> {
    const userInfo = await withinTimeLimit(() =>
      fetchUserInfoAsync(response, discovery),
    );
    if (typeof userInfo.sub !== "string" || userInfo.sub.length === 0) {
      throw new AuthFailure("invalid_response");
    }
    return userInfo.sub;
  }

  async authorize({
    chooseAccount = false,
  }: { chooseAccount?: boolean } = {}): Promise<OAuthTokenSet> {
    const signOuts = this.signOuts;
    const discovery = await this.fetchDiscovery();
    const nonce = randomHex();
    const state = randomHex();
    const request = new AuthRequest({
      clientId: this.config.oauthClientId,
      redirectUri: this.config.oauthRedirectUri,
      responseType: ResponseType.Code,
      scopes: OAUTH_SCOPES,
      usePKCE: true,
      codeChallengeMethod: CodeChallengeMethod.S256,
      state,
      extraParams: {
        nonce,
        audience: this.config.oauthAudience,
        // screen_hint is read by the consent page, which offers the choice and
        // signs the browser out for another account. Not OIDC's
        // prompt=select_account: Hydra refuses that value, and ignores a
        // parameter it does not know.
        ...(chooseAccount ? authorizeRequest.chooseAccount : {}),
      },
    });
    const authorizationUrl = await request.makeAuthUrlAsync(discovery);
    if (!request.codeVerifier) throw new AuthFailure("unavailable");
    const pending: PendingOAuthAuthorization = {
      version: 1,
      issuer: this.config.oauthIssuer,
      clientId: this.config.oauthClientId,
      redirectUri: this.config.oauthRedirectUri,
      state: request.state,
      codeVerifier: request.codeVerifier,
      nonce,
      createdAt: this.now(),
    };
    this.completions.clear();
    this.redeemed = false;
    await this.pendingStorage.save(pending);
    if (this.signOuts !== signOuts) {
      await this.clearPendingIfStateMatches(request.state);
      throw new AuthFailure("cancelled");
    }

    let result: Awaited<ReturnType<AuthRequest["promptAsync"]>>;
    try {
      result = await request.promptAsync(discovery, {
        url: authorizationUrl,
        // Android: the page lies over the app, which is seen again only once the
        // page is closed (modules/bex-launcher). In a task of its own it stays,
        // and the next sign-in shows that old page, whose answer is refused.
        createTask: false,
      });
    } catch (error) {
      await this.clearPendingIfStateMatches(request.state);
      throw error;
    }
    const resultFailure = authResponseFailure(
      result.type,
      "error" in result ? result.error : undefined,
    );
    // Android: the app is in front again, and no more is known. The page may be
    // closed, or be the small window that Chrome's Minimize makes of it, whose
    // answer still comes by its link. Until then the next sign-in, a Log out or
    // the time above ends this one.
    if (result.type === "dismiss") throw new AuthFailure("cancelled");
    if (resultFailure) {
      const refuse = async () => {
        await this.clearPendingIfStateMatches(request.state);
        throw new AuthFailure(resultFailure);
      };
      return "url" in result && FINAL_REFUSALS.includes(resultFailure)
        ? this.converge(result.url, refuse)
        : refuse();
    }
    if (result.type !== "success") {
      await this.clearPendingIfStateMatches(request.state);
      throw new AuthFailure("unavailable");
    }
    return this.completeAuthorization(result.url);
  }

  /**
   * Converges the two observers of one native callback (the active AuthSession
   * and the Expo Router deep link) onto ONE code exchange — the second observer
   * must not re-run exchangeRedirect, because an authorization server may revoke
   * the tokens of a code it sees twice. They are one callback when state and
   * code agree: the observers may differ in other parameters and their order.
   * A failed attempt leaves the memo, and an unrelated callback has an entry of
   * its own, so neither replaces an exchange in progress. The person's own Deny
   * stays, and so does a sign-in that took too long. The memo is
   * authorization-scoped, NOT session-scoped: authorize() clears it at the
   * start of a new login and reset() clears it at every terminal session
   * boundary (sign-out, forced clear), so a replayed deep link after logout
   * cannot resurrect the old token set (round-11 #10) — it falls through to
   * exchangeRedirect, whose pending-state/PKCE checks reject it. Tokens are
   * answered for CONVERGENCE_MS after they came, and no longer once refresh()
   * replaces them: the session has newer ones by then.
   */
  completeAuthorization(redirectUrl: string): Promise<OAuthTokenSet> {
    // Another address never shares the result of the right one.
    if (!isExactAuthRedirect(redirectUrl, this.config.oauthRedirectUri)) {
      return Promise.reject(new AuthFailure("invalid_redirect"));
    }
    return this.converge(redirectUrl, () => this.exchangeRedirect(redirectUrl));
  }

  private converge(
    redirectUrl: string,
    complete: () => Promise<OAuthTokenSet>,
  ): Promise<OAuthTokenSet> {
    const query = new URL(redirectUrl).searchParams;
    const callback = JSON.stringify(
      ["state", "code", "error"].map((name) => query.get(name)),
    );
    const known = this.completions.get(callback);
    if (known && this.now() < known.endsAt) return known.result;
    const completion: Completion = { result: complete(), endsAt: Infinity };
    this.completions.set(callback, completion);
    completion.result.then(
      ({ refreshToken }) => {
        completion.refreshToken = refreshToken;
        completion.endsAt = this.now() + CONVERGENCE_MS;
      },
      (error: unknown) => {
        if (
          !FINAL_REFUSALS.includes(authFailureCode(error)) &&
          this.completions.get(callback) === completion
        )
          this.completions.delete(callback);
      },
    );
    return completion.result;
  }

  /** OAuthTransport.reset — see the interface doc. */
  reset(): RevocableGrant | undefined {
    this.completions.clear();
    return this.releaseRotation();
  }

  releaseRotation(): RevocableGrant | undefined {
    const held = this.unconfirmed?.token;
    this.resets += 1;
    this.unconfirmed = undefined;
    return held && grantOf(held);
  }

  async forgetAuthorization(): Promise<void> {
    this.signOuts += 1;
    await this.pendingStorage.clear().catch(() => undefined);
  }

  private async exchangeRedirect(redirectUrl: string): Promise<OAuthTokenSet> {
    const pending = await this.pendingStorage.load();
    if (!pending) throw new AuthFailure("replay");
    const callback = validatePendingOAuthCallback(
      redirectUrl,
      pending,
      this.now(),
      AUTHORIZATION_MAX_AGE_MS,
    );
    if (!callback.ok) {
      // A mismatched deep link must not destroy a legitimate request. Expired,
      // malformed-but-bound, and provider-error callbacks are terminal.
      if (callback.consumePending) {
        await this.pendingStorage.clear().catch(() => undefined);
      }
      throw new AuthFailure(callback.failure);
    }
    const code = callback.code;

    const discovery = await (this.fetched ?? this.fetchDiscovery());
    // A code is single-use, so its record goes before the code is sent: from
    // here on, no other observer and no later launch can send it again.
    if (this.redeemed) throw new AuthFailure("replay");
    this.redeemed = true;
    await this.pendingStorage.clear().catch(() => undefined);
    let token: TokenResponse;
    try {
      token = await answeredInTime(
        exchangeCodeAsync(
          {
            clientId: this.config.oauthClientId,
            code,
            redirectUri: this.config.oauthRedirectUri,
            extraParams: { code_verifier: pending.codeVerifier },
          },
          discovery,
        ),
        // The sign-in has failed by then.
        (late) => this.discard(late),
      );
    } catch (error) {
      const refusal = tokenRefusal(error);
      throw new AuthFailure(
        refusal === "invalid_grant" ? "replay" : (refusal ?? "offline"),
      );
    }
    try {
      if (!token.idToken) throw new AuthFailure("invalid_response");
      const expected = validateIdTokenCorrelation(token.idToken, {
        issuer: this.config.oauthIssuer,
        clientId: this.config.oauthClientId,
        nonce: pending.nonce,
        now: Math.floor(this.now() / 1000),
      });
      const subject = await this.subjectOfSignIn(token, discovery);
      // OpenID Connect Core 1.0 §5.3.2.
      if (subject !== expected) throw new AuthFailure("invalid_response");
      return normalizeTokenResponse(token, subject);
    } catch (error) {
      this.discard(token);
      throw error;
    }
  }

  /**
   * Asked once more when the answer broke off. The code is spent, so without
   * one the person has to sign in again.
   */
  private async subjectOfSignIn(
    token: TokenResponse,
    discovery: DiscoveryDocument,
  ): Promise<string> {
    for (let again = true; ; again = false) {
      try {
        return await this.subjectFor(token, discovery);
      } catch (error) {
        if (error instanceof AuthFailure) throw error;
        if (!again || error instanceof RequestTimeoutError)
          throw new AuthFailure("offline");
      }
    }
  }

  private async clearPendingIfStateMatches(state: string): Promise<void> {
    const pending = await this.pendingStorage.load().catch(() => null);
    if (pending?.state === state) {
      await this.pendingStorage.clear().catch(() => undefined);
    }
  }

  async refresh(
    refreshToken: string,
    onReplaced: (refreshToken: string) => void,
  ): Promise<OAuthTokenSet> {
    // Only its own callback: a sign-in that replaces this session may be going on.
    for (const [callback, completion] of this.completions)
      if (completion.refreshToken === refreshToken)
        this.completions.delete(callback);
    const resets = this.resets;
    this.replacing = refreshToken;
    const discovery = await this.knownDiscovery();
    if (this.resets !== resets) throw new AuthFailure("unavailable");
    const token = await this.rotate(refreshToken, discovery, onReplaced);
    if (this.resets !== resets) {
      // The session ended meanwhile.
      if (this.unconfirmed?.token === token) this.unconfirmed = undefined;
      this.discard(token);
      throw new AuthFailure("unavailable");
    }
    const subject = await this.confirmSubject(token, discovery);
    const tokens = normalizeTokenResponse(token, subject, refreshToken);
    if (this.unconfirmed?.token === token) this.unconfirmed = undefined;
    if (this.replacing === refreshToken) this.replacing = undefined;
    return tokens;
  }

  /**
   * Spends the refresh token once. A rotation that UserInfo could not confirm
   * is kept, so a later attempt asks UserInfo again instead of presenting a
   * token Hydra has already replaced. Its refresh token goes to `onReplaced`,
   * for an app that ends before that attempt.
   */
  private async rotate(
    refreshToken: string,
    discovery: DiscoveryDocument,
    onReplaced: (refreshToken: string) => void,
  ): Promise<TokenResponse> {
    const held =
      this.unconfirmed?.replaces === refreshToken
        ? this.unconfirmed.token
        : undefined;
    if (
      held?.expiresIn &&
      (held.issuedAt + held.expiresIn) * 1000 > this.now() + 30_000
    ) {
      return held;
    }
    const newest = held?.refreshToken ?? refreshToken;
    const { resets, unconfirmed } = this;
    const keep = (token: TokenResponse) => {
      this.unconfirmed = { replaces: refreshToken, token };
      if (token.refreshToken) onReplaced(token.refreshToken);
    };
    // It has replaced the refresh token all the same, so the next attempt takes
    // it up, unless another one was answered meanwhile.
    const keepLate = (late: TokenResponse) => {
      if (this.resets !== resets) this.discard(late);
      else if (
        this.replacing === refreshToken &&
        this.unconfirmed === unconfirmed
      )
        keep(late);
    };
    let token = await this.requestRotation(newest, discovery, keepLate);
    if (!token) {
      const newer = await this.newerDiscovery(discovery);
      if (newer.tokenEndpoint !== discovery.tokenEndpoint) {
        token = await this.requestRotation(newest, newer, keepLate);
      }
    }
    if (!token) throw new AuthFailure("offline");
    keep(token);
    return token;
  }

  /** Null when the endpoint gave neither a token nor an OAuth error. */
  private async requestRotation(
    refreshToken: string,
    discovery: DiscoveryDocument,
    onLate: (token: TokenResponse) => void,
  ): Promise<TokenResponse | null> {
    try {
      const token = await answeredInTime(
        refreshAsync(
          {
            clientId: this.config.oauthClientId,
            refreshToken,
            scopes: OAUTH_SCOPES,
          },
          discovery,
        ),
        onLate,
      );
      return token.accessToken ? token : null;
    } catch (error) {
      // Silence says nothing about the document: a newer one is no help.
      if (error instanceof RequestTimeoutError)
        throw new AuthFailure("offline");
      const refusal = tokenRefusal(error);
      if (!refusal) return null;
      throw new AuthFailure(refusal);
    }
  }

  private async confirmSubject(
    token: TokenResponse,
    discovery: DiscoveryDocument,
  ): Promise<string> {
    try {
      return await this.subjectFor(token, discovery);
    } catch (error) {
      if (error instanceof RequestTimeoutError)
        throw new AuthFailure("offline");
      try {
        return await this.subjectFor(
          token,
          await this.newerDiscovery(discovery),
        );
      } catch {
        // Unanswered is not a mismatch: the session stays, unopened.
        throw new AuthFailure("offline");
      }
    }
  }

  /**
   * bex-api comes first, because it also stops accepting the access token at
   * once. It answers only a token that still works, so a grant it does not end
   * is ended at the issuer, with its refresh token (RFC 7009).
   */
  async revoke({
    accessToken,
    refreshToken,
    expiresAt,
  }: RevocableGrant): Promise<void> {
    if (accessToken && (expiresAt === undefined || expiresAt > this.now())) {
      const status = await this.postRevocation(
        `${this.config.apiOrigin}/v1/oauth/revoke`,
        { headers: { Authorization: `Bearer ${accessToken}` } },
      );
      if (status === 204) return;
      if (!refreshToken && status !== 401) throw new AuthFailure("unavailable");
    }
    if (!refreshToken) return;
    const discovery = await this.storedDiscovery();
    const status = await this.postRevocation(
      discovery?.revocationEndpoint ??
        `${this.config.oauthIssuer}/oauth2/revoke`,
      {
        headers: { "Content-Type": "application/x-www-form-urlencoded" },
        body: new URLSearchParams({
          token: refreshToken,
          token_type_hint: "refresh_token",
          client_id: this.config.oauthClientId,
        }).toString(),
      },
    );
    if (status === 200) return;
    // The same request would be refused again.
    throw new AuthFailure(status === 400 ? "invalid_grant" : "unavailable");
  }

  private async postRevocation(
    url: string,
    init: Pick<RequestInit, "headers" | "body">,
  ): Promise<number> {
    try {
      const response = await withinTimeLimit(
        (signal) => request(url, { ...init, method: "POST", signal }),
        { limitMs: REVOKE_LIMIT_MS },
      );
      return response.status;
    } catch {
      throw new AuthFailure("offline");
    }
  }

  /** Ends a token that nothing else knows. */
  private discard(token: TokenResponse): void {
    void this.revoke(grantOf(token)).catch(() => undefined);
  }
}
