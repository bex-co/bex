import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, describe, expect, it } from "vitest";
import { piCommands } from "../support/pi-commands";

/**
 * `pi install https://github.com/bex-co/bex` reads the repository's root package.json. This
 * installs the checkout the same way, as a local source, into a Pi with its own agent directory,
 * and asks the real Pi (the dev dependency) over RPC which commands it loaded. A local source is
 * not npm-installed, so the extension resolves pi-mcp-adapter from this package's node_modules.
 */
const packageRoot = fileURLToPath(new URL("../..", import.meta.url));
const repoRoot = join(packageRoot, "../../..");
const pi = join(packageRoot, "node_modules/.bin/pi");
const agentDir = mkdtempSync(join(tmpdir(), "pi-bex-"));

// No provider credentials: the run sends no prompt, and must not reach a model.
const env: NodeJS.ProcessEnv = {
  PATH: process.env.PATH,
  HOME: agentDir,
  PI_CODING_AGENT_DIR: agentDir,
};

afterAll(() => rmSync(agentDir, { recursive: true, force: true }));

describe("pi install of the repository", () => {
  it("loads bex's skills and the MCP extension from the root manifest", async () => {
    const install = spawnSync(pi, ["install", repoRoot], { cwd: agentDir, env, encoding: "utf8" });
    expect(install.status, install.stderr).toBe(0);
    expect(readFileSync(join(agentDir, "settings.json"), "utf8")).toContain("packages");

    const loaded = await piCommands(pi, agentDir, env);
    const skills = loaded.filter((c) => c.source === "skill").map((c) => c.name);
    expect(skills.filter((name) => name.startsWith("skill:bex-"))).toHaveLength(21);
    expect(skills).toContain("skill:bex-deploy");

    // The adapter's sign-in command, from this package's extension.
    const auth = loaded.find((c) => c.name === "mcp-auth");
    expect(auth?.sourceInfo?.path).toBe(join(repoRoot, "plugins/pi/bex/src/index.ts"));
    // A host config keeps Pi's built-in MCP: /mcp stays Pi's own.
    expect(loaded.find((c) => c.name === "mcp")?.sourceInfo?.path).toBe("builtin:mcp");
  }, 120_000);
});
