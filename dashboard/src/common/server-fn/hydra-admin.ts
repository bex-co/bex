import {
  Configuration,
  OAuth2Api,
  ResponseError,
  type OAuth2ConsentSession,
} from "@ory/client-fetch";

/** How long Hydra may take for one call, its body included. Node's fetch waits
 * 300 s on its own, and the person looks at a blank tab meanwhile. */
const HYDRA_DEADLINE_MS = 5_000;

/**
 * Hydra's admin API (`HYDRA_ADMIN_URL`, e.g. in-cluster
 * http://hydra-admin.auth.svc:4445), or null when the deployment has not set
 * it. SERVER-ONLY: imported by the OAuth2 server modules (login, consent,
 * device, connected agents), which their routes load with a dynamic import
 * inside a server handler, so neither the client nor the env reaches the
 * browser.
 *
 * An accept or a reject that runs out of time may have reached Hydra. That
 * decides nothing by itself: Hydra v26.2.0 records a decision only when the
 * browser follows the redirect it answers with, so the person may decide again.
 */
export function hydraAdmin(): OAuth2Api | null {
  const admin = process.env.HYDRA_ADMIN_URL?.replace(/\/$/, "");
  if (!admin) return null;
  return new OAuth2Api(
    new Configuration({
      basePath: admin,
      fetchApi: (url, init) =>
        fetch(url, { ...init, signal: AbortSignal.timeout(HYDRA_DEADLINE_MS) }),
    }),
  );
}

/** Why Hydra did not answer for a challenge or a device code. Hydra v26.2.0
 * answers 401 for an expired challenge, 404 for one it does not know and 400
 * for a code it cannot pair. */
export function lookupFailure(
  err: unknown,
): "expired" | "provider_unavailable" {
  return err instanceof ResponseError && err.response.status < 500
    ? "expired"
    : "provider_unavailable";
}

/**
 * The authorize request at `requestURL`, or undefined when its query may not
 * read here as it read at Hydra. Hydra reads it with Go's `url.ParseQuery`,
 * which leaves out a pair holding a malformed percent-escape or a `;` where
 * `URLSearchParams` keeps it. A request object (`request`, `request_uri`) and a
 * POST authorize carry parameters the query does not show, and every authorize
 * request names its `client_id`. So each read of an authorize parameter in the
 * login and consent routes goes through here, and what it cannot read is a no.
 * A device login's request URL is no authorize request: callers that take one
 * check isDeviceLogin first.
 */
export function readableAuthorizeURL(
  requestURL: string | undefined,
): URL | undefined {
  if (!requestURL || !URL.canParse(requestURL)) return undefined;
  // eslint-disable-next-line no-control-regex
  if (/[\x00-\x1f\x7f]/.test(requestURL)) return undefined;
  const url = new URL(requestURL);
  const query = url.search.slice(1);
  if (url.hash || query.includes(";") || /%(?![0-9A-Fa-f]{2})/.test(query)) {
    return undefined;
  }
  const params = url.searchParams;
  if (!params.get("client_id")) return undefined;
  if (params.has("request") || params.has("request_uri")) return undefined;
  return url;
}

/** Whether the authorize request at `requestURL` carries this `prompt` value
 * (OIDC Core §3.1.2.1): `login` for a fresh sign-in, `consent` for the page
 * again, `none` for no page. False when it cannot be read. */
export function asksPrompt(
  requestURL: string | undefined,
  value: "login" | "consent" | "none",
): boolean {
  return (
    readableAuthorizeURL(requestURL)?.searchParams.getAll("prompt") ?? []
  ).some((p) => p.split(" ").includes(value));
}

/** Hydra's RFC 8628 verification path: the request URL of a device login's
 * login and consent requests, which carry no authorize parameters. */
export const DEVICE_VERIFY_PATH = "/oauth2/device/verify";

/** Whether an RFC 8628 device login asks: `bex login` or `render login`. */
export function isDeviceLogin(requestURL: string | undefined): boolean {
  return (
    !!requestURL &&
    URL.canParse(requestURL) &&
    new URL(requestURL).pathname === DEVICE_VERIFY_PATH
  );
}

/** The error_description of a `prompt=none` request that needs a sign-in. */
export const LOGIN_REQUIRED_DESCRIPTION =
  "The request needs the user to sign in, and prompt=none allows no page";

/** Hydra's largest page. */
const CONSENT_PAGE_SIZE = 500;

/** The `page_token` of a Link header's rel="next" entry, if it has one. */
function nextPageToken(link: string | null): string | undefined {
  const next = link?.match(/<([^>]*)>\s*;\s*rel="next"/)?.[1];
  if (!next) return undefined;
  // Hydra sends a relative URL, and only its token is read.
  const token = new URL(next, "http://hydra").searchParams.get("page_token");
  if (!token) throw new Error("Hydra sent a next page without its token");
  return token;
}

/**
 * Every consent a person gave and has not revoked, across all of Hydra's pages.
 * Hydra leaves out one it accepted on the strength of an earlier one (`skip`).
 * Throws when any page cannot be read: a short list is never passed off as the
 * whole one.
 */
export async function listConsentSessions(
  hydra: OAuth2Api,
  subject: string,
): Promise<OAuth2ConsentSession[]> {
  const sessions: OAuth2ConsentSession[] = [];
  let pageToken: string | undefined;
  do {
    const page = await hydra.listOAuth2ConsentSessionsRaw({
      subject,
      pageSize: CONSENT_PAGE_SIZE,
      pageToken,
    });
    sessions.push(...(await page.value()));
    pageToken = nextPageToken(page.raw.headers.get("link"));
  } while (pageToken);
  return sessions;
}
