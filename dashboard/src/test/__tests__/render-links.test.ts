import ts from "typescript";
import { describe, expect, it } from "vitest";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import { parseSource, readSources } from "@/test/source-tree";
import { flattenLocaleCatalog } from "../../../server/locale-catalogs";

/**
 * A link taken over from Render's dashboard opens bex's page on its topic,
 * never Render's (w3-routine/363), as the lines of a log do
 * (`TestNoLineNamesRendersSite`, w3-routine/357). This reads every text in the
 * code and in the eight languages, so a link no test follows is held to it.
 *
 * A comment may cite Render's pages, and so may a description in `en.ts`: only
 * translators read it, and the build drops it.
 */
const RENDERS_SITE = /render\.com/i;

function textsNamingRender(path: string, text: string): string[] {
  if (!RENDERS_SITE.test(text)) return [];
  const shipped = path.endsWith("locales/en.ts")
    ? flattenLocaleCatalog(text)
    : text;
  const found: string[] = [];
  const visit = (node: ts.Node) => {
    if (
      (ts.isStringLiteralLike(node) ||
        ts.isTemplateHead(node) ||
        ts.isTemplateMiddleOrTemplateTail(node) ||
        ts.isJsxText(node)) &&
      RENDERS_SITE.test(node.text)
    ) {
      found.push(node.text.trim());
    }
    ts.forEachChild(node, visit);
  };
  visit(parseSource(path, shipped));
  return found;
}

describe("the links the dashboard shows", () => {
  it("open no page of render.com", () => {
    const offenders = [...readSources()].flatMap(([path, text]) =>
      textsNamingRender(path, text).map(
        (found) => `${path}: ${found} — link bex's page on the topic instead`,
      ),
    );
    expect(offenders).toEqual([]);
  });

  it("are found in code, in markup and in every language, and not in a comment or a translator's note", () => {
    expect(
      textsNamingRender(
        "features/a/page.tsx",
        `// https://render.com/docs/comment
         /** https://render.com/docs/comment */
         const DOCS = "https://render.com/docs/constant";
         const section = \`https://render.com/docs/template#\${id}\`;
         const page = \`\${id}.onrender.com\`;
         const link = <a href="https://render.com/docs/attribute">See render.com {/* render.com */}</a>;`,
      ),
    ).toEqual([
      "https://render.com/docs/constant",
      "https://render.com/docs/template#",
      ".onrender.com",
      "https://render.com/docs/attribute",
      "See render.com",
    ]);
    expect(
      textsNamingRender(
        "features/a/locales/en.ts",
        `export default {
           "a.noted": { message: "Save", description: "As on render.com/docs/note" },
           "a.linked": { message: "See render.com/docs/message", description: "A link" },
         };`,
      ),
    ).toEqual(["See render.com/docs/message"]);
    expect(
      textsNamingRender(
        "features/a/locales/de.ts",
        `export default { "a.linked": "Siehe render.com/docs/message" };`,
      ),
    ).toEqual(["Siehe render.com/docs/message"]);
  });

  it("are looked for in the texts of every language", () => {
    const languages = [...readSources().keys()].flatMap(
      (path) => /\/locales\/(\w+)\.ts$/.exec(path)?.[1] ?? [],
    );
    expect(new Set(languages)).toEqual(new Set(SUPPORTED_LANGUAGES));
  });
});
