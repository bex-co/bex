// The SSR security headers, built once from the Vite config's env
// (vite.config.ts) and kept here so the policy is testable. The one part that
// changes per response, a document's script nonce, is written in by the
// response-header plugin (`withScriptNonce`).

import { ASSETS_DIR } from "./assets-paths";

// The production attachments bucket endpoint (ADR095); override with
// VITE_AGENT_ATTACHMENTS_ORIGIN for another store.
export const DEFAULT_ATTACHMENTS_ORIGIN =
  "https://s3.eu-central-2.wasabisys.com";

/** The headers (lowercase) `buildSecurityHeaders` can emit. The response-header
 * plugin copies exactly these onto a response the route rules missed; a test
 * keeps the list equal to what the builder emits. */
export const SECURITY_HEADER_NAMES: ReadonlySet<string> = new Set([
  "x-content-type-options",
  "x-frame-options",
  "content-security-policy",
  "content-security-policy-report-only",
  "strict-transport-security",
]);

/** The response header through which the SSR renderer (`src/start.ts`) hands
 * the response-header plugin the nonce its document's scripts carry. The
 * plugin removes it and writes the nonce into the response's strict policy. */
export const CSP_NONCE_HEADER = "x-bex-csp-nonce";

/**
 * `policy` with `nonce` among its script sources, when its `script-src` has
 * `'strict-dynamic'`. Such a policy runs no script without a nonce (its host
 * sources only serve browsers that predate `'strict-dynamic'`), so a document
 * needs its own; a policy without it is returned unchanged, because a nonce
 * there would switch off its `'unsafe-inline'`.
 */
export function withScriptNonce(policy: string, nonce: string): string {
  return policy
    .split("; ")
    .map((directive) =>
      directive.startsWith("script-src ") &&
      directive.split(" ").includes("'strict-dynamic'")
        ? directive.replace("script-src ", `script-src 'nonce-${nonce}' `)
        : directive,
    )
    .join("; ");
}

// The production bex-api's browser-facing Web Shell WebSocket (BEX_SHELL_WS_URL,
// pinned by scripts/gitops-validate.sh); override with VITE_SHELL_WS_URL.
export const DEFAULT_SHELL_WS_URL = "wss://ssh.bex.co/shell";

const GOOGLE_TAG_MANAGER = "https://*.googletagmanager.com";

// A person's default avatar is their Gravatar, fetched by the browser from
// Render's own URL shape (w1/m648, docs/render-artifacts/avatars.md); it
// answers 404 rather than redirecting when there is none.
export const GRAVATAR_ORIGIN = "https://en.gravatar.com";

// The inbound IP rules editors ask Render's own IPv4-only lookup for the
// viewer's address so "Use my IP address" fills `<address>/32` (w4/759).
// dashboard.bex.co and api.bex.co sit behind dual-stack Cloudflare (AAAA
// records), so a first-party trace or echo sees IPv6 for dual-stack browsers
// while tenant hosts publish A records only; api.ipify.org publishes A records
// alone and works on self-hosted installations without Cloudflare.
export const IPIFY_ORIGIN = "https://api.ipify.org";

/** The first-party URLs the browser connects to besides the Kratos origin. All
 * come from the build env (vite.config.ts); a relative or missing one is the
 * page's own origin or unknown. */
export interface ConnectURLs {
  apiURL?: string;
  agentStreamURL?: string;
  shellWsURL?: string;
  /** GA4 is configured (VITE_GA_MEASUREMENT_ID): Google's documented GA4 CSP
   * origins join script-src, img-src and connect-src. */
  googleAnalytics?: boolean;
}

function originOf(url: string | undefined): string | undefined {
  if (!url) return undefined;
  try {
    return new URL(url).origin;
  } catch {
    return undefined; // a path such as "/graphql": the page's own origin
  }
}

