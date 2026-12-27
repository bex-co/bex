import { readFileSync, readdirSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { ESLint } from "eslint";
import tseslint from "typescript-eslint";
import { describe, expect, it } from "vitest";

// `yarn lint` refuses a dashboard function above complexity 60 and a stale
// eslint-disable (w7/m1095). These ask ESLint itself, with the real config, so
// dropping the rule, raising its limit, widening its scope to the tests or
// letting a stale disable pass fails here, not at the next review.
const cwd = resolve(import.meta.dirname, "../../..");

// The fixture is linted as a production file with the real config, less the
// type-aware rules: a file that is not on disk has no TypeScript program.
const FIXTURE = "src/features/complexity-fixture.ts";
const eslint = new ESLint({
  cwd,
  overrideConfig: { ...tseslint.configs.disableTypeChecked, files: [FIXTURE] },
});

/** A function whose complexity is 1 + `branches`. */
function functionWithBranches(branches: number): string {
  const ifs = Array.from(
    { length: branches },
    (_, i) => `  if (n === ${i}) return ${i};`,
  );
  return `export function f(n: number): number {\n${ifs.join("\n")}\n  return -1;\n}\n`;
}

async function lint(code: string) {
  const [result] = await eslint.lintText(code, { filePath: FIXTURE });
  return result.messages;
}

describe("the complexity lint", () => {
  it("refuses a function above 60", async () => {
    const messages = await lint(functionWithBranches(60));
    expect(messages).toEqual([
      expect.objectContaining({
        ruleId: "complexity",
        severity: 2,
        message: expect.stringContaining("complexity of 61"),
      }),
    ]);
  });

  it("allows a function at 60", async () => {
    expect(await lint(functionWithBranches(59))).toEqual([]);
  });

  it("counts a whole switch once", async () => {
    const cases = Array.from(
      { length: 70 },
      (_, i) => `    case ${i}: return "${i}";`,
    );
    const code = `export function f(n: number): string {\n  switch (n) {\n${cases.join("\n")}\n    default: return "";\n  }\n}\n`;
    expect(await lint(code)).toEqual([]);
  });

  it("refuses a disable that suppresses nothing", async () => {
    const code =
      "// eslint-disable-next-line complexity -- stale\nexport const f = (n: number) => n;\n";
    expect(await lint(code)).toEqual([
      expect.objectContaining({
        ruleId: null,
        severity: 2,
        message: expect.stringContaining("Unused eslint-disable directive"),
      }),
    ]);
  });

  it("holds production code and leaves tests and generated code out", async () => {
    const complexity = async (path: string) =>
      (await eslint.calculateConfigForFile(path))?.rules?.complexity;
    for (const path of [
      "src/features/services/lib/status.ts",
      "src/features/services/pages/new-service-page.tsx",
      "server/security-headers.ts",
    ]) {
      expect(await complexity(path), path).toEqual([
        2,
        { max: 60, variant: "modified" },
      ]);
    }
    for (const path of [
      "src/features/services/lib/__tests__/status.test.ts",
      "src/test/fake-bex-api.ts",
      "src/common/locales/en.ts",
      "src/routeTree.gen.ts",
    ]) {
      expect(await complexity(path), path).toBeUndefined();
    }
  });
});

// The functions allowed above 60, each with the reason on its disable. A
// function leaves this list when it is split (its disable turns stale and
// fails the lint); one joins it only with a reason a reviewer accepts.
const EXCEPTIONS: Record<string, string[]> = {
  "features/agent-sessions/lib/mapper.ts": ["toAgentSessionView"],
  "features/blueprints/components/blueprint-sync-actions.tsx": [
    "renderFieldUpdateSentence",
  ],
  "features/databases/pages/new-database-page.tsx": ["NewDatabasePage"],
  "features/metrics/components/datastore-metrics-panel.tsx": [
    "DatastoreMetrics",
  ],
  "features/services/components/editable-field-row.tsx": ["EditableFieldRow"],
  "features/services/components/service-environment-editor.tsx": [
    "EnvironmentEditor",
    "EnvDraftItem",
  ],
  "features/services/components/service-settings-page.tsx": ["renderSection"],
  "features/services/lib/status.ts": ["toServiceView"],
};

const SRC = join(cwd, "src");

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory())
      return entry.name === "__tests__" ? [] : sources(path);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name)
      ? [path]
      : [];
  });
}

describe("the complexity exceptions", () => {
  const disables = sources(SRC).flatMap((path) => {
    const text = readFileSync(path, "utf8");
    if (!text.includes("complexity")) return [];
    const lines = text.split("\n");
    return lines.flatMap((line, i) =>
      /eslint-disable(-next-line|-line)?\s+[^*]*\bcomplexity\b/.test(line)
        ? [{ path: relative(SRC, path), line, next: lines[i + 1] ?? "" }]
        : [],
    );
  });

  it("each says why", () => {
    for (const { path, line } of disables) {
      expect(line, path).toMatch(
        /\/\/ eslint-disable-next-line complexity -- \S.{20,}/,
      );
    }
  });

  it("are the reviewed ones", () => {
    const found: Record<string, string[]> = {};
    for (const { path, next } of disables) {
      const name = /function (\w+)|const (\w+)/.exec(next);
      (found[path] ??= []).push(name?.[1] ?? name?.[2] ?? next.trim());
    }
    expect(found).toEqual(EXCEPTIONS);
  });
});
