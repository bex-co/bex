import { spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, describe, expect, it } from "vitest";
import { piCommands } from "../support/pi-commands";

/**
 * A source of its own (w4/785): Render's package is a repository of its own, where `pi install
 * https://github.com/bex-co/bex` clones all of bex-co/bex. packgen writes the tree such a
 * repository, or an npm package, holds at its root (`go run ./hack/plugins -pi-package`). This
 * installs that tree the way Pi installs a git source, `npm install` with Pi's own flags in the
 * clone and the package loaded from there, and asks the real Pi which commands it loaded.
 */
const packageRoot = fileURLToPath(new URL("../..", import.meta.url));
const repoRoot = join(packageRoot, "../../..");
const pi = join(packageRoot, "node_modules/.bin/pi");
const work = mkdtempSync(join(tmpdir(), "pi-bex-own-"));
const tree = join(work, "package");
const agentDir = join(work, "agent");
const source = "https://github.com/bex-co/bex-pi-plugin";
/** The npm install Pi runs in a git source's clone (core/package-manager.js, Pi 1.7.0). */
const piGitInstall = ["install", "--omit=dev", "--legacy-peer-deps", "--no-audit", "--no-fund"];

const env: NodeJS.ProcessEnv = {
  PATH: process.env.PATH,
  HOME: agentDir,
  PI_CODING_AGENT_DIR: agentDir,
};

afterAll(() => rmSync(work, { recursive: true, force: true }));

describe("pi install of a package of its own", () => {
  it("loads bex's skills and the MCP extension from the package's own root", async () => {
    const generate = spawnSync(
      "go",
      ["run", "./hack/plugins", "-pi-package", tree, "-pi-source", source],
      { cwd: join(repoRoot, "lego/cli"), encoding: "utf8" },
    );
    expect(generate.status, generate.stderr).toBe(0);
    expect(readFileSync(join(tree, "README.md"), "utf8")).toContain(`pi install ${source}\n`);

    // From npm's cache when it can: the package's own dependencies, and not Pi's packages, which
    // Pi supplies.
    const deps = spawnSync("npm", [...piGitInstall, "--prefer-offline"], {
      cwd: tree,
      encoding: "utf8",
    });
    expect(deps.status, deps.stderr).toBe(0);
    expect(existsSync(join(tree, "node_modules/pi-mcp-adapter/package.json"))).toBe(true);
    expect(existsSync(join(tree, "node_modules/@earendil-works/pi-coding-agent"))).toBe(false);

    const install = spawnSync(pi, ["install", tree], { cwd: work, env, encoding: "utf8" });
    expect(install.status, install.stderr).toBe(0);

    const loaded = await piCommands(pi, work, env);
    const skills = loaded.filter((c) => c.source === "skill").map((c) => c.name);
    expect(skills.filter((name) => name.startsWith("skill:bex-"))).toHaveLength(20);
    // The extension and its adapter load from the package, outside this checkout.
    expect(loaded.find((c) => c.name === "mcp-auth")?.sourceInfo?.path).toBe(
      join(tree, "src/index.ts"),
    );
    expect(loaded.find((c) => c.name === "mcp")?.sourceInfo?.path).toBe("builtin:mcp");
  }, 300_000);
});
