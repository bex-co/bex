import type { OAuth2Api, Session } from "@ory/client-fetch";
import {
  DEVICE_VERIFY_PATH,
  hydraAdmin,
  lookupFailure,
} from "@/common/server-fn/hydra-admin";
import { fetchSession } from "@/common/server-fn/session";
import { devicePath } from "@/features/auth/lib/device-code";
import { emailVerificationRequired } from "@/features/onboarding/lib/email-verification";
import {
  passwordSetupPath,
  passwordSetupRequired,
} from "@/features/onboarding/lib/password-setup";
import { buildLoginRedirectHref } from "@/common/apollo/auth-redirect";
import { localRedirect } from "@/common/server-fn/local-redirect";
import { isSameOrigin } from "@/common/server-fn/same-origin";
import {
  BodyTooLargeError,
  readBoundedFormData,
} from "@/common/server-fn/bounded-body";

const RENDER_CLI_CLIENT_ID = "429024F5E608930E2A65EF92591A25CC";
const DESKTOP_CLIENT_ID = "bex-desktop";

/** The device grant is confined to bex's first-party device clients (the CLI
 * and the desktop/editor), plus any operator-registered platform clients
 * (OAUTH_PLATFORM_CLIENTS, comma-separated). Any other client that
 * somehow reached the accept redirect is refused as unexpected. */
function allowedDeviceClients(): Set<string> {
  const allowed = new Set<string>([RENDER_CLI_CLIENT_ID, DESKTOP_CLIENT_ID]);
  for (const id of (process.env.OAUTH_PLATFORM_CLIENTS ?? "").split(",")) {
    const trimmed = id.trim();
    if (trimmed) allowed.add(trimmed);
  }
  return allowed;
}

// The device page's form carries only a user_code + device_challenge, so
// anything past a few KiB is abuse — bound it before buffering (codex-security
// #11): request.formData() has no ceiling and Content-Length can be omitted.
const DEVICE_BODY_MAX = 1 << 14; // 16 KiB

type Hydra = { admin: OAuth2Api; public: string };

function hydraFromEnv(): Hydra | null {
  const admin = hydraAdmin();
  const publicURL = process.env.HYDRA_PUBLIC_URL?.replace(/\/$/, "");
  return admin && publicURL ? { admin, public: publicURL } : null;
}

function error(message: string, status: number): Response {
  return new Response(message, {
    status,
    headers: { "content-type": "text/plain; charset=utf-8" },
  });
}

/** The only device-login state that reaches the browser: what the device page
 * posts back to pair the code (mirrors ConsentView in hydra-consent.ts). */
export type DeviceView = {
  userCode: string;
  challenge: string;
};

/** What a code is made of. Hydra v26.2.0 mints 8 letters and digits unless its
 * own settings say otherwise (docs/ADR012-auth.md §8a). */
const USER_CODE = /^[A-Za-z0-9-]{1,32}$/;

/** What the device page's address, or its form, names. Null unless it is both
 * the code and Hydra's challenge, "malformed" when its code cannot be one. */
function namedCode(
  params: URLSearchParams | FormData,
): DeviceView | "malformed" | null {
  const userCode = String(params.get("user_code") ?? "").trim();
  const challenge = String(params.get("device_challenge") ?? "").trim();
  if (userCode && !USER_CODE.test(userCode)) return "malformed";
  return userCode && challenge ? { userCode, challenge } : null;
}

/** What can go wrong for a person on the device page (w10/m8 t001): each
 * renders inside AuthPageShell, like the page itself. Only what the page's own
 * form never sends stays a plain-text `error()`: a cross-site, malformed or
 * oversized body, and an address that names no code. */
const DEVICE_ERROR_CODES = [
  "missing_code",
  "invalid_code",
  "unconfigured",
  "unexpected_client",
  "denied",
  /** Kratos, or Hydra, could not say: the code may still be good. */
  "session_unavailable",
  "provider_unavailable",
] as const;

export type DeviceErrorCode = (typeof DEVICE_ERROR_CODES)[number];

export type DeviceErrorResult = { errorCode: DeviceErrorCode };

function isDeviceErrorCode(value: string): value is DeviceErrorCode {
  return DEVICE_ERROR_CODES.includes(value as DeviceErrorCode);
}