/** The production connect-src: the page itself, Kratos, bex-api (GraphQL, REST,
 * the attachment upload, the agent stream and the live-log SSE), the Web Shell
 * WebSocket, Stripe.js's API (https://docs.stripe.com/security/guide, read
 * 2026-11-14), Cloudflare's beacon and ipify (Render's IPv4-only lookup for
 * "Use my IP address" in inbound IP rules editors, w4/759). The attachments bucket is absent on
 * purpose: the browser uploads through bex-api, downloads by navigating to the
 * presigned URL and shows thumbnails as images, so the bucket is img-src only.
 * Link is absent too: the account's Payment Element offered cards only when a
 * QA sweep of every flow ran against the real origins (w21/083); if Link is
 * ever enabled in Stripe, add `https://link.com https://*.link.com` here.
 * Undefined without an API origin to name (a build with a relative or no
 * VITE_API_URL): the caller keeps the wide list. */
function narrowedConnectSources(
  kratosPublicURL: string,
  connect: ConnectURLs,
): string | undefined {
  const api = originOf(connect.apiURL);
  if (!api) return undefined;
  const origins = new Set(["'self'", api]);
  for (const url of [
    kratosPublicURL,
    connect.agentStreamURL,
    connect.shellWsURL || DEFAULT_SHELL_WS_URL,
  ]) {
    const origin = originOf(url);
    if (origin) origins.add(origin);
  }
  origins.add("https://api.stripe.com");
  origins.add("https://cloudflareinsights.com");
  origins.add(IPIFY_ORIGIN);
  if (connect.googleAnalytics) {
    origins.add("https://*.google-analytics.com");
    origins.add("https://*.analytics.google.com");
    origins.add(GOOGLE_TAG_MANAGER);
    // gtag.js retries aborted unload hits (`gaf=1`) to this exact path; keep it
    // path-scoped (no trailing `/`) so other paths on www.google.com stay blocked.
    origins.add("https://www.google.com/g/collect");
  }
  return `connect-src ${[...origins].join(" ")}`;
}

