import { createHash, createHmac, timingSafeEqual } from "node:crypto";
import type {
  OAuth2Api,
  OAuth2ConsentRequest,
  Session,
} from "@ory/client-fetch";
import {
  asksPrompt,
  hydraAdmin,
  isDeviceLogin,
  listConsentSessions,
  LOGIN_REQUIRED_DESCRIPTION,
  lookupFailure,
  readableAuthorizeURL,
} from "@/common/server-fn/hydra-admin";
import { fetchSession } from "@/common/server-fn/session";
import type { SessionState } from "@/common/server-fn/session";
import { buildLoginRedirectHref } from "@/common/apollo/auth-redirect";
import { localRedirect } from "@/common/server-fn/local-redirect";
import { isSameOrigin } from "@/common/server-fn/same-origin";
import { redirectToDeviceError } from "@/common/server-fn/hydra-device";
import {
  BodyTooLargeError,
  readBoundedFormData,
} from "@/common/server-fn/bounded-body";
import {
  GRANULAR_SCOPES,
  grantableScopes,
  hasGranularCapability,
} from "@/common/lib/oauth-scopes";
import { safeHttpHref } from "@/common/lib/external-url";
import { sleep } from "@/common/lib/utils/time";
import {
  emailVerificationPath,
  emailVerificationRequired,
} from "@/features/onboarding/lib/email-verification";
import { config } from "@/config/config";
import { ssrForwardedHeaders } from "@/common/apollo/factory.server";

// OAuth2 consent (docs/ADR012-auth.md §7, w4/m9 + w4/m16). Hydra redirects the
// browser here with a consent_challenge after login (which Kratos's native
// oauth2_provider integration accepted). Hydra never skips this redirect by
// design — it ships no consent screen of its own, so the app owns the decision:
//
//   * trusted/remembered clients (Hydra `skip`, `skip_consent: true`, or the
//     operator's OAUTH_TRUSTED_CLIENTS allowlist) auto-accept headlessly, no UI,
//     when the client's identity is assured (clientIdentityAssured) and the
//     browser holds the challenge's own full session. A remembered consent
//     counts only while a recent approval on the same callback covers the whole
//     grant (recentlyApproved);
//   * every other consent — a coding agent's, or any RFC 8628 device login
//     (`bex login`) — renders a consent page and the signed-in human approves
//     or denies it themselves (w4/m16). Approval grants exactly the requested
//     scopes/audience and answers for REMEMBER_FOR_SECONDS; denial rejects the
//     flow.
//
// Every failure path denies: no lookup, no session, a session that doesn't own
// the challenge's subject, a cross-site POST ⇒ no accept call. A challenge that
// has expired, that Hydra does not know or that this browser has answered ends
// on a page that says to start again from the app; a URL with none goes to the
// dashboard home.
//
// SERVER-ONLY: talks to Hydra's admin API via @ory/client-fetch's OAuth2Api
// (the same SDK the browser side uses for Kratos's FrontendApi). Reached
// exclusively from the /auth/consent route's server handlers (dynamic import
// inside the server block), so none of this — or the env it reads — reaches
// the client bundle; only `ConsentView` (below) crosses the wire. Env is
// deliberately NOT VITE_-prefixed: `HYDRA_ADMIN_URL` (e.g. in-cluster
// http://hydra-admin.auth.svc:4445), `OAUTH_TRUSTED_CLIENTS`,
// `OAUTH_PLATFORM_CLIENTS` (comma-separated client_ids), and the ops-gate
// trio `OAUTH_OPS_CLIENTS` / `BEX_OPS_ROLE_URL` / `BEX_OPS_ROLE_TOKEN`
// (docs/ADR088-platform-observability-ui.md §4), and the verified-email gate's
// `BEX_IDENTITY_CLAIMS_URL` / `BEX_REQUIRE_VERIFIED_EMAIL` (docs/ADR075 D8
// revision 2026-10-06, w2/m168), which shares `BEX_OPS_ROLE_TOKEN`, plus the
// profile-claims client registry `OAUTH_PROFILE_CLAIMS_CLIENTS`.

/** How long an approval answers for the client's next authorizations. This
 * module enforces it (recentlyApproved), not Hydra's own `remember_for`: Hydra
 * also stops listing a consent once that passes, while the client's tokens keep
 * refreshing, so Connected agents would lose a client that still has access. */
const REMEMBER_FOR_SECONDS = 3600;

/** Marks a consent URL we bounced back to after a decision that did not count. */
const RETRY_PARAM = "retry";

/** Hydra's `ttl.login_consent_request`, which hydra.values.yaml leaves at its
 * default: how long a challenge lives. */
const CHALLENGE_LIFETIME_SECONDS = 1800;

/**
 * The only consent state that reaches the browser: what a human needs to decide
 * (who is asking, for what) plus the token that binds their decision back to
 * this challenge and this session. Never the raw Hydra request.
 */
export type ConsentView = {
  challenge: string;
  clientId: string;
  clientName: string;
  clientUri?: string;
  /** The platform's own app, by its registered id and never by its name. Not
   * proof that the app itself is asking: a loopback or private-use redirect
   * does not identify it (clientIdentityAssured). */
  platformClient: boolean;
  /** An RFC 8628 device login (`bex login`). The page shows the device's code,
   * which Hydra masks in the consent request, from the tab (device-code.ts). */
  deviceLogin: boolean;
  /** Exact web origin that receives the authorization code. Missing only for
   * non-code flows (for example RFC 8628 device verification). */
  redirectOrigin?: string;
  scopes: string[];
  audiences: string[];
  /** Bound to (challenge, session) — see consentCsrfToken. */
  csrfToken: string;
  /** A previous decision did not count, so the page says so. A bare flag, not
   * a message: everything on this page is attacker-suggestible (the whole URL
   * comes from a third-party client), so nothing from the query string is ever
   * rendered as copy. */
  retryAfterFailure: boolean;
  /** Approving is remembered: the next authorization to this callback inside the
   * window is accepted with no page. False for a client whose identity is not
   * assured, which asks every time. */
  remembered: boolean;
  /** Whose access is granted: the account this browser is signed in with. */
  account: { email?: string; name?: string };
  /** Where another account takes over this authorization, once the browser is
   * signed out (switchAccountURL). Missing when it cannot be restarted. */
  switchAccountUrl?: string;
  /** The client asked for a choice of account (SELECT_ACCOUNT_HINT). */
  chooseAccount: boolean;
};

/** Recoverable consent failures (w10/m8 t002): each renders inside
 * AuthPageShell instead of the bare text body the checks used to return
 * directly. An accept or a refusal of the GET's own that Hydra did not take is
 * `provider_unavailable` — distinct from the POST decision's
 * `retryAfterFailure` banner, which still renders the full consent card so the
 * human can retry their own decision. A person reaches `expired` from a page
 * left open too long, or with Back after a decision.
 * Adversarial/technical refusals (cross-site, a malformed or oversized body,
 * no session and no challenge in the address) stay as plain-text responses:
 * the page's own form produces none of them. */
export type ConsentErrorCode =
  | "pkce_required"
  | "scope_required"
  | "not_configured"
  | "wrong_user"
  | "expired"
  /** Kratos, Hydra or bex-api could not say: the challenge may still be live. */
  | "session_unavailable"
  | "provider_unavailable";

export type ConsentErrorResult = {
  errorCode: ConsentErrorCode;
  /** Only set for `scope_required` — the exact capability scopes the client
   * must additionally request (round-14 #1's developer-facing detail). */
  requiredScopes?: string[];
  /** Only set for `wrong_user`: ConsentView's `switchAccountUrl`. The page
   * names neither account: the one signed in did not start this. */
  switchAccountUrl?: string;
};

