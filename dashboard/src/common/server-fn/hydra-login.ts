import type {
  AcceptOAuth2LoginRequest,
  OAuth2Api,
  OAuth2LoginRequest,
  Session,
} from "@ory/client-fetch";
import {
  asksPrompt,
  hydraAdmin,
  isDeviceLogin,
  LOGIN_REQUIRED_DESCRIPTION,
} from "@/common/server-fn/hydra-admin";
import { pairedDevicePath } from "@/common/server-fn/hydra-device";
import { localRedirect } from "@/common/server-fn/local-redirect";
import { fetchSession, sessionTimeMs } from "@/common/server-fn/session";
import { hasVerifiedSession } from "@/features/onboarding/lib/email-verification";
import {
  passwordSetupPath,
  passwordSetupRequired,
} from "@/features/onboarding/lib/password-setup";

// A signed-in browser answers its own OAuth2 login challenge (w7/079,
// docs/ADR012-auth.md §7). Hydra sends every authorization to the dashboard
// login page (`urls.login`). Kratos's native `oauth2_provider` bridge accepts
// the challenge itself when Hydra's login request is skippable, which it is
// only for a browser Hydra already remembers. Every other request it turns into
// a re-authentication form (Kratos `createBrowserLoginFlow` sets `refresh` when
// `skip` is false), so a person signed in at the dashboard was asked for their
// password the first time that browser connected an agent or approved
// `bex login`. Render asks a signed-in person for nothing there.
//
// So when the browser holds a live Kratos session at the AAL Kratos requires
// (whoami answers 200 only then, `session.whoami.required_aal`), this accepts
// the challenge against that session, with the body Kratos itself sends for a
// remembered browser (hydra/hydra.go `AcceptLoginRequest`): the identity as
// subject, the session id, `amr` from the session's methods, and `remember`,
// here only until the Kratos session expires. Everything else stays with
// Kratos: a signed-out browser, a skippable request, a client that asked for a
// fresh login (`prompt=login`) or a recent one (`max_age`), a hint naming
// another person, and any request whose parameters this cannot read.
//
// A session whose email is unverified, or that still owes its password (ADR075
// D8), signs nobody in yet: the person finishes that page first, and it comes
// back here with the challenge. A client that allowed no page (`prompt=none`)
// is told `login_required` instead.
//
// Hydra remembers a browser's last account apart from Kratos, so also after its
// session ended. A request it made for that account takes no other: whoever
// signed in or signed up with it was asked for the password again. So a request
// for an account this browser is not signed in to starts over, once Hydra has
// forgotten that account here. Hydra's own revocation of one login session ends
// neither the account's tokens and approvals nor its other browsers, and the
// request is as the client made it: `prompt=none` gets its `login_required` from
// Hydra.
//
// Nothing is granted here. The consent route still decides every grant (on its
// page for an agent, a device login and the platform's own native apps),
// exactly as for a browser Hydra remembers. A challenge accepted for a browser
// that did not start it goes nowhere: Hydra's login verifier checks the login
// CSRF cookie it set on the browser that did.
//
// SERVER-ONLY: reached from the /auth/login route's GET handler through a
// dynamic import, like hydra-consent.ts.

/**
 * Whether the authorize request leaves the login to the session: it did not
 * ask for a fresh login or for one more recent than the session's. Hydra checks
 * neither for a browser it does not remember, so this must. Unreadable
 * parameters are a no: a POST authorize or a request object carries them
 * where the request URL does not show them.
 */
function authorizeAllowsSession(
  requestURL: string,
  authenticatedAt: number | undefined,
  now: number,
): boolean {
  let url: URL;
  try {
    url = new URL(requestURL);
  } catch {
    return false;
  }
  if (isDeviceLogin(requestURL)) return true;

  const params = url.searchParams;
  if (!params.get("client_id")) return false;
  if (params.has("request") || params.has("request_uri")) return false;

  if (asksPrompt(requestURL, "login") || asksPrompt(requestURL, "none")) {
    return false;
  }

  for (const raw of params.getAll("max_age")) {
    if (!/^\d+$/.test(raw) || authenticatedAt === undefined) return false;
    // Zero is prompt=login by another name: no sign-in is recent enough.
    if (Number(raw) === 0) return false;
    if (authenticatedAt + Number(raw) * 1000 < now) return false;
  }
  return true;
}

/**
 * The accept body for a login request this session can answer, or null when
 * Kratos must handle it. Pure, so the rules are tested on their own.
 */
