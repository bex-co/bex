import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import { parseSource } from "@/test/source-tree";

// A hook that loads languages one after another needs more than vitest's 10 s
// hook default on a busy host: all eight catalogs took about 9 s alone, and
// three gates in a row timed out (w37/035, w37/042). `loadLanguagesBeforeAll`
// (src/test/languages.ts) has the budget; a hook written by hand states it.

const SRC_DIR = join(import.meta.dirname, "../..");
const BUDGET_MS = 60_000;
const HOOKS = new Set(["beforeAll", "beforeEach"]);
const ITERATORS = new Set(["map", "flatMap", "forEach"]);

const isLoop = (node: ts.Node) =>
  ts.isForOfStatement(node) ||
  ts.isForInStatement(node) ||
  ts.isForStatement(node) ||
  ts.isWhileStatement(node) ||
  ts.isDoStatement(node);

const isIteration = (node: ts.Node) =>
  ts.isCallExpression(node) &&
  ts.isPropertyAccessExpression(node.expression) &&
  ITERATORS.has(node.expression.name.text);

/** Whether a hook's callback calls `ensureLanguage` in a loop or an iteration. */
function loadsInALoop(callback: ts.Node): boolean {
  let found = false;
  const visit = (node: ts.Node) => {
    if (found) return;
    if (ts.isIdentifier(node) && node.text === "ensureLanguage") {
      for (let up = node.parent; up && up !== callback; up = up.parent) {
        if (isLoop(up) || isIteration(up)) {
          found = true;
          return;
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(callback);
  return found;
}

const budget = (arg: ts.Expression | undefined) =>
  arg && ts.isNumericLiteral(arg) ? Number(arg.text.replace(/_/g, "")) : 0;

/** `path:line` of every hook in `text` that loads languages in a loop, with its budget. */
function languageLoadHooks(path: string, text: string) {
  const hooks: { at: string; budget: number }[] = [];
  const source = parseSource(path, text);
  const visit = (node: ts.Node) => {
    if (
      ts.isCallExpression(node) &&
      ts.isIdentifier(node.expression) &&
      HOOKS.has(node.expression.text) &&
      node.arguments[0] &&
      loadsInALoop(node.arguments[0])
    ) {
      const line =
        source.getLineAndCharacterOfPosition(node.getStart()).line + 1;
      hooks.push({ at: `${path}:${line}`, budget: budget(node.arguments[1]) });
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return hooks;
}

function everyLanguageLoadHook() {
  const hooks: { at: string; budget: number }[] = [];
  for (const path of readdirSync(SRC_DIR, {
    recursive: true,
    encoding: "utf8",
  })) {
    if (!/\.tsx?$/.test(path) || /^graphql[\\/]/.test(path)) continue;
    const text = readFileSync(join(SRC_DIR, path), "utf8");
    if (text.includes("ensureLanguage")) {
      hooks.push(...languageLoadHooks(path, text));
    }
  }
  return hooks;
}

describe("a hook that loads languages in a loop", () => {
  const hooks = everyLanguageLoadHook();

  it(`has ${BUDGET_MS / 1000} s`, () => {
    const short = hooks
      .filter((hook) => hook.budget < BUDGET_MS)
      .map((hook) => hook.at);
    expect(
      short,
      `Call loadLanguagesBeforeAll() from @/test/languages, or give the hook ${BUDGET_MS} as its second argument:\n${short.join("\n")}`,
    ).toEqual([]);
  });

  it("is found in the shared helper", () => {
    expect(hooks.map((hook) => hook.at.replace(/:\d+$/, ""))).toContain(
      "test/languages.ts",
    );
  });

  it("is told apart from a hook that loads one language", () => {
    const sample = `
      beforeAll(async () => {
        for (const lang of SUPPORTED_LANGUAGES) await ensureLanguage(lang);
      });
      beforeEach(() => Promise.all(["de", "ja"].map(ensureLanguage)), 60_000);
      beforeAll(async () => {
        await ensureLanguage("de");
      });
      it("loads every language", async () => {
        for (const lang of SUPPORTED_LANGUAGES) await ensureLanguage(lang);
      });
    `;
    expect(languageLoadHooks("sample.ts", sample)).toEqual([
      { at: "sample.ts:2", budget: 0 },
      { at: "sample.ts:5", budget: 60_000 },
    ]);
  });
});
