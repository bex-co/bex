import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { basename, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { formatSkillsForPrompt, loadSkillsFromDir } from "@earendil-works/pi-coding-agent";
import { describe, expect, it } from "vitest";

/**
 * These tests run the skills through **pi's own loader** rather than re-implementing frontmatter
 * parsing, so its diagnostics are exactly the complaints a user would hit at startup. The skills
 * are bex's pack, which packgen copies here (TestPluginMatchesPack in lego/cli pins the copy).
 */
const skillsDir = fileURLToPath(new URL("../../skills", import.meta.url));

/** Core skills the package must ship, Render's core set under bex's names. */
const REQUIRED = ["bex-deploy", "bex-blueprints", "bex-debug", "bex-monitor", "bex-cli", "bex-mcp"];

/** Pi's documented cap on a skill description. */
const MAX_DESCRIPTION = 1024;

/**
 * Every skill description is concatenated into the system prompt on every request, so the set has
 * a standing context cost. The ceiling is a regression guard, not a target.
 */
const MAX_PROMPT_BLOCK = 20_000;

const loaded = loadSkillsFromDir({ dir: skillsDir, source: "pi-bex" });

function skillDirs(): string[] {
  return readdirSync(skillsDir)
    .filter((name) => !name.startsWith("."))
    .filter((name) => statSync(join(skillsDir, name)).isDirectory());
}

function markdownFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return markdownFiles(path);
    return entry.name.endsWith(".md") ? [path] : [];
  });
}

describe("bex skills", () => {
  it("all load through pi's own loader with zero diagnostics", () => {
    const complaints = loaded.diagnostics.map((d) => `${d.type}: ${d.message} (${d.path ?? "?"})`);
    expect(complaints).toEqual([]);
    expect(loaded.skills.length).toBe(skillDirs().length);
    expect(loaded.skills.length).toBe(20);
  });

  it("ships the core skills", () => {
    const names = loaded.skills.map((skill) => skill.name);
    for (const required of REQUIRED) {
      expect(names, `missing skill: ${required}`).toContain(required);
    }
  });

  it("names every skill after its directory, and namespaces them all under bex-", () => {
    for (const skill of loaded.skills) {
      expect(skill.name, `${skill.filePath} name/directory mismatch`).toBe(basename(skill.baseDir));
      expect(skill.name).toMatch(/^bex-[a-z0-9-]+$/);
    }
  });

  it("gives every skill a real description within pi's 1024-char budget", () => {
    for (const skill of loaded.skills) {
      // A folded-YAML parsing bug shows up here as ">-" or "|", and a stub as a very short body.
      expect(skill.description, `${skill.name} description looks unparsed`).not.toMatch(/^[>|]/);
      expect(skill.description.length, `${skill.name} description too short`).toBeGreaterThan(40);
      expect(skill.description.length, `${skill.name} description over cap`).toBeLessThanOrEqual(
        MAX_DESCRIPTION,
      );
    }
  });

  it("leaves every skill model-invocable", () => {
    for (const skill of loaded.skills) {
      expect(skill.disableModelInvocation, `${skill.name} is hidden from the model`).toBe(false);
    }
  });

  it("resolves every reference and asset link the skills point at", () => {
    const broken: string[] = [];
    let checked = 0;

    for (const dir of skillDirs()) {
      const root = join(skillsDir, dir);
      for (const file of markdownFiles(root)) {
        const text = readFileSync(file, "utf8");
        const links = text.matchAll(
          /(?:\]\(|`)(?:\.\/)?((?:references|assets)\/[A-Za-z0-9._\-/]+\.(?:md|ya?ml|json))/g,
        );
        for (const [, target] of links) {
          checked++;
          // Links are written either from the skill root or relative to the containing file.
          if (!existsSync(join(root, target)) && !existsSync(join(dirname(file), target))) {
            broken.push(`${file.slice(skillsDir.length + 1)} -> ${target}`);
          }
        }
      }
    }

    expect(broken).toEqual([]);
    expect(checked, "reference scan matched nothing: the link pattern has drifted").toBeGreaterThan(
      20,
    );
  });

  it("keeps the standing system-prompt cost bounded", () => {
    const block = formatSkillsForPrompt(loaded.skills);
    for (const required of REQUIRED) {
      expect(block).toContain(required);
    }
    expect(block.length).toBeLessThan(MAX_PROMPT_BLOCK);
  });
});