/** The codes a URL may name. The others depend on the request, or on the
 * browser, as it is now. */
const CONSENT_ERROR_CODES = new Set<ConsentErrorCode>([
  "pkce_required",
  "scope_required",
  "not_configured",
]);

function isConsentErrorCode(value: string): value is ConsentErrorCode {
  return CONSENT_ERROR_CODES.has(value as ConsentErrorCode);
}

/** Redirects a POST that decided nothing back to the GET endpoint, which
 * answers for the browser as it is now. */
function redirectToConsent(
  challenge: string,
  params: Record<string, string> = {},
): Response {
  const query = new URLSearchParams({
    consent_challenge: challenge,
    ...params,
  });
  return localRedirect(`/auth/consent?${query}`, 303);
}

/** The same for a failure the GET endpoint renders inside AuthPageShell. */
function redirectToConsentError(
  challenge: string,
  code: ConsentErrorCode,
): Response {
  return redirectToConsent(challenge, { consent_error: code });
}

/** The cookie of a challenge this browser has answered. Hydra v26.2.0 goes on
 * answering for one until it expires, and only the app hears that a second
 * approval came too late. For the person's page alone: Hydra guards the grant. */
function answeredCookie(challenge: string): string {
  const id = createHash("sha256").update(challenge).digest("hex").slice(0, 16);
  return `bex_consent_${id}=answered`;
}

function alreadyAnswered(request: Request, challenge: string): boolean {
  const cookies = request.headers.get("cookie") ?? "";
  return cookies.split("; ").includes(answeredCookie(challenge));
}

/** One comma-separated client-id env registry, parsed per call (the env is
 * test-mutable). All three registries below are operator-owned, server-only
 * deployment configuration: no OAuth client's own record can write them. */
function clientIdSet(env: string | undefined): Set<string> {
  return new Set(
    (env ?? "")
      .split(",")
      .map((c) => c.trim())
      .filter(Boolean),
  );
}

function trustedClients(): Set<string> {
  return clientIdSet(process.env.OAUTH_TRUSTED_CLIENTS);
}

/** Operator-owned platform registry: the bex.api compatibility alias, and the
 * apps the consent page presents as bex's own. */
function platformClients(): Set<string> {
  return clientIdSet(process.env.OAUTH_PLATFORM_CLIENTS);
}

/** Ops-gated client registry (docs/ADR088-platform-observability-ui.md §4):
 * client_ids (today Grafana's) whose consent additionally requires membership
 * in the pinned ops workspace. */
function opsClients(): Set<string> {
  return clientIdSet(process.env.OAUTH_OPS_CLIENTS);
}

/** Profile-claims client registry: operator-registered first-party relying
 * parties whose accept stamps the subject's email and name into the id_token. Hydra's id_token and userinfo otherwise
 * carry only `sub`, which such a client cannot turn into an account. */
function profileClaimsClients(): Set<string> {
  return clientIdSet(process.env.OAUTH_PROFILE_CLAIMS_CLIENTS);
}

/** The redirect the authorization's code goes to: the authorize request's one
 * `redirect_uri`, or the client's one registered redirect when it names none.
 * Undefined when that is not one readable URL. */
function consentRedirect(consent: OAuth2ConsentRequest): URL | undefined {
  const authorize = authorizeURL(consent);
  if (!authorize) return undefined;
  let redirects = authorize.searchParams.getAll("redirect_uri");
  if (redirects.length === 0 && consent.client?.redirect_uris?.length === 1) {
    redirects = consent.client.redirect_uris;
  }
  if (redirects.length !== 1 || !redirects[0]) return undefined;
  try {
    return new URL(redirects[0]);
  } catch {
    return undefined;
  }
}

function consentRedirectOrigin(
  consent: OAuth2ConsentRequest,
): string | undefined {
  const parsed = consentRedirect(consent);
  if (!parsed) return undefined;
  return parsed.origin === "null"
    ? `${parsed.protocol}${parsed.host ? `//${parsed.host}` : ""}`
    : parsed.origin;
}

/** The email and name of the session's account. Kratos types `traits` as any. */
function accountOf(session: Session): ConsentView["account"] {
  const traits = session.identity?.traits as
    { email?: unknown; name?: unknown } | undefined;
  const text = (value: unknown) =>
    typeof value === "string" && value !== "" ? value : undefined;
  return { email: text(traits?.email), name: text(traits?.name) };
}

/** What Kratos says about this request's cookies: the session, or why not. */
async function sessionFor(request: Request): Promise<SessionState> {
  return fetchSession(request.headers.get("cookie") ?? "");
}

/**
 * A CSRF token a cross-site attacker cannot forge: it covers the challenge
 * together with the Kratos **session id**, which only a request carrying the
 * member's own (HttpOnly, CORS-protected) session cookie can read
 * (`/api/sessions` lists it). Stateless — no extra cookie to set, and it
 * verifies identically on any dashboard replica. It is defense in depth behind
 * the same-origin check and the subject↔session binding, not the only thing
 * standing between an attacker and a grant.
 *
 * With `CONSENT_CSRF_SECRET` set (the same value on every replica) it is an
 * HMAC under that secret, so the challenge, which travels in the URL, and a
 * session id are not enough to compute it. Unset, it is the plain hash it was
 * before (w21/m410 t005), so a deploy that has not provisioned the secret keeps
 * working; the secret is what makes the token unforgeable by anyone who learns
 * a session id.
 */
function consentCsrfToken(challenge: string, sessionID: string): string {
  const input = `${challenge}:${sessionID}`;
  const secret = process.env.CONSENT_CSRF_SECRET;
  return (
    secret
      ? createHmac("sha256", secret).update(input)
      : createHash("sha256").update(input)
  ).digest("hex");
}

function csrfTokenMatches(
  presented: string,
  challenge: string,
  sessionID: string,
): boolean {
  const want = Buffer.from(consentCsrfToken(challenge, sessionID));
  const got = Buffer.from(presented);
  return want.length === got.length && timingSafeEqual(want, got);
}

/** The only PKCE transform bex accepts. RFC 7636 defines exactly two — `plain`
 * offers no protection against an intercepted authorization request, so it is
 * refused rather than downgraded to. Compared case-sensitively: the RFC's ABNF
 * fixes the literal, and accepting `s256` would mean accepting whatever a
 * non-conforming client sent without knowing what it actually computed. */
const REQUIRED_PKCE_METHOD = "S256";

/**
 * Require PKCE **with S256** for every authorization_code grant (w6/003, method
 * check w1/m66 F8). Hydra requires a challenge of a public client only
 * (`oauth2.pkce.enforced_for_public_clients` in hydra.values.yaml), and of a
 * confidential one not at all. Consent is the one place bex sees every flow, so
 * the rule holds here for each client.
 *
 * Presence of a code_challenge is NOT proof of S256: until F8 this only checked
 * that the parameter existed, so `code_challenge_method=plain` (or an omitted
 * method, which RFC 7636 defines AS plain) sailed through the gate that
 * documents itself as enforcing S256. Both consent entry points share this one
 * function so the policy cannot drift between the headless and human paths.
 *
 * Returns true when the request satisfies the policy.
 */
function pkceSatisfied(consent: OAuth2ConsentRequest): boolean {
  // RFC 8628 device authorization has no authorization-code redirect and no
  // PKCE verifier. Hydra still routes it through the same consent provider;
  // requiring code_challenge here would reject every legitimate CLI login.
  if (isDeviceLogin(consent.request_url)) return true;
  // An authorize URL that cannot be read as Hydra read it: refuse, never assume.
  const authorize = authorizeURL(consent);
  if (!authorize) return false;

  // Exactly one of each: a duplicated parameter is ambiguous, and which copy
  // Hydra used is not something this gate can know.
  const challenges = authorize.searchParams.getAll("code_challenge");
  const methods = authorize.searchParams.getAll("code_challenge_method");
  if (challenges.length !== 1 || !challenges[0]) return false;
  if (methods.length !== 1) return false;
  return methods[0] === REQUIRED_PKCE_METHOD;
}

