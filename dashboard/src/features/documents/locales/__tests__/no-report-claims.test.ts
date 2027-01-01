import { describe, expect, it } from "vitest";
import { SUPPORTED_LANGUAGES, type TranslationEntry } from "@/i18n/config";
import { SEARCH_SHORTCUTS } from "@/common/components/dashboard-layout/search-shortcuts";

/**
 * Render's page and search name its SOC 2, SOC 3 and ISO 27001 reports. bex has
 * none (the user's decision of 2026-12-31, docs/ADR018/), so no message of its
 * page, menu entry or shortcut may name one or speak of a certificate or audit.
 */
const catalogs = import.meta.glob<{
  default: Record<string, string | TranslationEntry>;
}>(["/src/features/documents/locales/*.ts", "/src/common/locales/*.ts"], {
  eager: true,
});

const CLAIM =
  /\bSOC\b|\bISO\b|\b27001\b|HIPAA|HIPPA|certif|zertifi|сертифи|audit|auditor|prüf|аудит|認証|監査|인증|감사|认证|審査|审计/iu;

/** Every message about the documents in `lang`, by key. */
function messages(lang: string): [string, string][] {
  return Object.entries(catalogs)
    .filter(([path]) => path.endsWith(`/locales/${lang}.ts`))
    .flatMap(([, module]) => Object.entries(module.default))
    .filter(([key]) =>
      /^documents\.|^common\.searchShortcutDocuments/.test(key),
    )
    .map(([key, entry]) => [
      key,
      typeof entry === "string" ? entry : entry.message,
    ]);
}

describe("the documents' messages claim no report, certificate or audit", () => {
  it.each(SUPPORTED_LANGUAGES)("%s", (lang) => {
    const all = messages(lang);
    // The feature's own, and the two of the menu and the search.
    expect(all.length).toBe(messages("en").length);
    expect(all.length).toBeGreaterThan(10);
    expect(all.filter(([, message]) => CLAIM.test(message))).toEqual([]);
  });

  it("nor do the search keywords", () => {
    const shortcut = SEARCH_SHORTCUTS.find(({ id }) => id === "documents");
    expect(shortcut?.keywords).toContain("dpa");
    expect(shortcut?.keywords.filter((word) => CLAIM.test(word))).toEqual([]);
  });
});
