import type { Plugin } from "vite";

/** A module of `@ory/elements-react`'s build. */
export const ORY_DIST_MODULE = /[\\/]@ory[\\/]elements-react[\\/]dist[\\/]/;

/**
 * Ory's language table, `OryLocales = Object.freeze({ af: af_default, … })`:
 * inlined in both entries (`dist/index.mjs`, `dist/theme/default/index.mjs`)
 * by 1.2, in `dist/locales/index.mjs` from 1.5 on.
 */
const TABLE =
  /(\b(?:var|let|const)\s+OryLocales\s*=\s*Object\.freeze\(\{)([^{}]*)\}\)/;

/** One `language: catalog` entry, the language bare or quoted. */
const ENTRY = /^\s*(?:"([^"]+)"|([A-Za-z_$][\w$]*))\s*:\s*[A-Za-z_$][\w$]*\s*$/;

/**
 * The module's source with Ory's language table cut to `languages`, each
 * entry kept as written; null when the module declares no table. Throws when
 * the table lacks one of the languages, or has an entry of another shape.
 */
export function trimOryLocales(
  code: string,
  languages: readonly string[],
): string | null {
  const table = TABLE.exec(code);
  if (!table) return null;
  const [, head, body] = table;
  const bodyStart = table.index + head.length;
  const found = new Set<string>();
  const kept: string[] = [];
  for (const entry of body.split(",")) {
    if (entry.trim() === "") continue;
    const match = ENTRY.exec(entry);
    if (!match) {
      throw new Error(
        `OryLocales has an entry this build cannot read: ${entry.trim()}`,
      );
    }
    const language = match[1] ?? match[2];
    found.add(language);
    if (languages.includes(language)) kept.push(entry.trim());
  }
  const missing = languages.filter((language) => !found.has(language));
  if (missing.length > 0) {
    throw new Error(`OryLocales has no ${missing.join(", ")} catalog`);
  }
  return (
    code.slice(0, bodyStart) +
    `\n  ${kept.join(",\n  ")}\n` +
    code.slice(bodyStart + body.length)
  );
}

/**
 * Production builds keep Ory Elements' own text in the dashboard's languages
 * only: the package bundles 83, and an Ory page downloaded all of them
 * (w22/139). Tree-shaking drops the catalogs the table no longer names. A
 * build whose Ory code uses `OryLocales` without this plugin finding its
 * table fails, so a package upgrade that moves it cannot bring the 83 back
 * unnoticed.
 */
export function oryLocales(languages: readonly string[]): Plugin {
  const usesTable = new Set<string>();
  const trimmed = new Set<string>();
  return {
    name: "bex:ory-locales",
    apply: "build",
    enforce: "pre",
    buildStart() {
      usesTable.delete(this.environment.name);
      trimmed.delete(this.environment.name);
    },
    transform(code, id) {
      if (!ORY_DIST_MODULE.test(id) || !code.includes("OryLocales")) {
        return null;
      }
      usesTable.add(this.environment.name);
      let out: string | null;
      try {
        out = trimOryLocales(code, languages);
      } catch (error) {
        return this.error(`${id}: ${(error as Error).message}`);
      }
      if (out === null) return null;
      trimmed.add(this.environment.name);
      return { code: out, map: null };
    },
    buildEnd(error) {
      const environment = this.environment.name;
      if (!error && usesTable.has(environment) && !trimmed.has(environment)) {
        this.error(
          "@ory/elements-react uses OryLocales but declares no `OryLocales = Object.freeze({…})` table this build can trim: update server/ory-locales.ts for the package",
        );
      }
    },
  };
}