/**
 * Closed capability vocabulary (w8/m27, unchanged by w2/m78): a third-party
 * client that requests an access-token audience must request at least one of
 * bex.read / bex.write / bex.sensitive. bex.api is a platform-client
 * compatibility alias and is never an umbrella grant for anyone else.
 * Identity-only scopes never confer API authority. The custom OAUTH_API_SCOPE
 * override is ignored so a deployment cannot invent a second semantic matrix
 * (no bex.api.read derivation).
 */
function platformClient(consent: OAuth2ConsentRequest): boolean {
  return platformClients().has(consent.client?.client_id ?? "");
}

/**
 * The fixed public client ids for coding agents (w4/m743,
 * docs/ADR012-auth.md §7). Render's MCP authorization server offers no
 * registration: Claude Code, claude.ai, Codex, Cursor and Pi sign in with one
 * of these. `vscode` and `zed` are bex's own ids for two clients Render gives
 * none (w4/m629). scripts/ops/auth-bootstrap-client.sh seeds each as a public
 * PKCE client whose `audience` lists bex's MCP resource, with the consent page
 * shown. Only the operator creates OAuth clients, so nobody else can take one
 * of these ids.
 */
const AGENT_CLIENTS = new Set([
  "claude",
  "codex",
  "cursor",
  "pi",
  "vscode",
  "zed",
]);

function agentClient(consent: OAuth2ConsentRequest): boolean {
  return AGENT_CLIENTS.has(consent.client?.client_id ?? "");
}

/** What a consent grants. Both entry points, every gate and the accept read
 * this one decision, so what is checked is what is granted. */
type ConsentGrant = { scope: string[]; audience: string[] };

type GrantDecision =
  | { grant: ConsentGrant }
  /** RFC 8707 §2: the `resource` names a server this one is not. */
  | { invalidTarget: true };

/**
 * The RFC 8707 `resource` values of the authorize request, or null when its
 * URL cannot be read. Hydra reads only its own `audience` parameter and keeps
 * `resource` in `request_url` alone.
 */
function requestedResources(consent: OAuth2ConsentRequest): string[] | null {
  return authorizeURL(consent)?.searchParams.getAll("resource") ?? null;
}

/**
 * The audience an agent client is granted (w4/m743 t003): bex's MCP
 * resource, the single entry of the client's registered `audience` list
 * (BEX_OAUTH_RESOURCE). Hydra re-checks a granted audience against that list
 * at refresh, so it is also the only one that refreshes. Render requires
 * `resource`; these clients exist only for bex's MCP server, so a request
 * without one is granted it too, and so is its `/cloud-agents` path, the
 * resource `/mcp/cloud-agents`' protected-resource metadata names
 * (w37/m1144): one audience serves both MCP endpoints. Any other
 * `resource`, or more than one, is `invalid_target`. A client whose list is
 * not exactly one resource was not seeded by bex and is refused the same way.
 */
function agentAudience(consent: OAuth2ConsentRequest): string[] | null {
  const registered = consent.client?.audience ?? [];
  const resource = registered.length === 1 ? registered[0] : "";
  const resources = requestedResources(consent);
  if (!resource || !resources || resources.length > 1) return null;
  const asked = resources[0];
  if (
    asked === undefined ||
    asked === resource ||
    asked === `${resource}/cloud-agents`
  ) {
    return [resource];
  }
  return null;
}

/**
 * The scopes an agent client is granted (w4/m743 t004). Claude Code and
 * Cursor ask for every capability the protected-resource metadata advertises,
 * plus offline_access. Codex 0.163.0 asks for the authorization server's
 * scopes_supported instead (offline_access offline openid), which names no
 * capability, and bex-api refuses a human token without one. On Render that
 * token works, so a request naming no capability is granted the four the
 * resource advertises, and offline_access too when it named no scope at all,
 * so it can refresh. The consent page lists exactly this grant. A request
 * that names a capability keeps its own narrower choice, except that Zed, which
 * never asks for offline_access (1.33.0, w4/m629), is granted it: without a
 * refresh token its sign-in would end with the 15-minute access token.
 */
function agentScopes(consent: OAuth2ConsentRequest): string[] {
  const kept = grantableScopes(consent.requested_scope ?? [], false);
  if (!hasGranularCapability(kept)) {
    return [
      ...(kept.length > 0 ? kept : ["offline_access"]),
      ...GRANULAR_SCOPES,
    ];
  }
  return consent.client?.client_id === "zed"
    ? [...new Set([...kept, "offline_access"])]
    : kept;
}

function consentGrant(consent: OAuth2ConsentRequest): GrantDecision {
  if (!agentClient(consent)) {
    return {
      grant: {
        scope: grantableScopes(
          consent.requested_scope ?? [],
          platformClient(consent),
        ),
        audience: consent.requested_access_token_audience ?? [],
      },
    };
  }
  const audience = agentAudience(consent);
  if (!audience) return { invalidTarget: true };
  return { grant: { scope: agentScopes(consent), audience } };
}

/** An API audience needs a granular capability (w8/m27). Checked on the
 * grant: every granular scope a client requests survives into its grant. */
function audienceScopeSatisfied(grant: ConsentGrant): boolean {
  if (grant.audience.length === 0) return true; // identity-only flow: no API authority
  return hasGranularCapability(grant.scope);
}

/** A consent Hydra remembered (`skip`), or one to a client the operator
 * registered as the platform's own (`skip_consent`: the bex CLI, the desktop
 * and mobile apps, the ops portals). */
function rememberedOrPlatform(consent: OAuth2ConsentRequest): boolean {
  return consent.skip === true || consent.client?.skip_consent === true;
}

/** A consent Hydra would skip, to a client that is not the platform's own. No
 * page shows one: the GET accepts it or asks again. A platform client's consent
 * never rests on `skip`. */
function skippedConsent(consent: OAuth2ConsentRequest): boolean {
  return consent.skip === true && consent.client?.skip_consent !== true;
}

/** The authorize request's URL, or undefined when Hydra sent none this can
 * read as Hydra did (readableAuthorizeURL). */
function authorizeURL(consent: OAuth2ConsentRequest): URL | undefined {
  return readableAuthorizeURL(consent.request_url);
}

/** VS Code's web redirect (w4/m629): it hands the code on to the `vscode://`
 * URL that the request's `state` names, so it is a private-use callback behind
 * an https address. */
const VSCODE_WEB_REDIRECT = "https://vscode.dev/redirect";

/**
 * Whether the client's identity is assured, which an accept without the member
 * needs (RFC 6749 §10.2, RFC 8252 §8.6): a confidential client, which redeems
 * its code only with its secret; or a code sent to an https redirect that
 * keeps it. A public client's loopback or private-use redirect does not
 * identify the client, and a device login has no redirect at all, so its
 * consent is the member's to give on every authorization, the platform's own
 * clients and a consent Hydra remembers included.
 */
function clientIdentityAssured(consent: OAuth2ConsentRequest): boolean {
  if (!authorizeURL(consent) || isDeviceLogin(consent.request_url))
    return false;
  const method = consent.client?.token_endpoint_auth_method;
  if (method && method !== "none") return true;
  const redirect = consentRedirect(consent);
  return (
    redirect?.protocol === "https:" &&
    `${redirect.origin}${redirect.pathname}` !== VSCODE_WEB_REDIRECT
  );
}

