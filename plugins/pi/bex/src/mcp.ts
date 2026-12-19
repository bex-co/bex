const BEX_MCP_URL = "https://api.bex.co/mcp";
const BEX_API_KEY_ENV = "BEX_API_KEY";

/**
 * bex's production authorization server publishes no `registration_endpoint` (w31/001), as
 * Render's does not, so dynamic client registration cannot work. The adapter only falls back to
 * registration when `oauth.clientId` is omitted, which is why this MUST stay set.
 *
 * The value is Render's public, pre-registered client ID for Pi, which bex seeds too (w4/m743,
 * scripts/ops/auth-bootstrap-client.sh), matching the sibling plugins' `claude`, `cursor` and
 * `codex`. It is not a secret and there is no client secret: both register it as a public PKCE
 * client.
 */
const BEX_OAUTH_CLIENT_ID = "pi";

export type BexMcpEnvironment = Readonly<Record<string, string | undefined>>;

type BexMcpAuth =
  | { auth: "oauth"; oauth: { clientId: typeof BEX_OAUTH_CLIENT_ID } }
  | { auth: "bearer"; bearerTokenEnv: typeof BEX_API_KEY_ENV };

export interface BexMcpConfig {
  mcpServers: {
    bex: {
      url: typeof BEX_MCP_URL;
      lifecycle: "lazy";
      directTools: false;
    } & BexMcpAuth;
  };
}

/**
 * Build the isolated MCP configuration owned by this package: OAuth with Pi's client ID, or the
 * bex API key in BEX_API_KEY as the bearer (for CI), as Render's reads RENDER_API_KEY.
 *
 * A config handed to `createMcpAdapter()` keeps Pi's built-in MCP support running beside the
 * adapter (pi-mcp-adapter 4.0 and later on Pi 0.99 and later), so the user's own `mcp.json`
 * servers still connect. Render's package pins pi-mcp-adapter 2.19.0, which on current Pi takes
 * `/mcp` over and switches the built-in off.
 *
 * The API key value is deliberately never copied into this object. The adapter resolves it from
 * the environment only when the lazy bex server connects.
 */
export function buildBexMcpConfig(env: BexMcpEnvironment): BexMcpConfig {
  const auth: BexMcpAuth = env[BEX_API_KEY_ENV]
    ? { auth: "bearer" as const, bearerTokenEnv: BEX_API_KEY_ENV }
    : { auth: "oauth" as const, oauth: { clientId: BEX_OAUTH_CLIENT_ID } };

  return {
    mcpServers: {
      bex: {
        url: BEX_MCP_URL,
        lifecycle: "lazy",
        directTools: false,
        ...auth,
      },
    },
  };
}
