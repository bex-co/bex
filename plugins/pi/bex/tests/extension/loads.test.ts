import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import piBex from "../../src/index";
import { createFakePi } from "../support/fake-pi";

const adapter = vi.hoisted(() => ({
  createMcpAdapter: vi.fn(),
  extension: vi.fn(),
}));

vi.mock("pi-mcp-adapter", () => ({
  createMcpAdapter: adapter.createMcpAdapter,
}));

describe("pi-bex extension", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubEnv("BEX_API_KEY", "");
    adapter.createMcpAdapter.mockReturnValue(adapter.extension);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("default-exports a single factory, which is what `pi.extensions` loads", () => {
    expect(typeof piBex).toBe("function");
    expect(piBex.length).toBeLessThanOrEqual(1);
  });

  it("hands the isolated bex config to the MCP adapter and invokes it with pi", () => {
    const pi = createFakePi();

    piBex(pi.api);

    expect(adapter.createMcpAdapter).toHaveBeenCalledOnce();
    expect(adapter.createMcpAdapter).toHaveBeenCalledWith({
      config: {
        mcpServers: {
          bex: {
            url: "https://api.bex.co/mcp",
            auth: "oauth",
            oauth: { clientId: "pi" },
            lifecycle: "lazy",
            directTools: false,
          },
        },
      },
    });
    expect(adapter.extension).toHaveBeenCalledOnce();
    expect(adapter.extension.mock.calls[0]?.[0]).toBe(pi.api);
    expect(pi.touched, "the extension itself registers nothing").toEqual([]);
  });

  it("reads BEX_API_KEY from the process environment when pi loads it", () => {
    vi.stubEnv("BEX_API_KEY", "bex_present");
    const pi = createFakePi();

    piBex(pi.api);

    expect(adapter.createMcpAdapter).toHaveBeenCalledWith({
      config: expect.objectContaining({
        mcpServers: {
          bex: expect.objectContaining({ auth: "bearer", bearerTokenEnv: "BEX_API_KEY" }),
        },
      }),
    });
  });

  it("creates a fresh adapter extension when pi re-invokes it on reload", () => {
    const pi = createFakePi();
    const firstLoad = vi.fn();
    const secondLoad = vi.fn();
    adapter.createMcpAdapter.mockReturnValueOnce(firstLoad).mockReturnValueOnce(secondLoad);

    piBex(pi.api);
    piBex(pi.api);

    expect(adapter.createMcpAdapter).toHaveBeenCalledTimes(2);
    expect(firstLoad).toHaveBeenCalledOnce();
    expect(firstLoad.mock.calls[0]?.[0]).toBe(pi.api);
    expect(secondLoad).toHaveBeenCalledOnce();
    expect(secondLoad.mock.calls[0]?.[0]).toBe(pi.api);
  });
});