/**
 * Whether an approval the member gave this client inside the remember window,
 * on the callback this authorization names, covers everything it would grant.
 * Hydra's `skip` alone does not say so: it holds for every callback of the
 * client and compares only the scopes the request names, and a grant can hold
 * more (agentScopes). An approval counts only where its page said that it is
 * remembered (clientIdentityAssured). False when Hydra cannot say.
 */
async function recentlyApproved(
  hydra: OAuth2Api,
  consent: OAuth2ConsentRequest,
  grant: ConsentGrant,
): Promise<boolean> {
  const clientId = consent.client?.client_id;
  const callback = consentRedirect(consent)?.href;
  if (!consent.subject || !clientId || !callback) return false;
  const oldest = Date.now() - REMEMBER_FOR_SECONDS * 1000;
  try {
    const sessions = await listConsentSessions(hydra, consent.subject);
    return sessions.some(
      (s) =>
        s.consent_request?.client?.client_id === clientId &&
        clientIdentityAssured(s.consent_request) &&
        consentRedirect(s.consent_request)?.href === callback &&
        (s.handled_at?.getTime() ?? 0) > oldest &&
        grant.scope.every((scope) => s.grant_scope?.includes(scope)) &&
        grant.audience.every((aud) =>
          s.grant_access_token_audience?.includes(aud),
        ),
    );
  } catch {
    return false;
  }
}

/**
 * The same authorization, restarted so that Hydra asks for the consent instead
 * of skipping it (`prompt=consent`). Only a consent that was not skipped is
 * listed at Hydra, which Connected agents and the audit log read. A
 * `prompt=login` is not repeated: this browser has just met it. Undefined when
 * the request URL cannot be read.
 */
function askAgainURL(consent: OAuth2ConsentRequest): string | undefined {
  const authorize = authorizeURL(consent);
  if (!authorize) return undefined;
  authorize.searchParams.set("prompt", "consent");
  return authorize.toString();
}

/** What a client adds to its authorize request to be asked which account goes
 * on: the mobile app does, on the first sign-in after its Log out. A hint for
 * the page, which grants nothing. OIDC's own `prompt=select_account` cannot be
 * used: Hydra v26.2.0 refuses it as an unknown value. */
const SELECT_ACCOUNT_HINT = { name: "screen_hint", value: "select_account" };

/**
 * The same authorization, restarted for whoever signs in next. `prompt=login`,
 * because Hydra remembers the browser apart from its Kratos session and would
 * go on as the account that just signed out. Undefined for a device login,
 * whose request is not an authorize URL, and for a request that names its
 * person or whose parameters the URL does not show.
 */
function switchAccountURL(consent: OAuth2ConsentRequest): string | undefined {
  const authorize = authorizeURL(consent);
  if (!authorize || isDeviceLogin(consent.request_url)) return undefined;
  const params = authorize.searchParams;
  if (params.has("id_token_hint")) return undefined;
  params.set(
    "prompt",
    asksPrompt(consent.request_url, "consent") ? "login consent" : "login",
  );
  // The switch is the choice, and `login_hint` names the account it leaves.
  params.delete(SELECT_ACCOUNT_HINT.name);
  params.delete("login_hint");
  return authorize.toString();
}

/** A consent accepted with no page: trusted, and to a client whose identity is
 * assured. */
function isTrusted(consent: OAuth2ConsentRequest): boolean {
  return (
    (rememberedOrPlatform(consent) ||
      trustedClients().has(consent.client?.client_id ?? "")) &&
    clientIdentityAssured(consent)
  );
}

/** Grafana role values the ops-workspace roles map onto (docs/ADR088 §4).
 * Only these three product roles confer observability access; `contributor`
 * and `billing` exist in the members model (docs/ADR024-members.md) but are
 * deliberately absent — absence IS the deny. */
const OPS_ROLE_CLAIM: Record<string, string> = {
  admin: "GrafanaAdmin",
  developer: "Editor",
  viewer: "Viewer",
};

/** Bound the server-to-server role lookup: a hung bex-api must fail the flow
 * (closed, below) rather than hold Hydra's consent redirect open forever. */
const OPS_ROLE_TIMEOUT_MS = 5_000;

/** id_token claims stamped onto an ops-gated accept. Grafana maps `ops_role`
 * via role_attribute_path + role_attribute_strict — defense in depth behind
 * this server-side gate, not the gate itself (docs/ADR088 §4). */
type OpsIdTokenClaims = {
  email: string;
  name: string;
  ops_role: string;
};

/** id_token claims stamped onto a profile-claims accept, limited to what the
 * requested scopes cover (OIDC Core §5.4: `email` → email + email_verified,
 * `profile` → name). */
type ProfileIdTokenClaims = {
  email?: string;
  email_verified?: boolean;
  name?: string;
};

type IdTokenClaims = OpsIdTokenClaims | ProfileIdTokenClaims;

type OpsGateResult =
  /** Not an ops-gated client: its accept body carries no ops claims, and no
   * `session` key at all unless another stamp (profile claims, the sign-in)
   * applies. */
  | { verdict: "ungated" }
  | { verdict: "allow"; idToken: OpsIdTokenClaims }
  /** `description` is the error_description when the person can do something
   * about it (OPS_REFUSAL_DESCRIPTION). */
  | { verdict: "deny"; description?: string };

/** What a member does about each sign-in requirement of the ops workspace, by
 * the code the role verb names it with (core.LoginRefusal in bex-api). */
const OPS_REFUSAL_DESCRIPTION: Record<string, string> = {
  WORKSPACE_2FA_REQUIRED:
    "Turn on two-factor authentication in your bex account settings, then sign in again",
  WORKSPACE_GOOGLE_LOGIN_REQUIRED:
    "Sign in to bex with the Google account of your email address, or connect it in your bex account settings, then try again",
  // bex-api answers this one only while email and password is allowed.
  WORKSPACE_LOGIN_METHOD_REQUIRED:
    "Sign out of bex, sign in with your email and password, then try again",
};

/**
 * The ops-workspace gate (docs/ADR088-platform-observability-ui.md §4). Kratos
 * is the CUSTOMER identity pool, so for an ops-gated client (OAUTH_OPS_CLIENTS
 * — today Grafana at obs.bex.co) authentication alone must never become
 * access: membership in the pinned ops workspace, and that the workspace's own
 * sign-in requirements admit this sign-in, are resolved through bex-api's
 * server-only role verb before ANY accept.
 *
 * One shared function for both consent entry points — the pkceSatisfied
 * precedent — because the ops client is registered skip_consent and therefore
 * normally takes handleConsent's trusted headless path; a gate that lived only
 * on the human-decision path would never run for it, and one that lived only
 * on the headless path would drift the moment the registration changed.
 *
 * The subject is `consent.subject`, the Kratos identity id Hydra bound at login,
 * and `signIn` is how that same person's session in this browser signed in
 * (consentSignIn).
 *
 * Fail closed, always: a listed client with incomplete wiring (missing verb
 * URL/token), a challenge with no bound subject, no session of the subject's, a
 * non-200, a network failure/timeout, or a malformed body all yield `deny` — an
 * ungated accept would hand every authenticated bex customer the operations
 * portal.
 */
