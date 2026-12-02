/**
 * Consumer-facing contract used by the typecheck.
 *
 * pi-mcp-adapter publishes raw TypeScript as its `types` entry, which makes TypeScript check the
 * dependency's implementation with this project's compiler settings. The typecheck-only tsconfig
 * maps the package to this narrow public factory seam; Pi still loads the real package at runtime.
 */
declare module "pi-mcp-adapter" {
  type ExtensionAPI = import("@earendil-works/pi-coding-agent").ExtensionAPI;
  type BexMcpConfig = import("../src/mcp").BexMcpConfig;

  export interface McpAdapterOptions {
    config?: BexMcpConfig;
    configPath?: string;
  }

  export function createMcpAdapter(options?: McpAdapterOptions): (pi: ExtensionAPI) => void;
}
