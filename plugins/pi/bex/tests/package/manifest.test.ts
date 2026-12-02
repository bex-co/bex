import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const packageRoot = fileURLToPath(new URL("../..", import.meta.url));
const repoRoot = join(packageRoot, "../../..");

interface Manifest {
  name?: string;
  version?: string;
  private?: boolean;
  description?: string;
  license?: string;
  type?: string;
  engines?: { node?: string };
  keywords?: string[];
  pi?: { extensions?: string[]; skills?: string[]; prompts?: string[] };
  scripts?: Record<string, string>;
  dependencies?: Record<string, string>;
  peerDependencies?: Record<string, string>;
  devDependencies?: Record<string, string>;
}

const read = (dir: string) =>
  JSON.parse(readFileSync(join(dir, "package.json"), "utf8")) as Manifest;
const pkg = read(packageRoot);
const root = read(repoRoot);

const PI_CORE = [
  "@earendil-works/pi-coding-agent",
  "@earendil-works/pi-ai",
  "@earendil-works/pi-tui",
];

describe("package manifest", () => {
  it("is discoverable and loadable as a pi package", () => {
    expect(pkg.keywords).toContain("pi-package");
    expect(pkg.type, "pi loads ESM").toBe("module");
    expect(pkg.pi?.extensions).toEqual(["./src/index.ts"]);
    expect(pkg.pi?.skills).toEqual(["./skills"]);
  });

  it("points every declared pi resource path at something that exists", () => {
    // A typo here ships a package that installs cleanly and silently contributes nothing.
    for (const rel of [...(pkg.pi?.extensions ?? []), ...(pkg.pi?.skills ?? [])]) {
      expect(existsSync(join(packageRoot, rel)), `pi manifest path missing: ${rel}`).toBe(true);
    }
  });

  it("declares no prompts, as Render's package does not", () => {
    expect(pkg.pi?.prompts).toBeUndefined();
  });

  it("keeps runtime deps installable under --omit=dev", () => {
    // Pi installs packages with --omit=dev, so anything imported at runtime must be a real
    // dependency and pi core must NOT be, or the install duplicates pi.
    expect(Object.keys(pkg.dependencies ?? {})).toEqual(["pi-mcp-adapter"]);
    expect(pkg.dependencies?.["pi-mcp-adapter"]).toMatch(/^\d+\.\d+\.\d+$/);
    for (const core of PI_CORE) {
      expect(pkg.dependencies?.[core], `${core} must not be a hard dependency`).toBeUndefined();
    }
  });

  it("declares pi core as open-ended peers so pi supplies it at runtime", () => {
    for (const core of [...PI_CORE, "typebox"]) {
      expect(pkg.peerDependencies?.[core], `${core} missing from peerDependencies`).toBe("*");
    }
  });

  it("dev-depends on one pi release so typecheck runs against it", () => {
    const versions = new Set(PI_CORE.map((core) => pkg.devDependencies?.[core]));
    expect(versions.size).toBe(1);
    expect([...versions][0]).toMatch(/^\d+\.\d+\.\d+$/);
  });

  it("has no build step: pi loads TypeScript directly", () => {
    expect(pkg.scripts?.build).toBeUndefined();
    expect(pkg.scripts?.typecheck).toContain("--noEmit");
    expect(existsSync(join(packageRoot, "dist"))).toBe(false);
  });

  it("exposes one verify gate that runs typecheck, lint, and tests", () => {
    const verify = pkg.scripts?.verify ?? "";
    for (const step of ["typecheck", "lint", "test"]) {
      expect(verify, `verify must run ${step}`).toContain(step);
    }
  });

  it("carries bex's MIT license with Render's attribution", () => {
    expect(pkg.license).toBe("MIT");
    const license = readFileSync(join(packageRoot, "LICENSE"), "utf8");
    expect(license).toContain("MIT License");
    expect(license).toContain("https://github.com/render-oss/render-pi-plugin at commit 570cdd6");
    expect(pkg.engines?.node).toBe(">=22.19.0");
  });
});

describe("the repository's root manifest", () => {
  // `pi install https://github.com/bex-co/bex` clones the repository and reads only its root
  // package.json, so the root must point pi at this package and install its runtime deps.
  it("points pi at this package's extension and skills", () => {
    expect(root.keywords).toContain("pi-package");
    expect(root.pi?.extensions).toEqual(["./plugins/pi/bex/src/index.ts"]);
    expect(root.pi?.skills).toEqual(["./plugins/pi/bex/skills"]);
    for (const rel of [...(root.pi?.extensions ?? []), ...(root.pi?.skills ?? [])]) {
      expect(existsSync(join(repoRoot, rel)), `root pi path missing: ${rel}`).toBe(true);
    }
  });

  it("installs the same runtime deps and peers, and nothing for development", () => {
    expect(root.dependencies).toEqual(pkg.dependencies);
    expect(root.peerDependencies).toEqual(pkg.peerDependencies);
    expect(root.devDependencies).toBeUndefined();
    expect(root.scripts).toBeUndefined();
  });

  it("is private and leaves the rest of the repository's JavaScript as it was", () => {
    // No "type": every .js file in the repository outside a package of its own keeps
    // CommonJS semantics; this package's own package.json makes its files ESM.
    expect(root.private).toBe(true);
    expect(root.type).toBeUndefined();
    expect(root.name).toBe(pkg.name);
    expect(root.version).toBe(pkg.version);
  });
});