async function resolveOpsGate(
  consent: OAuth2ConsentRequest,
  signIn: BexSignIn | undefined,
): Promise<OpsGateResult> {
  if (!opsClients().has(consent.client?.client_id ?? "")) {
    return { verdict: "ungated" };
  }

  // Partial wiring, an unbound subject, or any failed/malformed answer is a
  // deny: never accept on a guess.
  if (!signIn) return { verdict: "deny" };
  const payload = await fetchInternalVerb(
    process.env.BEX_OPS_ROLE_URL ?? "",
    consent.subject ?? "",
    { sign_in: signIn },
  );
  if (!payload) return { verdict: "deny" };
  const { member, refusal, role, email, name } = payload;
  if (member !== true) {
    return {
      verdict: "deny",
      description:
        typeof refusal === "string"
          ? OPS_REFUSAL_DESCRIPTION[refusal]
          : undefined,
    };
  }
  const opsRole = typeof role === "string" ? OPS_ROLE_CLAIM[role] : undefined;
  // email/name ride the same response into the id_token (one round trip); a
  // member body missing them is malformed under the verb's contract, and a
  // malformed body is a failure, not a partial grant.
  if (!opsRole || typeof email !== "string" || typeof name !== "string") {
    return { verdict: "deny" };
  }
  return { verdict: "allow", idToken: { email, name, ops_role: opsRole } };
}

/**
 * GET one of bex-api's internal subject verbs (`?subject=` and `params`, bearer
 * `BEX_OPS_ROLE_TOKEN`) and return its JSON object body. null on every failure
 * (missing URL/token/subject, unparseable URL, network failure or timeout,
 * non-200, non-object body), which is no word about the subject: a caller
 * grants nothing on it.
 */
