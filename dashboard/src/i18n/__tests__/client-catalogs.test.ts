import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SUPPORTED_LANGUAGES, type SupportedLanguage } from "@/i18n/config";

// The client as a page load starts it (w39/m5): a fresh singleton holding no
// catalog, unlike the one test/setup.ts fills with English and Chinese.
const KEY = "common.notFoundTitle";
const EN = "Page not found";
const ZH = "页面未找到";

let loaded: SupportedLanguage[];
let blocked: SupportedLanguage[];

async function freshClient() {
  vi.resetModules();
  vi.doMock("@/i18n/index", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@/i18n/index")>();
    return {
      ...actual,
      loadLanguageResources: (lang: SupportedLanguage) => {
        loaded.push(lang);
        return blocked.includes(lang)
          ? Promise.reject(new TypeError("Failed to fetch"))
          : actual.loadLanguageResources(lang);
      },
    };
  });
  const { default: i18n, switchLanguage } = await import("@/i18n/init");
  const { hydrateDocumentLanguage } = await import("@/i18n/hydrate-language");
  return { i18n, switchLanguage, hydrateDocumentLanguage };
}

beforeEach(() => {
  loaded = [];
  blocked = [];
});

afterEach(() => {
  vi.doUnmock("@/i18n/index");
  vi.resetModules();
  vi.restoreAllMocks();
});

describe("the catalogs a document loads before hydration", () => {
  it("starts with none, and an English page loads English", async () => {
    const { i18n, hydrateDocumentLanguage } = await freshClient();
    expect(i18n.exists(KEY)).toBe(false);
    await hydrateDocumentLanguage("en");
    expect(loaded).toEqual(["en"]);
    expect(i18n.t(KEY)).toBe(EN);
  });

  it("a Chinese page never loads English", async () => {
    const { i18n, hydrateDocumentLanguage } = await freshClient();
    await hydrateDocumentLanguage("zh");
    expect(loaded).toEqual(["zh"]);
    expect(i18n.t(KEY)).toBe(ZH);
  });

  it("a Chinese page whose catalog fails reads in English", async () => {
    blocked = ["zh"];
    const { i18n, hydrateDocumentLanguage } = await freshClient();
    await hydrateDocumentLanguage("zh");
    expect(loaded).toEqual(["zh", "en"]);
    expect(i18n.language).toBe("en");
    expect(i18n.t(KEY)).toBe(EN);
  });

  it.each(["en", "zh"] as const)(
    "a %s page without any catalog never starts hydrating, which would show raw keys, and asks for a reload",
    async (language) => {
      blocked = ["en", "zh"];
      // What EntryReloadScript listens for, on window while it is captured.
      const entry = document.createElement("script");
      entry.type = "module";
      entry.setAttribute("src", "/_assets/index-old.js");
      const failed = vi.fn();
      entry.addEventListener("error", failed);
      document.body.append(entry);
      const error = vi.spyOn(console, "error").mockImplementation(() => {});
      const { hydrateDocumentLanguage } = await freshClient();
      const hydrated = vi.fn();
      void hydrateDocumentLanguage(language).then(hydrated, hydrated);
      await vi.waitFor(() => expect(error).toHaveBeenCalledOnce());
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(hydrated).not.toHaveBeenCalled();
      expect(failed).toHaveBeenCalledOnce();
      entry.remove();
    },
  );
});

it.each(SUPPORTED_LANGUAGES.filter((language) => language !== "en"))(
  "switching to English loads it, from %s",
  async (language) => {
    const { i18n, switchLanguage, hydrateDocumentLanguage } =
      await freshClient();
    await hydrateDocumentLanguage(language);
    await switchLanguage("en");
    expect(loaded).toEqual([language, "en"]);
    expect(i18n.t(KEY)).toBe(EN);
  },
);

it("the server's singleton reads English outside a document render", async () => {
  await freshClient();
  const { getActiveI18nOnServer } = await import("@/i18n/request-scope/server");
  expect(getActiveI18nOnServer().t(KEY)).toBe(EN);
});