/** Redirects a POST failure, or a device login denied on the consent page, to
 * the GET endpoint so it renders inside AuthPageShell — the same self-redirect
 * shape hydra-consent.ts's retry mechanism already uses for its own failure
 * path. `retry` is a code that may still be good, for the page's Try again. The
 * way back never skips that button: the page posts by itself, so it would ask
 * again and again for as long as the failure lasts. */
export function redirectToDeviceError(
  code: DeviceErrorCode,
  retry?: DeviceView,
): Response {
  const query = new URLSearchParams({ device_error: code });
  if (retry) {
    query.set("user_code", retry.userCode);
    query.set("device_challenge", retry.challenge);
  }
  return localRedirect(`/auth/device?${query}`, 303);
}

/**
 * Bridge Hydra's RFC 8628 browser verification sequence. The first visit (the
 * verification_uri_complete opened by the CLI) sends the user_code to Hydra's
 * public verifier so Hydra can set its CSRF cookie and mint a device_challenge.
 * Hydra redirects back here with that challenge.
 *
 * Pairing binds the code to this browser and grants nothing: every device login
 * then stops at the consent page, where the signed-in account approves it
 * (hydra-consent.ts). So a signed-in caller's page posts the code straight away
 * (handleDeviceConfirm) and asks for no click of its own. A signed-out visitor
 * is bounced through login with the user code + challenge preserved in the login
 * page's same-origin `next` param (loginFirst below — the consent route's
 * pattern) and comes back here. A session that still owes its password sets it
 * first (docs/ADR012-auth.md §9e).
 *
 * A signed-in caller's state is returned as a `DeviceView` rather than rendered
 * here — the `/auth/device` route hands it to the React component (AuthPageShell
 * chrome, same as every other auth page) as deferred loader context, mirroring
 * the consent route's `ConsentView` handoff.
 */
export async function handleDeviceVerification(
  request: Request,
): Promise<Response | DeviceView | DeviceErrorResult> {
  const requestURL = new URL(request.url);

  // A POST failure (acceptDevicePairing, handleDeviceConfirm) redirects here
  // with this param so the failure renders inside AuthPageShell instead of a
  // bare POST-response body. Takes priority over every other check below.
  const errorParam = requestURL.searchParams.get("device_error");
  if (errorParam && isDeviceErrorCode(errorParam)) {
    return { errorCode: errorParam };
  }

  const userCode = requestURL.searchParams.get("user_code")?.trim();
  const hydra = hydraFromEnv();

  if (!hydra) return { errorCode: "unconfigured" };
  if (!userCode) return { errorCode: "missing_code" };

  const code = namedCode(requestURL.searchParams);
  if (code === "malformed") return { errorCode: "invalid_code" };
  if (!code) {
    const verify = new URL(DEVICE_VERIFY_PATH, hydra.public);
    verify.searchParams.set("user_code", userCode);
    return Response.redirect(verify.toString(), 302);
  }

  const state = await fetchSession(request.headers.get("cookie") ?? "");
  if (state === "unknown") return { errorCode: "session_unavailable" };
  if (!state.session) return loginFirst(code, state.aal2Required);
  return passwordFirst(state.session, code) ?? code;
}

/**
 * Where a session that still owes its password goes before its code is paired:
 * to choose one, then back here. Undefined for every other session. An
 * unverified one owes that first, and the root route's wall takes it there.
 */
function passwordFirst(
  session: Session,
  code: DeviceView,
): Response | undefined {
  if (emailVerificationRequired(session) || !passwordSetupRequired(session)) {
    return undefined;
  }
  return localRedirect(passwordSetupPath(devicePath(code)), 303);
}

/**
 * Where a device verification with no usable session goes: log in, then come
 * back. The user code + device challenge ride the login page's `next` param —
 * the same mechanism the consent route uses for its own challenge
 * (hydra-consent.ts `loginFirst`). No extra signed state is needed: the
 * device_challenge is Hydra-minted, single-use, short-TTL opaque state, and the
 * login page normalizes `next` to a same-origin relative path (safe-next.ts)
 * before it becomes Kratos's return_to. After authenticating, the browser
 * re-enters handleDeviceVerification above — now with a session.
 *
 * A session owing a second factor is a step-up, not a sign-in, so the login
 * page is told so outright (`aal=aal2`), exactly as the consent route does —
 * otherwise the login page would bounce straight back here and loop.
 */
