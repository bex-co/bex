import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";

import {
  flattenLocaleCatalog,
  localeChunkHrefs,
  unwrapExtractMessages,
} from "../locale-catalogs";

const SRC = join(import.meta.dirname, "..", "..", "src");

/** A catalog module's default export, evaluated from its TypeScript source. */
function evaluate(code: string): Record<string, unknown> {
  const js = ts.transpileModule(code, {
    compilerOptions: { module: ts.ModuleKind.CommonJS },
  }).outputText;
  const exports: { default?: Record<string, unknown> } = {};
  new Function("exports", js)(exports);
  return exports.default ?? {};
}

/** The property names an expression's object literals still declare. */
function propertyNames(code: string): Set<string> {
  const names = new Set<string>();
  const visit = (node: ts.Node): void => {
    if (ts.isPropertyAssignment(node) && ts.isIdentifier(node.name)) {
      names.add(node.name.text);
    }
    ts.forEachChild(node, visit);
  };
  visit(ts.createSourceFile("c.ts", code, ts.ScriptTarget.Latest));
  return names;
}

describe("flattenLocaleCatalog (w36/m1147)", () => {
  it("replaces each entry with its message, whatever the description's quoting", () => {
    const code = `import type { TranslationEntry } from "@/i18n";

const en: Record<string, TranslationEntry> = {
  "a.double": {
    message: "Double",
    description: "a \\"quoted\\" note",
  },
  "a.single": {
    message: "Single",
    description: 'Elapsed text ("Deployed just now")',
  },
  "a.backtick": {
    message: "Backtick",
    description: \`Render's words: "Live tail"\`,
  },
  "a.multiline": {
    message:
      "A message long enough that prettier wraps it onto its own line",
    description:
      "A description long enough that prettier wraps it onto its own line",
  },
  "a.reversed": { description: "comes first", message: 'Reversed "quotes"' },
  "a.template": { message: \`Template {count}\`, description: "t" },
  "a.bare": { message: "No description" },
};

export default en;
`;
    const flat = flattenLocaleCatalog(code);
    expect(evaluate(flat)).toEqual({
      "a.double": "Double",
      "a.single": "Single",
      "a.backtick": "Backtick",
      "a.multiline":
        "A message long enough that prettier wraps it onto its own line",
      "a.reversed": 'Reversed "quotes"',
      "a.template": "Template {count}",
      "a.bare": "No description",
    });
    expect(propertyNames(flat)).toEqual(new Set());
    // The type import and the declaration around the entries are untouched.
    expect(flat).toContain('import type { TranslationEntry } from "@/i18n";');
    expect(flat).toContain("export default en;");
  });

  it("leaves an object that is not exactly an entry alone", () => {
    const code = `export default {
  "b.extra": { message: "M", description: "D", context: "x" },
  "b.noMessage": { description: "only a note" },
};
`;
    expect(flattenLocaleCatalog(code)).toBe(code);
  });

  it("flattens every catalog in the source tree without changing a message", () => {
    const catalogs = readdirSync(SRC, { recursive: true, encoding: "utf8" })
      .map((path) => path.replaceAll("\\", "/"))
      .filter((path) => /(^|\/)locales\/[a-z]{2}\.ts$/.test(path));
    expect(catalogs.length).toBeGreaterThan(250);
    for (const path of catalogs) {
      const code = readFileSync(join(SRC, path), "utf8");
      const flat = flattenLocaleCatalog(code);
      const messages = Object.fromEntries(
        Object.entries(evaluate(code)).map(([key, entry]) => [
          key,
          (entry as { message: string }).message,
        ]),
      );
      expect(evaluate(flat), path).toEqual(messages);
      const left = propertyNames(flat);
      expect(left.has("description") || left.has("message"), path).toBe(false);
    }
  }, 60_000);
});

describe("unwrapExtractMessages (w39/m5)", () => {
  it("spreads the catalogs themselves", () => {
    expect(
      unwrapExtractMessages(
        "const zh = { ...extractMessages(zhCommon), ...zhOryCopy };",
      ),
    ).toBe("const zh = { ...zhCommon, ...zhOryCopy };");
  });
});

describe("localeChunkHrefs (w36/m1147)", () => {
  type Hook = (...args: unknown[]) => unknown;
  const env = (name: string) => ({
    environment: { name, config: { base: "/" } },
    error: (message: string) => {
      throw new Error(message);
    },
  });
  const chunk = (fileName: string, facadeModuleId: string | null) => ({
    type: "chunk",
    fileName,
    facadeModuleId,
  });
  const HREFS = "/repo/dashboard/src/i18n/locale-chunk-hrefs.ts";

  it("hands the server build each language's client chunk", () => {
    const plugin = localeChunkHrefs(["zh", "ru"]);
    (plugin.generateBundle as Hook).call(
      env("client"),
      {},
      {
        a: chunk(
          "_assets/resources-zh-AbC.js",
          "/repo/dashboard/src/i18n/resources-zh.ts",
        ),
        b: chunk(
          "_assets/resources-ru-XyZ.js",
          "/repo/dashboard/src/i18n/resources-ru.ts",
        ),
        c: chunk("_assets/index-Q1.js", "/repo/dashboard/src/i18n/index.ts"),
        d: { type: "asset", fileName: "_assets/style.css" },
      },
    );
    const load = plugin.load as Hook;
    // The client build keeps the empty source module; it needs no hrefs.
    expect(load.call(env("client"), HREFS)).toBeNull();
    expect(
      load.call(env("ssr"), "/repo/dashboard/src/i18n/index.ts"),
    ).toBeNull();
    expect(load.call(env("ssr"), HREFS)).toBe(
      'export default {"zh":"/_assets/resources-zh-AbC.js","ru":"/_assets/resources-ru-XyZ.js"};',
    );
  });

  it("fails the server build when a language has no chunk", () => {
    const plugin = localeChunkHrefs(["zh", "ru"]);
    (plugin.generateBundle as Hook).call(
      env("client"),
      {},
      {
        a: chunk(
          "_assets/resources-zh-AbC.js",
          "/repo/dashboard/src/i18n/resources-zh.ts",
        ),
      },
    );
    expect(() => (plugin.load as Hook).call(env("ssr"), HREFS)).toThrow(
      "no client chunk for the ru catalog",
    );
  });
});
