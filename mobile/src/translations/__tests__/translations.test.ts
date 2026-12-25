import fs from "fs";
import { SUPPORTED_LANGUAGES } from "../../common/preferences/preferences";
import { en } from "../en";
import { CATALOGS } from "./translator";

// Every leaf as [dotted key, message].
function leaves(value: unknown, prefix = ""): [string, unknown][] {
  if (!value || typeof value !== "object") return [[prefix, value]];
  return Object.entries(value).flatMap(([key, child]) =>
    leaves(child, prefix ? `${prefix}.${key}` : key),
  );
}

const placeholders = (message: string) =>
  [...new Set(message.match(/%\{[A-Za-z0-9_]+\}/g) ?? [])].sort().join();

const english = new Map(leaves(en) as [string, string][]);

describe("translations", () => {
  it("has a catalog for every supported language", () => {
    expect(Object.keys(CATALOGS).sort()).toEqual(
      [...SUPPORTED_LANGUAGES].sort(),
    );
  });

  for (const language of SUPPORTED_LANGUAGES) {
    const catalog = CATALOGS[language];

    it(`keeps ${language} key-complete with English`, () => {
      expect(
        leaves(catalog)
          .map(([key]) => key)
          .sort(),
      ).toEqual([...english.keys()].sort());
    });

    it(`keeps every ${language} message non-empty with English's placeholders`, () => {
      const broken = leaves(catalog)
        .filter(
          ([key, message]) =>
            typeof message !== "string" ||
            message.trim() === "" ||
            placeholders(message) !== placeholders(english.get(key) ?? ""),
        )
        .map(([key]) => key);
      expect(broken).toEqual([]);
    });

    // i18n-js interpolates only %{name} (and {{name}}); a bare {name} renders
    // literally — "Updated {time}" shipped that way on session detail.
    it(`uses only %{name} placeholders in ${language}`, () => {
      const bare = leaves(catalog)
        .filter(
          ([, message]) =>
            typeof message === "string" &&
            /(^|[^%{])\{[A-Za-z0-9_]+\}/.test(message),
        )
        .map(([key]) => key);
      expect(bare).toEqual([]);
    });

    it(`calls a sleeping service what the dashboard does in ${language}`, () => {
      const dashboard = fs.readFileSync(
        `../dashboard/src/features/services/locales/${language}.ts`,
        "utf8",
      );
      expect(catalog.vocabulary.status.hibernated).toBe(
        dashboard.match(
          /"services\.statusSleeping": \{\s*message:\s*"([^"]+)"/,
        )?.[1] ?? "no such message",
      );
    });

    // `not_suspended` is also the answer for a service that failed, sleeps or
    // is still deploying.
    it(`does not call a resource running because it is not suspended in ${language}`, () => {
      const reason = catalog.resourceActions.blocked.notSuspended.toLowerCase();
      const running = leaves(catalog).filter(
        ([key, word]) =>
          key.endsWith(".running") &&
          reason.includes(String(word).toLowerCase()),
      );
      expect(running).toEqual([]);
    });
  }
});