function loginFirst(code: DeviceView, aal2Required: boolean): Response {
  return localRedirect(
    buildLoginRedirectHref(devicePath(code), aal2Required),
    302,
  );
}

/**
 * The device page's POST (same-origin, session-bound): pair the code and
 * continue into the login and consent flow.
 */
export async function handleDeviceConfirm(request: Request): Promise<Response> {
  const url = new URL(request.url);
  if (!isSameOrigin(request, url)) {
    return error("device confirmation refused: cross-site", 403);
  }

  // Authenticate before buffering the body: a request without a full session is
  // answered before request.formData() allocates anything (codex-security #11).
  // The form's address names the code too, so the person still gets back to the
  // page.
  const shown = namedCode(url.searchParams);
  if (shown === "malformed") return redirectToDeviceError("invalid_code");
  const state = await fetchSession(request.headers.get("cookie") ?? "");
  if (state === "unknown") {
    return shown
      ? redirectToDeviceError("session_unavailable", shown)
      : error("device confirmation refused: could not check session", 403);
  }
  // The GET asks for the sign-in, and the root route's wall for the
  // verification: a page that Back restored can be another account's by now.
  if (!state.session || emailVerificationRequired(state.session)) {
    return shown
      ? localRedirect(devicePath(shown), 303)
      : error("device confirmation refused: no verified session", 403);
  }

  let form: FormData;
  try {
    form = await readBoundedFormData(request, DEVICE_BODY_MAX);
  } catch (err) {
    if (err instanceof BodyTooLargeError) {
      return error("device confirmation too large", 413);
    }
    return error("malformed device confirmation", 400);
  }
  const code = namedCode(form);
  if (code === "malformed") return redirectToDeviceError("invalid_code");
  if (!code) return error("missing device code", 400);

  const setPassword = passwordFirst(state.session, code);
  if (setPassword) return setPassword;

  const hydra = hydraFromEnv();
  if (!hydra) return redirectToDeviceError("unconfigured");
  return acceptDevicePairing(hydra, code);
}

/** The code this browser has just paired, for the login page alone, for as long
 * as Hydra keeps one by default. Hydra masks it in the login request, and a
 * device login can only start over from it. It grants nothing. */
const PAIRED_CODE_COOKIE = "bex_device_code";
const PAIRED_CODE_SECONDS = 15 * 60;

/** Where the device login this browser has just paired starts over: the
 * device page, which asks Hydra for a new challenge. Undefined without a code. */
export function pairedDevicePath(request: Request): string | undefined {
  const paired = (request.headers.get("cookie") ?? "")
    .split("; ")
    .find((c) => c.startsWith(`${PAIRED_CODE_COOKIE}=`))
    ?.slice(PAIRED_CODE_COOKIE.length + 1);
  return paired && USER_CODE.test(paired)
    ? `/auth/device?user_code=${paired}`
    : undefined;
}

/** acceptDevicePairing hands the code and its challenge to Hydra's admin API and
 * follows its redirect into the login + consent flow, refusing an unexpected
 * client. */
async function acceptDevicePairing(
  hydra: Hydra,
  code: DeviceView,
): Promise<Response> {
  let redirect: URL;
  try {
    const { redirect_to } = await hydra.admin.acceptUserCodeRequest({
      deviceChallenge: code.challenge,
      acceptDeviceUserCodeRequest: { user_code: code.userCode },
    });
    redirect = new URL(redirect_to);
  } catch (err) {
    return lookupFailure(err) === "expired"
      ? redirectToDeviceError("invalid_code")
      : redirectToDeviceError("provider_unavailable", code);
  }

  const publicOrigin = new URL(hydra.public).origin;
  if (
    redirect.origin !== publicOrigin ||
    !allowedDeviceClients().has(redirect.searchParams.get("client_id") ?? "")
  ) {
    return redirectToDeviceError("unexpected_client");
  }

  return new Response(null, {
    status: 302,
    headers: {
      Location: redirect.toString(),
      "Set-Cookie": `${PAIRED_CODE_COOKIE}=${code.userCode}; Path=/auth/login; Max-Age=${PAIRED_CODE_SECONDS}; HttpOnly; Secure; SameSite=Lax`,
    },
  });
}

export { RENDER_CLI_CLIENT_ID, DESKTOP_CLIENT_ID };
