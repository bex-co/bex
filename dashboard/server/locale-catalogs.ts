import ts from "typescript";
import type { Plugin } from "vite";

/** The catalogs with descriptions: English's (`TranslationEntry`, src/i18n/config.ts). */
const ENGLISH_CATALOG_FILE = /\/locales\/en\.ts$/;

/** The message of an entry object that is exactly `{ message, description? }`, in either order. */
function entryMessage(
  entry: ts.ObjectLiteralExpression,
): ts.Expression | undefined {
  let message: ts.Expression | undefined;
  for (const property of entry.properties) {
    if (!ts.isPropertyAssignment(property)) return undefined;
    const name =
      ts.isIdentifier(property.name) || ts.isStringLiteral(property.name)
        ? property.name.text
        : undefined;
    if (name === "message") message = property.initializer;
    else if (name !== "description") return undefined;
  }
  return message;
}

/**
 * A catalog's source with every `{ message, description }` entry replaced by
 * its bare message: `"k": { message: "M", description: "D" }` becomes
 * `"k": "M"`. Descriptions are notes for translators, and the wrapper object
 * only costs the browser bytes and parse time (w36/m1147). The message keeps
 * its own source text, so a double-quoted, single-quoted or template literal
 * survives exactly as written; a description of any quoting goes with its
 * entry. An object with any other property is left alone.
 */
export function flattenLocaleCatalog(code: string): string {
  const source = ts.createSourceFile(
    "catalog.ts",
    code,
    ts.ScriptTarget.Latest,
    false,
    ts.ScriptKind.TS,
  );
  const edits: Array<{ start: number; end: number; text: string }> = [];
  const visit = (node: ts.Node): void => {
    if (
      ts.isPropertyAssignment(node) &&
      ts.isObjectLiteralExpression(node.initializer)
    ) {
      const message = entryMessage(node.initializer);
      if (message) {
        edits.push({
          start: node.initializer.getStart(source),
          end: node.initializer.end,
          text: message.getText(source),
        });
        return;
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  let out = code;
  for (const { start, end, text } of edits.reverse()) {
    out = out.slice(0, start) + text + out.slice(end);
  }
  return out;
}

const ENGLISH_RESOURCES_MODULE = /\/src\/i18n\/resources-en\.ts$/;

/**
 * The `resources-en.ts` source with each `extractMessages(catalog)` call
 * replaced by the catalog, which `flattenLocaleCatalog` already made bare
 * messages. Left in, the helper would be a chunk the catalog shares with
 * other code, which no document preloads and hydration would wait for (w39/m5).
 */
export function unwrapExtractMessages(code: string): string {
  return code.replace(/\bextractMessages\((\w+)\)/g, "$1");
}

/**
 * Production builds ship the English catalog flattened
 * (`flattenLocaleCatalog`), as the other languages' are written, in a chunk
 * that imports nothing (`unwrapExtractMessages`).
 */
export function flattenEnglishCatalog(): Plugin {
  return {
    name: "bex:flatten-english-catalog",
    apply: "build",
    enforce: "pre",
    transform(code, id) {
      if (ENGLISH_RESOURCES_MODULE.test(id)) {
        return { code: unwrapExtractMessages(code), map: null };
      }
      if (!ENGLISH_CATALOG_FILE.test(id)) return null;
      return { code: flattenLocaleCatalog(code), map: null };
    },
  };
}

/** A language's aggregated catalog module (src/i18n/index.ts `LAZY_RESOURCES`). */
const LANGUAGE_RESOURCES_MODULE = /\/src\/i18n\/resources-([a-z]{2})\.ts$/;

/** The module the server build fills in (src/i18n/locale-chunk-hrefs.ts). */
const LOCALE_CHUNK_HREFS_MODULE = "/src/i18n/locale-chunk-hrefs.ts";

/**
 * Hand the server build each language's client chunk URL, so a server render
 * can modulepreload the catalog hydration waits for
 * (src/i18n/request-scope/server.ts). The client build runs first (TanStack
 * Start's `buildApp`); its bundle names the chunks, and every later build
 * loads `locale-chunk-hrefs.ts` as that map. A language without a chunk fails
 * the build, so a renamed catalog module cannot silently drop its preload.
 */
export function localeChunkHrefs(languages: readonly string[]): Plugin {
  let hrefs: Record<string, string> | undefined;
  return {
    name: "bex:locale-chunk-hrefs",
    apply: "build",
    generateBundle(_options, bundle) {
      if (this.environment.name !== "client") return;
      hrefs = {};
      for (const output of Object.values(bundle)) {
        const language =
          output.type === "chunk"
            ? output.facadeModuleId?.match(LANGUAGE_RESOURCES_MODULE)?.[1]
            : undefined;
        if (language) {
          hrefs[language] = this.environment.config.base + output.fileName;
        }
      }
    },
    load(id) {
      if (
        this.environment.name === "client" ||
        !id.endsWith(LOCALE_CHUNK_HREFS_MODULE)
      ) {
        return null;
      }
      const missing = languages.filter((language) => !hrefs?.[language]);
      if (missing.length > 0) {
        this.error(
          `no client chunk for the ${missing.join(", ")} catalog: the server build must follow the client build, and each language keeps its src/i18n/resources-<lang>.ts module`,
        );
      }
      return `export default ${JSON.stringify(hrefs)};`;
    },
  };
}
