import i18n from "i18next";
import type { InitOptions } from "i18next";
import { initReactI18next } from "react-i18next";
import {
  DEFAULT_LANGUAGE,
  SUPPORTED_LANGUAGES,
  type SupportedLanguage,
} from "./config";
import { loadLanguageResources } from "./index";

/**
 * No `LanguageDetector` plugin: it would read localStorage before hydration,
 * which can diverge from the server-rendered language and trigger a React
 * hydration mismatch. SSR/client language selection is threaded in
 * explicitly instead: on the server each request renders through the cached
 * read-only instance of its language (`getServerI18n` in `server-instances.ts`,
 * selected per request in `i18n/request-scope`) so one request's language can
 * never be clobbered by a concurrent one; on the client the router's
 * `hydrate()` loads the document's language into this singleton before the
 * first render (w6/m103, w36/m1147).
 */
export const BASE_INIT_OPTIONS: InitOptions = {
  fallbackLng: DEFAULT_LANGUAGE,
  supportedLngs: SUPPORTED_LANGUAGES as unknown as string[],
  interpolation: {
    escapeValue: false,
    prefix: "{",
    suffix: "}",
  },
  react: {
    useSuspense: false,
  },
};

// No catalog yet, English included: on the client `hydrate()` loads the
// document's, on the server `server-instances.ts` registers English.
void i18n.use(initReactI18next).init({
  ...BASE_INIT_OPTIONS,
  resources: {},
  lng: DEFAULT_LANGUAGE,
});

/**
 * Ensure `lang`'s catalog is registered on the shared client singleton before
 * switching to it: lazy-loaded once, English like any other. Callers must
 * `await` this before `changeLanguage(lang)` (w9/m60 t003) so the UI never
 * renders raw keys. The catalog goes in uncopied: it has thousands of strings
 * and hydration waits for it.
 */
export async function ensureLanguage(lang: string): Promise<void> {
  if (i18n.hasResourceBundle(lang, "translation")) return;
  const messages = await loadLanguageResources(lang as SupportedLanguage);
  i18n.addResourceBundle(lang, "translation", messages, false, true, {
    skipCopy: true,
  });
}

/**
 * Switch the shared client instance's language the one correct way: register
 * the (possibly lazy) catalog first, then change. Every client-side switch
 * point — the account-menu switcher, the pre-login `LanguageSwitcher`, the
 * root `beforeLoad`, hydration, and the post-hydration sync — must go through
 * this so none can reintroduce Bug A (`changeLanguage` before the catalog is
 * loaded → English fallback with `i18n.language` already moved, w6/m103). Not
 * for the server render path, which selects a cached read-only instance per
 * request (`activateLanguage` in `i18n/request-scope`).
 */
export async function switchLanguage(lang: string): Promise<void> {
  await ensureLanguage(lang);
  await i18n.changeLanguage(lang);
}

export default i18n;
