import { describe, expect, it } from "vitest";
import { buildBexMcpConfig } from "../../src/mcp";

const BEX_MCP_URL = "https://api.bex.co/mcp";

describe("buildBexMcpConfig", () => {
  it("configures OAuth without requiring credentials", () => {
    const config = buildBexMcpConfig({});

    expect(config.mcpServers.bex).toMatchObject({
      url: BEX_MCP_URL,
      auth: "oauth",
      lifecycle: "lazy",
      directTools: false,
    });
    expect(config.mcpServers.bex).not.toHaveProperty("bearerToken");
    expect(config.mcpServers.bex).not.toHaveProperty("bearerTokenEnv");
  });

  it("sends Render's pre-registered Pi client ID so the adapter never attempts registration", () => {
    // bex's production authorization server advertises no registration_endpoint (w31/001). The
    // adapter only tries dynamic client registration when oauth.clientId is missing, and that
    // attempt fails. bex seeds Render's public client `pi` (w4/m743), so this must stay set.
    const config = buildBexMcpConfig({});

    expect(config.mcpServers.bex.auth).toBe("oauth");
    expect(config.mcpServers.bex).toHaveProperty("oauth.clientId", "pi");
  });

  it("uses a public client, so it carries no client secret", () => {
    expect(JSON.stringify(buildBexMcpConfig({}))).not.toMatch(/clientSecret|client_secret/i);
  });

  it("treats an empty API key as absent", () => {
    const config = buildBexMcpConfig({ BEX_API_KEY: "" });

    expect(config.mcpServers.bex.auth).toBe("oauth");
    expect(config.mcpServers.bex).toHaveProperty("oauth.clientId", "pi");
  });

  it("references BEX_API_KEY without copying its value into config", () => {
    const secret = "bex_key_secret_that_must_not_be_serialized";
    const config = buildBexMcpConfig({ BEX_API_KEY: secret });

    expect(config.mcpServers.bex).toMatchObject({
      auth: "bearer",
      bearerTokenEnv: "BEX_API_KEY",
      lifecycle: "lazy",
      directTools: false,
    });
    expect(config.mcpServers.bex).not.toHaveProperty("bearerToken");
    expect(JSON.stringify(config)).not.toContain(secret);
  });

  it("omits the OAuth client ID on the bearer path, which never runs an OAuth flow", () => {
    const config = buildBexMcpConfig({ BEX_API_KEY: "present" });

    expect(config.mcpServers.bex).not.toHaveProperty("oauth");
  });

  it("never sends a Render API key to bex", () => {
    // RENDER_API_KEY is a Render credential: bex would refuse it, and it must not leave for bex.
    const config = buildBexMcpConfig({ RENDER_API_KEY: "rnd_present" });

    expect(config.mcpServers.bex.auth).toBe("oauth");
    expect(JSON.stringify(config)).not.toContain("RENDER_API_KEY");
  });

  it.each([
    ["OAuth", {}],
    ["bearer", { BEX_API_KEY: "present" }],
  ])("keeps the %s path lazy and proxy-only", (_name, env) => {
    const config = buildBexMcpConfig(env);
    const server = config.mcpServers.bex;

    expect(server.lifecycle).toBe("lazy");
    expect(server.directTools).toBe(false);
  });

  it("isolates the adapter to the bex MCP server", () => {
    const config = buildBexMcpConfig({});

    expect(Object.keys(config)).toEqual(["mcpServers"]);
    expect(Object.keys(config.mcpServers)).toEqual(["bex"]);
    expect(config.mcpServers.bex.url).toBe(BEX_MCP_URL);
  });
});