async function fetchInternalVerb(
  verbUrl: string,
  subject: string,
  params: Record<string, string> = {},
): Promise<Record<string, unknown> | null> {
  const bearer = process.env.BEX_OPS_ROLE_TOKEN ?? "";
  if (!verbUrl || !bearer || !subject) return null;
  try {
    const target = new URL(verbUrl);
    for (const [name, value] of Object.entries({ ...params, subject })) {
      target.searchParams.set(name, value);
    }
    const res = await fetch(target.toString(), {
      headers: { Authorization: `Bearer ${bearer}` },
      signal: AbortSignal.timeout(OPS_ROLE_TIMEOUT_MS),
    });
    if (!res.ok) {
      // Release the connection: an unread undici body pins the socket until GC.
      await res.body?.cancel();
      return null;
    }
    const payload: unknown = await res.json();
    return typeof payload === "object" && payload !== null
      ? (payload as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

/** `BEX_REQUIRE_VERIFIED_EMAIL`: on unless "0" or "false", bex-api's parse. */
function verifiedEmailRequired(): boolean {
  const v = process.env.BEX_REQUIRE_VERIFIED_EMAIL ?? "";
  return v !== "0" && v.toLowerCase() !== "false";
}

type SubjectGate =
  /** Refuse: the subject's email is unverified (docs/ADR075 D8 revision). */
  | { verdict: "unverified" }
  /** Grant nothing: the lookup failed, which says nothing about the subject. */
  | { verdict: "unknown" }
  /** Proceed; `idToken` is set only for a profile-claims client. */
  | { verdict: "pass"; idToken?: ProfileIdTokenClaims };

/**
 * The subject step every consent runs before the ops gate and any accept, on
 * both entry points. One identity-claims lookup (`BEX_IDENTITY_CLAIMS_URL`,
 * resolved from `consent.subject`) serves two purposes:
 *
 * - the verified-email gate (w2/m168): a human whose Kratos trait email is
 *   unverified can't use bex, including through an OAuth relying party;
 * - for an OAUTH_PROFILE_CLAIMS_CLIENTS client, the id_token claims to stamp.
 *
 * Fails closed: only `email_verified: true` passes the gate, and a listed
 * client never gets a `sub`-only id_token. An answer without what is needed is
 * a failed lookup, since the verb always sends every key. A client outside the
 * registry with the gate off never fetches at all.
 */
async function resolveSubjectGate(
  consent: OAuth2ConsentRequest,
): Promise<SubjectGate> {
  const gateOn = verifiedEmailRequired();
  const profileClaimsClient = profileClaimsClients().has(
    consent.client?.client_id ?? "",
  );
  if (!gateOn && !profileClaimsClient) return { verdict: "pass" };
  const claims = await fetchInternalVerb(
    process.env.BEX_IDENTITY_CLAIMS_URL ?? "",
    consent.subject ?? "",
  );
  if (gateOn && claims?.email_verified !== true) {
    return {
      verdict: claims?.email_verified === false ? "unverified" : "unknown",
    };
  }
  if (!profileClaimsClient) return { verdict: "pass" };
  const email = claims?.email;
  const name = claims?.name;
  if (typeof email !== "string" || !email || typeof name !== "string") {
    return { verdict: "unknown" };
  }
  const scopes = consent.requested_scope ?? [];
  const idToken: ProfileIdTokenClaims = {};
  if (scopes.includes("email")) {
    idToken.email = email;
    idToken.email_verified = claims?.email_verified === true;
  }
  if (scopes.includes("profile") && name) idToken.name = name;
  return { verdict: "pass", idToken };
}

/** The error_description an unverified subject's client receives. */
const UNVERIFIED_EMAIL_DESCRIPTION =
  "Verify your email address before signing in to other apps";

/** The one a client receives, as `temporarily_unavailable`, when the session or
 * the email could not be checked and no page can offer a retry. */
const NOT_CHECKED_DESCRIPTION =
  "bex could not check this account just now. Try again shortly";

/** The error_description a human's own deny click sends, and the ops gate for
 * whoever it refuses with no description of its own. */
const USER_DENIED_DESCRIPTION = "The user denied the request";

/** The id_token claims an accept stamps: the ops gate's for an ops-gated
 * client, otherwise the subject step's for a profile-claims client. */
function acceptedIdToken(
  opsGate: OpsGateResult,
  subjectGate: SubjectGate,
): IdTokenClaims | undefined {
  if (opsGate.verdict === "allow") return opsGate.idToken;
  return subjectGate.verdict === "pass" ? subjectGate.idToken : undefined;
}

/**
 * How a browser session signed in, in bex-api's closed vocabulary
 * (`core.SignIn`, lego/backend/internal/core/signin.go): what the Google-login
 * requirement reads off a human OAuth token (w7/m465, docs/ADR012-auth.md 9b).
 */
type BexSignIn = "oidc:google" | "oidc:github" | "password" | "other";

/**
 * The sign-in of a Kratos session, from its `authentication_methods`, as bex-api
 * reads the same session (core.SignInFromKratos; one table tests both). A
 * session that used Google at any point (its first factor, or a later
 * re-authentication) signed in with Google; otherwise its first email and
 * password or GitHub sign-in counts. A second factor on top does not change the
 * answer.
 */
function signInOf(session: Session): BexSignIn {
  const signIns = (session.authentication_methods ?? []).map(
    ({ method, provider }): BexSignIn => {
      if (method === "password") return "password";
      if (method !== "oidc") return "other";
      if (provider === "google") return "oidc:google";
      return provider === "github" ? "oidc:github" : "other";
    },
  );
  if (signIns.includes("oidc:google")) return "oidc:google";
  return signIns.find((signIn) => signIn !== "other") ?? "other";
}

/**
 * The `bex_sign_in` claim a consent stamps into the access token (w7/m465):
 * how the browser session that consents signed in. bex-api reads it from
 * Hydra's introspection (`ext.bex_sign_in`, internal/api/auth.go) to decide
 * whether the token's human signed in with Google. Only the request's own
 * session counts, and only when it is the challenge's subject; otherwise (none,
 * or another identity's) the claim is left out, which bex-api reads as not
 * signed in with Google. A session that could not be checked never gets here:
 * the consent is not granted then (w39/m3).
 */
function consentSignIn(
  consent: OAuth2ConsentRequest,
  session: Session | null,
): BexSignIn | undefined {
  if (!session || !consent.subject) return undefined;
  if (session.identity?.id !== consent.subject) return undefined;
  return signInOf(session);
}

/** Grant the recognized vocabulary (dropping unknown strings and, for a
 *  third-party client, the bex.api umbrella alias).
 *  The one accept call in the codebase — the headless (trusted) and
 *  human-approved paths grant identically, so a consented client's token is
 *  indistinguishable from a blessed one's downstream. */
async function acceptConsent(
  hydra: OAuth2Api,
  consentChallenge: string,
  grant: ConsentGrant,
  idToken: IdTokenClaims | undefined,
  signIn: BexSignIn | undefined,
): Promise<string> {
  // Only an ops-gated or profile-claims accept carries id_token claims
  // (docs/ADR088 §4), and only a consent with its subject's browser session
  // behind it carries the sign-in (w7/m465). Each is spread conditionally,
  // never an always-present key, and `session` is left out when neither is
  // set: no empty `session` field for Hydra to interpret.
  const session = {
    ...(idToken ? { id_token: idToken } : {}),
    ...(signIn ? { access_token: { bex_sign_in: signIn } } : {}),
  };
  const { redirect_to } = await hydra.acceptOAuth2ConsentRequest({
    consentChallenge,
    acceptOAuth2ConsentRequest: {
      grant_scope: grant.scope,
      grant_access_token_audience: grant.audience,
      // For good: see REMEMBER_FOR_SECONDS.
      remember: true,
      remember_for: 0,
      ...(Object.keys(session).length > 0 ? { session } : {}),
    },
  });
  return redirect_to;
}

/** Bound one attempt of the grant report, which runs on after the redirect is
 * sent. */
const GRANT_REPORT_TIMEOUT_MS = 3_000;

/** The wait before each attempt: Hydra lists a consent only once the browser has
 * followed the redirect back to it, which this report does not wait for. */
const GRANT_REPORT_WAITS_MS = [0, 1_000, 2_000, 4_000, 8_000, 15_000];

/** The refusals a repeat would only get again: a report bex-api cannot read, and
 * a caller it does not take one from. */
const GRANT_REPORT_REFUSED = [400, 401, 403];

/** The most reports one member has running at a time, far above what a person
 * approves while one runs. A further one is logged and not sent. */
const GRANT_REPORTS_PER_MEMBER = 10;

/** How many reports each member has running, by Kratos identity id. */
const grantReportsRunning = new Map<string, number>();

/**
 * Report an accepted consent to bex-api (`POST /v1/oauth/grants`, w4/m454),
 * which records Render's GrantOAuthAccessEvent in each of the member's
 * workspaces. Only a new grant to a client that is not the platform's own is
 * reported: a remembered consent grants nothing new, and a platform client's
 * consent is a sign-in, not an agent being given access. bex-api checks both
 * against Hydra again, so the report is a hint, never the evidence: it names the
 * consent, and is repeated until bex-api has recorded it (204) or refuses it. A
 * 404 says that Hydra does not list the consent yet; any other failure, one
 * without an answer included, may have recorded nothing, and a repeat of one
 * that did adds no second row. It forwards the member's cookie (bex-api accepts
 * only a session) and where they are (the rows' source_ip and user_agent,
 * w9/m450), as an SSR query does. Nothing waits for it: the redirect never
 * waits on the audit, and a report that never gets its 204 is logged.
 */
function reportGrant(request: Request, consent: OAuth2ConsentRequest): void {
  const clientId = consent.client?.client_id;
  if (
    !clientId ||
    !request.headers.get("cookie") ||
    rememberedOrPlatform(consent)
  ) {
    return;
  }
  void sendGrantReport(
    consent.subject ?? "",
    clientId,
    {
      "content-type": "application/json",
      ...ssrForwardedHeaders((name) => request.headers.get(name) ?? undefined),
    },
    JSON.stringify({ clientId, consentRequestId: consent.consent_request_id }),
  );
}

/** Send reportGrant's report until it is settled. It takes the strings to send,
 * never the request or the consent, which would live as long as it runs. */
async function sendGrantReport(
  member: string,
  clientId: string,
  headers: Record<string, string>,
  body: string,
): Promise<void> {
  const attempt = async (): Promise<number> => {
    const res = await fetch(`${config.ssrApiBaseUrl}/v1/oauth/grants`, {
      method: "POST",
      headers,
      body,
      signal: AbortSignal.timeout(GRANT_REPORT_TIMEOUT_MS),
    });
    // Release the connection: an unread undici body pins the socket until GC.
    await res.body?.cancel();
    return res.status;
  };
  const failed = (why: unknown) =>
    console.warn(`consent: grant report for ${clientId} failed:`, why);
  const running = grantReportsRunning.get(member) ?? 0;
  if (running >= GRANT_REPORTS_PER_MEMBER) {
    return failed(`${running} others of this member are still running`);
  }
  grantReportsRunning.set(member, running + 1);
  try {
    let failure: unknown;
    for (const wait of GRANT_REPORT_WAITS_MS) {
      if (wait > 0) await sleep(wait);
      try {
        const status = await attempt();
        if (status === 204) return;
        failure = `answered ${status}`;
        if (GRANT_REPORT_REFUSED.includes(status)) break;
      } catch (err) {
        failure = err;
      }
    }
    failed(failure);
  } finally {
    const left = (grantReportsRunning.get(member) ?? 1) - 1;
    if (left > 0) grantReportsRunning.set(member, left);
    else grantReportsRunning.delete(member);
  }
}

/** Hydra bounces the agent back to its redirect_uri with `error=access_denied`
 * (or the given error) and the given description (default: the human's own
 * deny). */
async function rejectConsent(
  hydra: OAuth2Api,
  consentChallenge: string,
  errorDescription: string = USER_DENIED_DESCRIPTION,
  error = "access_denied",
): Promise<string> {
  const { redirect_to } = await hydra.rejectOAuth2ConsentRequest({
    consentChallenge,
    rejectOAuth2Request: { error, error_description: errorDescription },
  });
  return redirect_to;
}

/** The error_description of a `prompt=none` request that needs the page. */
const CONSENT_REQUIRED_DESCRIPTION =
  "The request needs the user's consent, and prompt=none allows no page";

/** The RFC 8707 refusal of a `resource` that is not bex's MCP server. */
const INVALID_TARGET_DESCRIPTION =
  "The requested resource is not this server's MCP endpoint";

function rejectInvalidTarget(
  hydra: OAuth2Api,
  consentChallenge: string,
): Promise<string> {
  return rejectConsent(
    hydra,
    consentChallenge,
    INVALID_TARGET_DESCRIPTION,
    "invalid_target",
  );
}

/**
 * Where a consent redirect with no usable session goes: log in, then come back.
 * A session owing a second factor is not a sign-in — it is a step-up, and the
 * login page is told so outright (`aal=aal2`, w4/m17), exactly as `requireAuth`
 * does for the routed pages. Without that, the login page would refuse to mint a
 * first-factor flow (`session_already_available`), send the user back here, and
 * this would bounce them straight to login again.
 */
function loginFirst(challenge: string, aal2Required: boolean): Response {
  const back = `/auth/consent?consent_challenge=${encodeURIComponent(challenge)}`;
  return localRedirect(buildLoginRedirectHref(back, aal2Required), 302);
}

/**
 * Hydra's consent redirect (GET). Answers headlessly whenever it can — an
 * auto-accept, a login-first bounce, a refusal — and otherwise returns the view
 * the consent page renders, which is the caller's cue to defer to the page.
 */
export async function handleConsent(
  request: Request,
): Promise<Response | ConsentView | ConsentErrorResult> {
  const url = new URL(request.url);

  const consentChallenge = url.searchParams.get("consent_challenge");
  if (!consentChallenge) return localRedirect("/", 302);

  // A POST-decision failure (handleConsentDecision) redirects here with this
  // param so the failure renders inside AuthPageShell instead of a bare
  // POST-response body (w10/m8 t002). Takes priority over re-running the
  // checks below — a `scope_required` reprocessing needs no live lookup since
  // GRANULAR_SCOPES is a static, non-attacker-suggestible constant.
  const errorParam = url.searchParams.get("consent_error");
  if (errorParam && isConsentErrorCode(errorParam)) {
    return errorParam === "scope_required"
      ? { errorCode: errorParam, requiredScopes: [...GRANULAR_SCOPES] }
      : { errorCode: errorParam };
  }

  if (alreadyAnswered(request, consentChallenge)) {
    return { errorCode: "expired" };
  }

  const hydra = hydraAdmin();
  if (!hydra) {
    return { errorCode: "not_configured" };
  }

  let consent: OAuth2ConsentRequest;
  try {
    consent = await hydra.getOAuth2ConsentRequest({ consentChallenge });
  } catch (err) {
    return { errorCode: lookupFailure(err) };
  }

  if (!pkceSatisfied(consent)) {
    return { errorCode: "pkce_required" };
  }

  // The client allowed no page (OIDC Core §3.1.2.1).
  const silent = asksPrompt(consent.request_url, "none");

  // A refusal is answered at the client's own redirect. When the reject itself
  // fails upstream the challenge is still live: the same recoverable shape as a
  // failed accept.
  const refuse = async (
    rejected: Promise<string>,
  ): Promise<Response | ConsentErrorResult> => {
    try {
      return Response.redirect(await rejected, 302);
    } catch {
      return { errorCode: "provider_unavailable" };
    }
  };

  // RFC 8707 (w4/m743 t003): an agent client asking for another server's
  // resource is answered at its own redirect, as Render's server does.
  const granted = consentGrant(consent);
  if ("invalidTarget" in granted) {
    return refuse(rejectInvalidTarget(hydra, consentChallenge));
  }
  const { grant } = granted;

  // w8/m27: an audience request without a granular capability is the
  // look-harmless consent this provider must never grant. Applied even on
  // trusted/skip so a skip_consent third-party cannot mint an umbrella token;
  // First-party/public clients are not exempt: an API audience always needs a
  // granular capability, and the native client must reach this explicit gate.
  if (!audienceScopeSatisfied(grant)) {
    return {
      errorCode: "scope_required",
      requiredScopes: [...GRANULAR_SCOPES],
    };
  }

  // docs/ADR075 D8 revision (w2/m168) and ADR088 §4: the verified-email gate
  // here, and the ops-workspace gate once the session is known, run after the
  // request-shape gates (PKCE, audience⇒scope) but BEFORE the trusted accept
  // below — the skip_consent clients (desktop, mobile, CLI, Grafana, first-party
  // RPs) take that headless path, so a later gate would never fire for them. A
  // deny is a real Hydra reject (access_denied back to the client), not a
  // rendered error page: the relying party sent this browser here and must get
  // an answer to finish its flow.
  const subjectGate = await resolveSubjectGate(consent);
  const unverified = subjectGate.verdict === "unverified";
  const notChecked = () =>
    refuse(
      rejectConsent(
        hydra,
        consentChallenge,
        NOT_CHECKED_DESCRIPTION,
        "temporarily_unavailable",
      ),
    );
  // What a page can still settle, while the challenge stays live. The person
  // themselves, unverified in this browser: verification comes first and
  // returns here. A failed lookup: the page offers a retry. prompt=none allows
  // no page, so its client gets the answer below, as does the client of a
  // browser with no session. A device login has no client to answer.
  if (subjectGate.verdict !== "pass" && !silent) {
    const state = await sessionFor(request);
    if (state === "unknown") return { errorCode: "session_unavailable" };
    const { session } = state;
    if (unverified) {
      if (
        session?.identity?.id === consent.subject &&
        emailVerificationRequired(session)
      ) {
        const wall = emailVerificationPath(`${url.pathname}${url.search}`);
        return localRedirect(wall, 302);
      }
    } else if (session || isDeviceLogin(consent.request_url)) {
      return { errorCode: "provider_unavailable" };
    }
  }
  if (subjectGate.verdict === "unknown") return notChecked();
  if (unverified) {
    return refuse(
      rejectConsent(hydra, consentChallenge, UNVERIFIED_EMAIL_DESCRIPTION),
    );
  }

  // With a page or without, a consent needs the full session of the human whose
  // login minted this challenge: Hydra's word that they signed in does not say
  // the session still stands, or that it met its second factor. When Kratos
  // cannot say, the challenge stays live for a retry.
  const state = await sessionFor(request);
  if (state === "unknown") {
    return silent ? notChecked() : { errorCode: "session_unavailable" };
  }
  const { session, aal2Required } = state;
  const wrongUser =
    !!consent.subject && consent.subject !== session?.identity?.id;
  if ((!session || wrongUser) && silent) {
    return refuse(
      rejectConsent(
        hydra,
        consentChallenge,
        LOGIN_REQUIRED_DESCRIPTION,
        "login_required",
      ),
    );
  }
  if (!session) return loginFirst(consentChallenge, aal2Required);
  if (wrongUser) {
    return {
      errorCode: "wrong_user",
      switchAccountUrl: switchAccountURL(consent),
    };
  }
  const signIn = consentSignIn(consent, session);

  // For every non-ops client this is an env-lookup no-op.
  const opsGate = await resolveOpsGate(consent, signIn);
  if (opsGate.verdict === "deny") {
    return refuse(rejectConsent(hydra, consentChallenge, opsGate.description));
  }

  // `prompt=none` allows no page (OIDC Core §3.1.2.6).
  const consentRequired = () =>
    refuse(
      rejectConsent(
        hydra,
        consentChallenge,
        CONSENT_REQUIRED_DESCRIPTION,
        "consent_required",
      ),
    );

  // A skipped consent is accepted here or asked again, never shown: a grant
  // approved on its page would be missing from Connected agents and the audit
  // log.
  if (
    skippedConsent(consent) &&
    !(
      clientIdentityAssured(consent) &&
      (await recentlyApproved(hydra, consent, grant))
    )
  ) {
    const again = silent ? undefined : askAgainURL(consent);
    return again ? Response.redirect(again, 302) : consentRequired();
  }

  if (isTrusted(consent)) {
    let redirectTo: string;
    try {
      redirectTo = await acceptConsent(
        hydra,
        consentChallenge,
        grant,
        acceptedIdToken(opsGate, subjectGate),
        signIn,
      );
    } catch {
      return { errorCode: "provider_unavailable" };
    }
    // Only an operator-trusted third-party client's first grant is reported
    // here: every other trusted consent is a remembered or a platform one.
    reportGrant(request, consent);
    return Response.redirect(redirectTo, 302);
  }

  // Every other consent needs the page.
  if (silent) return consentRequired();

  const clientID = consent.client?.client_id ?? "";
  return {
    challenge: consentChallenge,
    clientId: clientID,
    clientName: consent.client?.client_name || clientID,
    // client_uri comes from the client's own record and is rendered as a
    // live anchor href on the consent screen. Pass it through safeHttpHref so a
    // javascript:/data:/other non-http(s) scheme becomes undefined and the view
    // renders inert text instead of a hostile link (round-21 finding 5).
    clientUri: safeHttpHref(consent.client?.client_uri),
    platformClient: platformClient(consent),
    deviceLogin: isDeviceLogin(consent.request_url),
    redirectOrigin: consentRedirectOrigin(consent),
    // An agent client's page lists what it will be granted (w4/m743 t004),
    // which can be more than it asked for.
    scopes: agentClient(consent)
      ? grant.scope
      : (consent.requested_scope ?? []),
    audiences: grant.audience,
    csrfToken: consentCsrfToken(consentChallenge, session.id),
    retryAfterFailure: url.searchParams.has(RETRY_PARAM),
    remembered: clientIdentityAssured(consent),
    account: accountOf(session),
    switchAccountUrl: switchAccountURL(consent),
    chooseAccount:
      authorizeURL(consent)?.searchParams.get(SELECT_ACCOUNT_HINT.name) ===
      SELECT_ACCOUNT_HINT.value,
  };
}

/**
 * The human's decision (POST from the consent page's form). Deny-by-default:
 * cross-site, session-less, mis-bound, or stale requests never reach an accept
 * call; one from a page that is no longer current goes back to the GET, which
 * says why. Only Hydra-returned `redirect_to` values are ever redirected to — no
 * caller-supplied URL is honored anywhere in this file.
 */
// CONSENT_BODY_MAX bounds a consent-decision body. The decision form carries
// only a challenge + decision + csrf token, so anything larger is abuse; capping
// it before request.formData() allocates stops a non-browser client from OOM-ing
// the dashboard pod (codex-security #11).
const CONSENT_BODY_MAX = 1 << 16; // 64 KiB

export async function handleConsentDecision(
  request: Request,
): Promise<Response> {
  const url = new URL(request.url);
  const refuse = (why: string) => new Response(why, { status: 403 });

  if (!isSameOrigin(request, url)) {
    return refuse("consent refused: cross-site decision");
  }

  // Authenticate before buffering the body: an unauthenticated request is
  // refused before request.formData() allocates anything (codex-security #11).
  // The form's address names the challenge too, so the person still gets back to
  // the page: the GET asks for the sign-in, or says that nobody can check it.
  const shown = url.searchParams.get("consent_challenge");
  const state = await sessionFor(request);
  if (state === "unknown") {
    return shown
      ? redirectToConsent(shown, { [RETRY_PARAM]: "1" })
      : refuse("consent refused: could not check session");
  }
  const { session } = state;
  if (!session) {
    return shown
      ? redirectToConsent(shown)
      : refuse("consent refused: no session");
  }

  // Early fast-reject on a declared oversize, then stream-bound the real read:
  // a chunked/HTTP-2 body omits Content-Length (a length-only guard would see 0
  // and buffer it all), so the cap is enforced while reading (codex-security #11).
  const contentLength = Number(request.headers.get("content-length") ?? 0);
  if (!Number.isFinite(contentLength) || contentLength > CONSENT_BODY_MAX) {
    return new Response("consent decision too large", { status: 413 });
  }

  let form: FormData;
  try {
    form = await readBoundedFormData(request, CONSENT_BODY_MAX);
  } catch (err) {
    if (err instanceof BodyTooLargeError) {
      return new Response("consent decision too large", { status: 413 });
    }
    return new Response("malformed consent decision", { status: 400 });
  }
  const consentChallenge = String(form.get("consent_challenge") ?? "");
  const decision = String(form.get("decision") ?? "");
  const csrfToken = String(form.get("csrf_token") ?? "");
  if (
    !consentChallenge ||
    (decision !== "approve" && decision !== "deny") ||
    !csrfToken
  ) {
    return new Response("malformed consent decision", { status: 400 });
  }

  if (alreadyAnswered(request, consentChallenge)) {
    return redirectToConsent(consentChallenge);
  }

  const hydra = hydraAdmin();
  if (!hydra) {
    return redirectToConsentError(consentChallenge, "not_configured");
  }

  // Bounces a decision that did not count back to the consent page, which says
  // so (the challenge is still live — deciding again is the right move).
  const retry = () =>
    redirectToConsent(consentChallenge, { [RETRY_PARAM]: "1" });

  let consent: OAuth2ConsentRequest;
  try {
    consent = await hydra.getOAuth2ConsentRequest({ consentChallenge });
  } catch {
    // The GET looks it up again, and says what became of it.
    return redirectToConsent(consentChallenge);
  }
  // Another account signed in since the page was shown. Before the token, which
  // covers the session's id and so never matches then.
  if (consent.subject && consent.subject !== session.identity?.id) {
    return redirectToConsent(consentChallenge);
  }
  // The same account may have signed out and in again since: the page comes back
  // with this session's token.
  if (!csrfTokenMatches(csrfToken, consentChallenge, session.id)) {
    return retry();
  }
  // Not a decision to take here: the GET accepts it or asks again.
  if (skippedConsent(consent)) return redirectToConsent(consentChallenge);
  if (!pkceSatisfied(consent)) {
    return redirectToConsentError(consentChallenge, "pkce_required");
  }
  const granted = consentGrant(consent);
  if ("invalidTarget" in granted) {
    try {
      return Response.redirect(
        await rejectInvalidTarget(hydra, consentChallenge),
        303,
      );
    } catch {
      // The GET refuses it again, and says so when it cannot.
      return redirectToConsent(consentChallenge);
    }
  }
  const { grant } = granted;
  if (!audienceScopeSatisfied(grant)) {
    return redirectToConsentError(consentChallenge, "scope_required");
  }

  // docs/ADR088 §4: the ops-workspace gate guards the human path too — the
  // SAME resolveOpsGate the headless path runs (the pkceSatisfied precedent),
  // so the "headless and human paths grant identically" invariant survives. An
  // approve click for an ops-gated client only becomes an accept when the
  // challenge's subject holds a qualifying ops-workspace role in a sign-in the
  // workspace admits; otherwise the approval is converted into the access_denied
  // reject a deny click produces. Note the subject here is still
  // consent.subject, already proven above to match the session's identity.
  // The verified-email gate (w2/m168) runs first, exactly as on the headless
  // path; an unverified approve becomes a reject carrying its own reason, and
  // one whose lookup failed decides nothing.
  const subjectGate: SubjectGate =
    decision === "approve"
      ? await resolveSubjectGate(consent)
      : { verdict: "pass" };
  if (subjectGate.verdict === "unknown") return retry();
  const unverified = subjectGate.verdict === "unverified";
  const signIn = consentSignIn(consent, session);
  const opsGate: OpsGateResult =
    decision === "approve" && !unverified
      ? await resolveOpsGate(consent, signIn)
      : { verdict: "ungated" };

  const refused =
    decision === "deny" || unverified || opsGate.verdict === "deny";
  let description: string | undefined;
  if (unverified) description = UNVERIFIED_EMAIL_DESCRIPTION;
  else if (opsGate.verdict === "deny") description = opsGate.description;
  let redirectTo: string;
  try {
    redirectTo = refused
      ? await rejectConsent(hydra, consentChallenge, description)
      : await acceptConsent(
          hydra,
          consentChallenge,
          grant,
          acceptedIdToken(opsGate, subjectGate),
          signIn,
        );
  } catch {
    return retry();
  }
  if (!refused) reportGrant(request, consent);
  // A device login has no client redirect to take the refusal to: Hydra answers
  // it as bare JSON and tells the waiting device nothing.
  const answer =
    refused && isDeviceLogin(consent.request_url)
      ? redirectToDeviceError("denied")
      : new Response(null, { status: 303, headers: { Location: redirectTo } });
  answer.headers.append(
    "Set-Cookie",
    `${answeredCookie(consentChallenge)}; Path=/auth/consent; Max-Age=${CHALLENGE_LIFETIME_SECONDS}; HttpOnly; Secure; SameSite=Lax`,
  );
  return answer;
}
