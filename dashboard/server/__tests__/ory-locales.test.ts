import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { OryLocales } from "@ory/elements-react";
import { describe, expect, it } from "vitest";

import { oryLocales, trimOryLocales } from "../ory-locales";
import { SUPPORTED_LANGUAGES } from "../../src/i18n/config";

const ORY_DIST = dirname(
  createRequire(import.meta.url).resolve("@ory/elements-react"),
);

const TABLE = /OryLocales = Object\.freeze\(\{([^{}]*)\}\)/;

// The installed package's modules that declare the table: both entries the
// dashboard imports by 1.2, `locales/index.mjs` from 1.5 on.
const TABLE_MODULES = readdirSync(ORY_DIST, {
  recursive: true,
  encoding: "utf8",
})
  .filter((file) => file.endsWith(".mjs"))
  .filter((file) => TABLE.test(readFileSync(join(ORY_DIST, file), "utf8")))
  .sort();

/** The `language: catalog` pairs of the module's table. */
function tableOf(code: string): Record<string, string> {
  const body = TABLE.exec(code)?.[1];
  if (body === undefined) throw new Error("no OryLocales table");
  return Object.fromEntries(
    body
      .split(",")
      .filter((entry) => entry.trim() !== "")
      .map((entry) => entry.split(":").map((part) => part.trim())),
  );
}

describe("trimOryLocales (w22/139)", () => {
  it("finds the table in the installed package", () => {
    expect(TABLE_MODULES.length).toBeGreaterThan(0);
  });

  it.each(TABLE_MODULES)(
    "keeps the installed package's %s table to the dashboard's languages and changes nothing else",
    (entry) => {
      const code = readFileSync(join(ORY_DIST, entry), "utf8");
      const before = tableOf(code);
      // The guard is not vacuous: the package bundles far more languages.
      expect(Object.keys(before).length).toBe(Object.keys(OryLocales).length);
      expect(Object.keys(before).length).toBeGreaterThan(
        SUPPORTED_LANGUAGES.length,
      );

      const trimmed = trimOryLocales(code, SUPPORTED_LANGUAGES);
      expect(trimmed).not.toBeNull();
      const after = tableOf(trimmed!);
      expect(Object.keys(after).sort()).toEqual(
        [...SUPPORTED_LANGUAGES].sort(),
      );
      for (const language of SUPPORTED_LANGUAGES) {
        expect(after[language], language).toBe(before[language]);
      }
      // Every catalog, and all the code around the table, stays as shipped.
      expect(trimmed!.replace(TABLE, "")).toBe(code.replace(TABLE, ""));
    },
  );

  it("trims 1.5's table, a const in its own module", () => {
    const code = `import de_default from "./de.mjs";
import en_default from "./en.mjs";
import fr_default from "./fr.mjs";
const OryLocales = Object.freeze({
  de: de_default,
  en: en_default,
  fr: fr_default
});
export { OryLocales };
`;
    expect(trimOryLocales(code, ["en", "de"]))
      .toBe(`import de_default from "./de.mjs";
import en_default from "./en.mjs";
import fr_default from "./fr.mjs";
const OryLocales = Object.freeze({
  de: de_default,
  en: en_default
});
export { OryLocales };
`);
  });

  it("reads a quoted language", () => {
    const code = `var OryLocales = Object.freeze({ en: en_default, "pt-BR": ptBR_default, fr: fr_default });`;
    expect(trimOryLocales(code, ["en", "pt-BR"])).toBe(
      `var OryLocales = Object.freeze({\n  en: en_default,\n  "pt-BR": ptBR_default\n});`,
    );
  });

  it("answers null for a module without the table", () => {
    expect(
      trimOryLocales(
        `import { OryLocales } from "./locales/index.mjs";\nexport { OryLocales };`,
        SUPPORTED_LANGUAGES,
      ),
    ).toBeNull();
  });

  it("refuses a table that lacks one of the languages", () => {
    const code = readFileSync(join(ORY_DIST, TABLE_MODULES[0]!), "utf8");
    expect(() => trimOryLocales(code, ["en", "xx", "yy"])).toThrow(
      "OryLocales has no xx, yy catalog",
    );
  });

  it.each([
    ["a spread", "{ en: en_default, ...more }"],
    ["a shorthand", "{ en, de: de_default }"],
  ])("refuses an entry it cannot read: %s", (_, table) => {
    expect(() =>
      trimOryLocales(`var OryLocales = Object.freeze(${table});`, ["en"]),
    ).toThrow(/OryLocales/);
  });
});

describe("oryLocales (w22/139)", () => {
  type Hook = (...args: unknown[]) => unknown;
  const context = (name: string) => ({
    environment: { name },
    error: (message: string) => {
      throw new Error(message);
    },
  });
  const ORY_ENTRY = "/repo/node_modules/@ory/elements-react/dist/index.mjs";
  const ORY_LOCALES =
    "/repo/node_modules/@ory/elements-react/dist/locales/index.mjs";
  const TABLE_MODULE =
    "var OryLocales = Object.freeze({ en: en_default, fr: fr_default });";
  const REEXPORT = 'export { OryLocales } from "./locales/index.mjs";';

  function build(environment: string, modules: Array<[string, string]>) {
    const plugin = oryLocales(["en"]);
    const ctx = context(environment);
    (plugin.buildStart as Hook).call(ctx, {});
    const out = modules.map(([id, code]) =>
      (plugin.transform as Hook).call(ctx, code, id),
    );
    (plugin.buildEnd as Hook).call(ctx);
    return out;
  }

  it("trims the table wherever the package declares it", () => {
    const [reexport, table] = build("client", [
      [ORY_ENTRY, REEXPORT],
      [ORY_LOCALES, TABLE_MODULE],
    ]);
    expect(reexport).toBeNull();
    expect(table).toEqual({
      code: "var OryLocales = Object.freeze({\n  en: en_default\n});",
      map: null,
    });
  });

  it.each([
    ["only re-exports it", REEXPORT],
    [
      "inlines a catalog in the table",
      'var OryLocales = Object.freeze({ en: { "a.b": "c" } });',
    ],
  ])("fails the build when the package uses OryLocales and %s", (_, code) => {
    expect(() => build("ssr", [[ORY_ENTRY, code]])).toThrow(
      "declares no `OryLocales = Object.freeze({…})` table",
    );
  });

  it("fails the build when the table lacks a language", () => {
    const plugin = oryLocales(["en", "de"]);
    expect(() =>
      (plugin.transform as Hook).call(
        context("client"),
        TABLE_MODULE,
        ORY_LOCALES,
      ),
    ).toThrow(`${ORY_LOCALES}: OryLocales has no de catalog`);
  });

  it("leaves the dashboard's own modules and a build without Ory alone", () => {
    expect(
      build("client", [
        [
          "/repo/dashboard/src/common/lib/ory/ory-intl.tsx",
          `import { OryLocales } from "@ory/elements-react";\n${TABLE_MODULE}`,
        ],
        [
          "/repo/node_modules/@ory/elements-react/dist/client/index.mjs",
          "export {};",
        ],
      ]),
    ).toEqual([null, null]);
  });
});
