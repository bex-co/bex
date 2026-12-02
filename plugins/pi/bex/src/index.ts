import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { createMcpAdapter } from "pi-mcp-adapter";
import { buildBexMcpConfig } from "./mcp";

/**
 * bex for the Pi coding agent, adapted from Render's render-pi-plugin (MIT).
 *
 * It ships two things: bex's skills (declared via `pi.skills` in package.json, no code path
 * here) and lazy access to the bex MCP server via `createMcpAdapter(...)(pi)`.
 */
export default function piBex(pi: ExtensionAPI): void {
  createMcpAdapter({ config: buildBexMcpConfig(process.env) })(pi);
}