export function sessionLoginAccept(
  login: OAuth2LoginRequest,
  session: Session,
  now: number,
): AcceptOAuth2LoginRequest | null {
  // A browser Hydra remembers: Kratos accepts it with no UI already.
  if (login.skip) return null;

  const identity = session.identity?.id;
  if (!identity || !session.id || session.active === false) return null;
  // Hydra already bound this login to someone: only they may answer it.
  if (login.subject && login.subject !== identity) return null;
  const hinted = login.oidc_context?.id_token_hint_claims?.sub;
  if (hinted !== undefined && hinted !== identity) return null;

  const expiresAt = sessionTimeMs(session.expires_at);
  if (expiresAt === undefined) return null;
  // Hydra reads `remember_for: 0` as forever, so a session with under a second
  // left is not remembered at all, it is left to Kratos.
  const rememberFor = Math.floor((expiresAt - now) / 1000);
  if (rememberFor < 1) return null;

  if (
    !authorizeAllowsSession(
      login.request_url,
      sessionTimeMs(session.authenticated_at),
      now,
    )
  ) {
    return null;
  }

  return {
    subject: identity,
    identity_provider_session_id: session.id,
    amr: (session.authentication_methods ?? []).flatMap((m) =>
      m.method ? [m.method] : [],
    ),
    remember: true,
    remember_for: rememberFor,
  };
}

/**
 * The redirect that makes the same request again: an authorize URL as the client
 * sent it, or a device login from the code this browser has just paired. Null
 * for a request that its address does not repeat (a POST authorize).
 */
function sameRequestAgain(
  requestURL: string,
  request: Request,
): Response | null {
  if (isDeviceLogin(requestURL)) {
    const path = pairedDevicePath(request);
    return path ? localRedirect(path, 302) : null;
  }
  return URL.canParse(requestURL) &&
    new URL(requestURL).searchParams.get("client_id")
    ? Response.redirect(requestURL, 302)
    : null;
}

/**
 * Hydra's redirect back to a client that allowed no page (`prompt=none`),
 * telling it `login_required`; null for any other request, or when Hydra
 * cannot say.
 */
async function refuseSilentLogin(
  hydra: OAuth2Api,
  loginChallenge: string,
): Promise<Response | null> {
  try {
    const login = await hydra.getOAuth2LoginRequest({ loginChallenge });
    if (!asksPrompt(login.request_url, "none")) return null;
    const { redirect_to } = await hydra.rejectOAuth2LoginRequest({
      loginChallenge,
      rejectOAuth2Request: {
        error: "login_required",
        error_description: LOGIN_REQUIRED_DESCRIPTION,
      },
    });
    return Response.redirect(redirect_to, 302);
  } catch {
    return null;
  }
}

/**
 * The /auth/login document request. A redirect to Hydra when this browser's
 * session answers the login challenge, or when Hydra made it for an account the
 * browser is signed out of. A session with a sign-up step left goes to that
 * step, or back to the client when it allowed no page. Else null: the login page
 * renders as before and Kratos takes the challenge. A failure at Hydra is no
 * answer, so the person gets their page.
 */
export async function handleLoginChallenge(
  request: Request,
): Promise<Response | null> {
  const loginChallenge = new URL(request.url).searchParams.get(
    "login_challenge",
  );
  if (!loginChallenge) return null;
  const hydra = hydraAdmin();
  if (!hydra) return null;

  const state = await fetchSession(request.headers.get("cookie") ?? "");
  // Whoever owes a second factor is signed in, as somebody whoami does not name.
  if (state === "unknown" || state.aal2Required) return null;
  const { session } = state;
  const unverified = session !== null && !hasVerifiedSession(session);
  if (session && (unverified || passwordSetupRequired(session))) {
    const refused = await refuseSilentLogin(hydra, loginChallenge);
    if (refused) return refused;
    // The page's root route sends an unverified session to verification, which
    // comes back here with the challenge.
    if (unverified) return null;
    const { pathname, search } = new URL(request.url);
    return new Response(null, {
      status: 302,
      headers: { location: passwordSetupPath(`${pathname}${search}`) },
    });
  }

  try {
    const login = await hydra.getOAuth2LoginRequest({ loginChallenge });
    if (login.skip && login.subject !== session?.identity?.id) {
      const again = sameRequestAgain(login.request_url, request);
      if (!again || !login.session_id) return null;
      await hydra.revokeOAuth2LoginSessions({ sid: login.session_id });
      return again;
    }
    const accept = session && sessionLoginAccept(login, session, Date.now());
    if (!accept) return null;
    const { redirect_to } = await hydra.acceptOAuth2LoginRequest({
      loginChallenge,
      acceptOAuth2LoginRequest: accept,
    });
    return Response.redirect(redirect_to, 302);
  } catch {
    // A stale or used challenge, or Hydra unreachable: the page handles both.
    return null;
  }
}
