import type { SupportedLanguage } from "./config";

export type { SupportedLanguage, TranslationEntry } from "./config";
export {
  SUPPORTED_LANGUAGES,
  LANGUAGE_NAMES,
  LANGUAGE_TAGS,
  DEFAULT_LANGUAGE,
} from "./config";
export { persistLanguage } from "./utils";
export { detectLanguage } from "./detect-language";
/** Type only: a value import would put the English catalog in the entry chunk. */
export type { default as en } from "./resources-en";

/**
 * Each language's flattened `{ key: message }` catalog, a lazy `import()` in
 * its own client chunk, English included. Each `import()` must stay a literal
 * path so the bundler can split it. Adding a language: create `<lang>.ts`
 * (`{ key: message }`; only `en.ts` holds descriptions) next to each `en.ts`
 * that `resources-en.ts` imports, add it to
 * `SUPPORTED_LANGUAGES`/`LANGUAGE_NAMES`/`LANGUAGE_TAGS` (config.ts), add a
 * `resources-<lang>.ts` aggregating them, then register its loader here; the
 * `Record` makes a language without one a type error.
 */
const LAZY_RESOURCES: Record<
  SupportedLanguage,
  () => Promise<{ default: Record<string, string> }>
> = {
  en: () => import("./resources-en"),
  zh: () => import("./resources-zh"),
  ko: () => import("./resources-ko"),
  ja: () => import("./resources-ja"),
  es: () => import("./resources-es"),
  pt: () => import("./resources-pt"),
  ru: () => import("./resources-ru"),
  de: () => import("./resources-de"),
};

export async function loadLanguageResources(
  lang: SupportedLanguage,
): Promise<Record<string, string>> {
  return (await LAZY_RESOURCES[lang]()).default;
}
