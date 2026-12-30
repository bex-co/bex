interface Config {
  apiUrl: string;
  /**
   * bex-api's REST/SSE base as the browser reaches it — `apiUrl` with the
   * `/graphql` suffix removed. bex-api serves GraphQL and the REST paths from
   * the same origin (docs/ADR006-bex-api.md); in production that is the
   * dashboard's own (its edge routes `/graphql` and `/v1/` to bex-api). Consumed
   * by the browser's own calls: the SSE live-log tail (`features/logs`),
   * attachments, the audit export, avatars.
   */
  apiBaseUrl: string;
  /**
   * bex-api's base as an API client reaches it, for the values the dashboard
   * shows people to use outside it: the curl example beside a new API key and
   * the SDK starter code. `VITE_PUBLIC_API_URL` (https://api.bex.co in
   * production), else `apiBaseUrl`.
   */
  publicApiBaseUrl: string;
  /**
   * bex-api's GraphQL URL as the SSR server reaches it: `VITE_SSR_API_URL`,
   * the in-cluster Service in production, or `apiUrl` when that is unset. The
   * browser build holds `apiUrl` here, so the in-cluster address stays in the
   * server bundle.
   */
  ssrApiUrl: string;
  /**
   * bex-api's REST base as the SSR server reaches it: `ssrApiUrl` with the
   * `/graphql` suffix removed, as `apiBaseUrl` is for the browser. Server-only
   * callers: the readiness probe and the consent and Connected agents reports.
   */
  ssrApiBaseUrl: string;
  /**
   * Origin that serves the agent-session conversation stream
   * (`/v1/agent-sessions/{id}/stream`), which authenticates by ticket, not by
   * cookie. In production that is api.bex.co (`VITE_AGENT_STREAM_URL`), where
   * the edge path-routes the stream to the ssh gateway. A LOCAL run has no such
   * edge: bex-api and the gateway are separate origins, so it points straight
   * at the gateway attach listener. Unset, it is `apiBaseUrl`.
   */
  agentStreamBaseUrl: string;
  /**
   * Hydra public issuer (e.g. https://oauth.bex.co). Used to show the
   * client_credentials token endpoint when minting an API key (w4/m105).
   */
  oauthIssuer: string;
  /**
   * `{oauthIssuer}/oauth2/token` — where an API key's client ID and secret
   * can be exchanged for a short-lived token. Optional since w7/m426: the key
   * itself is sent as `Authorization: Bearer`.
   */
  oauthTokenEndpoint: string;
}

const apiUrl = import.meta.env.VITE_API_URL;
// Vite resolves `SSR` at build time, which drops the server branch from the
// browser build.
const ssrApiUrl = import.meta.env.SSR
  ? import.meta.env.VITE_SSR_API_URL || apiUrl
  : apiUrl;
const withoutGraphQLPath = (url: string | undefined) =>
  (url ?? "").replace(/\/graphql\/?$/, "");
const apiBaseUrl = withoutGraphQLPath(apiUrl);
const publicApiBaseUrl =
  (import.meta.env.VITE_PUBLIC_API_URL ?? "").replace(/\/+$/, "") || apiBaseUrl;
const oauthIssuer = (
  import.meta.env.VITE_OAUTH_ISSUER || "https://oauth.bex.co"
).replace(/\/$/, "");

if (import.meta.env.DEV && !apiUrl) {
  console.warn("[Config] VITE_API_URL is not set!");
}

export const config: Config = {
  apiUrl,
  apiBaseUrl,
  publicApiBaseUrl,
  ssrApiUrl,
  ssrApiBaseUrl: withoutGraphQLPath(ssrApiUrl),
  agentStreamBaseUrl: import.meta.env.VITE_AGENT_STREAM_URL || apiBaseUrl,
  oauthIssuer,
  oauthTokenEndpoint: `${oauthIssuer}/oauth2/token`,
};
