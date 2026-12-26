export const MOBILE_CLIENT_ID = "bex-mobile";
// ACCEPTED-RISK / DO NOT "HARDEN" BACK TO AN HTTPS UNIVERSAL LINK.
// The OAuth callback is a private-use custom scheme (RFC 8252, single slash),
// not `https://dashboard.bex.co/oauth2redirect`. This is a deliberate, reviewed
// choice — see docs/ADR012-auth.md § "Mobile OAuth redirect (accepted risk)".
// Why: an https universal link does NOT return to the app from inside
// ASWebAuthenticationSession / Custom Tabs, and never fires in Expo Go or the
// iOS Simulator; commit 9081fbdb switched to https to satisfy an audit but left
// the AASA/assetlinks empty and added no dashboard /oauth2redirect route, which
// dead-ended every fresh login at a 404. A custom scheme can in theory be
// claimed by another app; we accept that residual risk (PKCE S256 + state +
// nonce + exact-URI checks in session-validation.ts bound the exposure) in
// exchange for a callback that actually works. If you must move to https, you
// MUST first: populate the AASA/assetlinks, add a dashboard /oauth2redirect
// route that bridges to a custom scheme, and re-test in a real signed build.
export const MOBILE_REDIRECT_URI = "co.bex.mobile:/oauth2redirect";
export const DEFAULT_OAUTH_AUDIENCE = "https://api.bex.co/mcp";

export type MobileConfig = {
  apiOrigin: string;
  graphqlUrl: string;
  dashboardOrigin: string;
  oauthIssuer: string;
  oauthClientId: string;
  oauthAudience: string;
  oauthRedirectUri: string;
  easProjectId?: string | null;
};

// Each name is read as a literal `process.env.NAME`: a release build replaces
// exactly that with the value, and at run time its `process.env` has none.
const buildEnvironment = {
  EXPO_PUBLIC_BEX_API_URL: process.env.EXPO_PUBLIC_BEX_API_URL,
  EXPO_PUBLIC_BEX_DASHBOARD_URL: process.env.EXPO_PUBLIC_BEX_DASHBOARD_URL,
  EXPO_PUBLIC_BEX_OAUTH_ISSUER: process.env.EXPO_PUBLIC_BEX_OAUTH_ISSUER,
  EXPO_PUBLIC_BEX_OAUTH_CLIENT_ID: process.env.EXPO_PUBLIC_BEX_OAUTH_CLIENT_ID,
  EXPO_PUBLIC_BEX_OAUTH_AUDIENCE: process.env.EXPO_PUBLIC_BEX_OAUTH_AUDIENCE,
  EXPO_PUBLIC_EAS_PROJECT_ID: process.env.EXPO_PUBLIC_EAS_PROJECT_ID,
};

type Environment = Partial<typeof buildEnvironment>;

function parseOrigin(
  name: string,
  raw: string,
  allowLocalHttp: boolean,
): string {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    throw new Error(`${name} must be an absolute URL`);
  }
  const local = url.hostname === "localhost" || url.hostname === "127.0.0.1";
  if (url.protocol !== "https:" && !(allowLocalHttp && local)) {
    throw new Error(`${name} must use HTTPS`);
  }
  if (url.username || url.password || url.search || url.hash) {
    throw new Error(`${name} must not include credentials, query, or fragment`);
  }
  return url.origin;
}

function parseResource(name: string, raw: string, allowLocalHttp: boolean) {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    throw new Error(`${name} must be an absolute URL`);
  }
  const local = url.hostname === "localhost" || url.hostname === "127.0.0.1";
  if (url.protocol !== "https:" && !(allowLocalHttp && local)) {
    throw new Error(`${name} must use HTTPS`);
  }
  if (url.username || url.password || url.search || url.hash) {
    throw new Error(`${name} must not include credentials, query, or fragment`);
  }
  return `${url.origin}${url.pathname === "/" ? "" : url.pathname.replace(/\/$/, "")}`;
}

export function readMobileConfig(
  env: Environment = buildEnvironment,
  allowLocalHttp = typeof __DEV__ !== "undefined" && __DEV__,
): MobileConfig {
  const apiOrigin = parseOrigin(
    "EXPO_PUBLIC_BEX_API_URL",
    env.EXPO_PUBLIC_BEX_API_URL ?? "https://api.bex.co",
    allowLocalHttp,
  );
  const dashboardOrigin = parseOrigin(
    "EXPO_PUBLIC_BEX_DASHBOARD_URL",
    env.EXPO_PUBLIC_BEX_DASHBOARD_URL ?? "https://dashboard.bex.co",
    allowLocalHttp,
  );
  const oauthIssuer = parseOrigin(
    "EXPO_PUBLIC_BEX_OAUTH_ISSUER",
    env.EXPO_PUBLIC_BEX_OAUTH_ISSUER ?? "https://oauth.bex.co",
    allowLocalHttp,
  );
  const oauthClientId = env.EXPO_PUBLIC_BEX_OAUTH_CLIENT_ID ?? MOBILE_CLIENT_ID;
  if (!/^[A-Za-z0-9._~-]{1,128}$/.test(oauthClientId)) {
    throw new Error("EXPO_PUBLIC_BEX_OAUTH_CLIENT_ID is invalid");
  }
  const oauthAudience = parseResource(
    "EXPO_PUBLIC_BEX_OAUTH_AUDIENCE",
    env.EXPO_PUBLIC_BEX_OAUTH_AUDIENCE ?? `${apiOrigin}/mcp`,
    allowLocalHttp,
  );
  return {
    apiOrigin,
    graphqlUrl: `${apiOrigin}/graphql`,
    dashboardOrigin,
    oauthIssuer,
    oauthClientId,
    oauthAudience,
    oauthRedirectUri: MOBILE_REDIRECT_URI,
    easProjectId: env.EXPO_PUBLIC_EAS_PROJECT_ID?.trim() || null,
  };
}

export const mobileConfig = readMobileConfig();