export function buildSecurityHeaders(
  kratosPublicURL: string,
  kratosProxyTarget: string,
  attachmentsOrigin: string = DEFAULT_ATTACHMENTS_ORIGIN,
  connect: ConnectURLs = {},
): Record<string, string> {
  // Kratos's settings/login flows return a UiNodeScriptAttributes node
  // (`<script src="{KRATOS_PUBLIC_URL}/.well-known/ory/webauthn.js">`) that Ory
  // Elements injects to drive WebAuthn. A local same-origin proxy still receives
  // node URLs built from Kratos's upstream base URL, so dev must allow both
  // origins while production only exposes the browser-facing one.
  const scriptOrigins = new Set([new URL(kratosPublicURL).origin]);
  // Cloudflare Web Analytics injects its beacon <script> into the HTML at the
  // edge (the zone proxies dashboard.bex.co); without this origin the browser
  // logs a CSP violation on every full document load.
  scriptOrigins.add("https://static.cloudflareinsights.com");
  if (process.env.NODE_ENV !== "production") {
    scriptOrigins.add(new URL(kratosProxyTarget).origin);
  }
  // Uploaded avatars are served by bex-api itself (GET /v1/avatars/<key>);
  // a relative or missing API URL is the page's own origin, which 'self'
  // already covers.
  const imgOrigins = [new URL(attachmentsOrigin).origin, GRAVATAR_ORIGIN];
  const apiOrigin = originOf(connect.apiURL);
  if (apiOrigin) imgOrigins.push(apiOrigin);
  if (connect.googleAnalytics) {
    scriptOrigins.add(GOOGLE_TAG_MANAGER);
    imgOrigins.push("https://*.google-analytics.com", GOOGLE_TAG_MANAGER);
  }

  const production = process.env.NODE_ENV === "production";
  // Production names the origins the app reaches. A build that cannot name its
  // API origin keeps the wide https:/wss: list rather than refuse the API.
  // Outside production, connect-src also allows plain-http localhost:
  // `yarn dev:local` (the fast frontend loop) points
  // VITE_API_URL straight at local-bex.mjs's wide-open-CORS stub on a different
  // port (:8099) rather than through apiDevProxy's same-origin tunnel — without
  // this the CSP silently blocks that fetch and every page hangs on "Select a
  // workspace".
  const connectSrc = production
    ? (narrowedConnectSources(kratosPublicURL, connect) ??
      "connect-src 'self' https: wss:")
    : "connect-src 'self' https: wss: http://localhost:* http://127.0.0.1:* ws://localhost:* ws://127.0.0.1:*";

  const scriptHosts = `https://js.stripe.com ${[...scriptOrigins].join(" ")}`;
  const policy = (scriptSrc: string, extra: string[] = []) =>
    [
      "default-src 'self'",
      scriptSrc,
      // Inline styles come from Tailwind and shadcn/Radix.
      "style-src 'self' 'unsafe-inline'",
      // Agent-session attachment thumbnails load from presigned URLs on the
      // attachments bucket's own origin (ADR095 D7); avatars from bex-api and
      // Gravatar (w1/m648).
      `img-src 'self' data: https://*.stripe.com ${imgOrigins.join(" ")}`,
      "font-src 'self'",
      connectSrc,
      "frame-src https://js.stripe.com https://hooks.stripe.com",
      "frame-ancestors 'none'",
      // No <base> element is used, so an injected one cannot re-root the page's
      // relative URLs. `form-action` is deliberately absent: Chrome applies it to
      // the redirect chain after a form POST, and the consent and device
      // decisions redirect to an OAuth client's own callback.
      "base-uri 'self'",
      ...extra,
    ].join("; ");

  const headers: Record<string, string> = {
    "X-Content-Type-Options": "nosniff",
    "X-Frame-Options": "DENY",
    // TanStack Start SSR injects inline hydration scripts.
    "Content-Security-Policy": policy(
      `script-src 'self' 'unsafe-inline' ${scriptHosts}`,
    ),
    // The strict script policy, reported while the one above is enforced: a
    // script runs only with its document's per-request nonce (the response
    // plugin writes it in, `withScriptNonce`) or when a script that has one
    // added it. Browsers that predate 'strict-dynamic' use the host list.
    "Content-Security-Policy-Report-Only": policy(
      `script-src 'strict-dynamic' 'self' ${scriptHosts}`,
      ["object-src 'none'"],
    ),
  };
  // HSTS only in production (NODE_ENV=production) — the dashboard runs over
  // plain HTTP in dev, so setting HSTS there would break the dev server.
  if (production) {
    headers["Strict-Transport-Security"] =
      "max-age=63072000; includeSubDomains";
  }
  return headers;
}

/**
 * The Nitro route rules: the security headers on every response, plus a cache
 * policy. Pages are server-rendered for the signed-in user, so they are
 * `private, no-cache` — no shared cache keeps them, and the browser revalidates
 * every load (w4/526; `no-store` would also keep them out of the back/forward
 * cache). Hashed build assets never change, so they are immutable; a miss
 * answers 404 `no-store` (`middleware/assets-miss.ts`). The two
 * app-association documents keep their short public lifetime.
 */
export function buildRouteRules(
  securityHeaders: Record<string, string>,
): Record<string, { headers: Record<string, string> }> {
  const association = {
    ...securityHeaders,
    "Content-Type": "application/json; charset=utf-8",
    "Cache-Control": "public, max-age=300",
  };
  return {
    "/**": {
      headers: { ...securityHeaders, "Cache-Control": "private, no-cache" },
    },
    [`/${ASSETS_DIR}/**`]: {
      headers: {
        ...securityHeaders,
        "Cache-Control": "public, max-age=31536000, immutable",
      },
    },
    // Apple rejects an extensionless association document served as the
    // dashboard's HTML fallback. Exact rules keep both verification resources
    // JSON while preserving the global hardening headers.
    "/.well-known/apple-app-site-association": { headers: association },
    "/.well-known/assetlinks.json": { headers: association },
  };
}
