import i18n from "i18next";
import type { i18n as I18nInstance, InitOptions } from "i18next";
import { initReactI18next } from "react-i18next";
import {
  DEFAULT_LANGUAGE,
  SUPPORTED_LANGUAGES,
  en,
  resources,
  loadLanguageResources,
} from "./index";
import type { SupportedLanguage } from "./config";

/**
 * No `LanguageDetector` plugin: it would read localStorage before hydration,
 * which can diverge from the server-rendered language and trigger a React
 * hydration mismatch. SSR/client language selection is threaded in
 * explicitly instead: on the server each request renders through the cached
 * read-only instance of its language (`getServerI18n`, selected per request in
 * `i18n/request-scope`) so one request's language can never be clobbered by a
 * concurrent one; on the client the router's `hydrate()` loads the document's
 * language into this singleton before the first render (w6/m103, w36/m1147).
 */
const BASE_INIT_OPTIONS: InitOptions = {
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

void i18n.use(initReactI18next).init({
  ...BASE_INIT_OPTIONS,
  resources,
  lng: DEFAULT_LANGUAGE,
});

/**
 * Every i18next method that changes an instance's language or catalog. A
 * cached server instance is shared by every concurrent request in its
 * language, so each of these throws on one instead of reaching another
 * request's render (w6/m103 Bug B).
 */
const SERVER_INSTANCE_MUTATORS = [
  "changeLanguage",
  "addResource",
  "addResources",
  "addResourceBundle",
  "removeResourceBundle",
  "setDefaultNamespace",
] as const;

const serverInstances = new Map<SupportedLanguage, I18nInstance>();

function cachedServerI18n(
  lang: SupportedLanguage,
  catalog: Record<string, string>,
): I18nInstance {
  const cached = serverInstances.get(lang);
  if (cached) return cached;
  const instance = i18n.createInstance();
  // Not `.use(initReactI18next)`: that plugin makes its instance the
  // module-global default every component without a provider reads, which a
  // per-language cache must not race over. The SSR tree reads its instance
  // through the document shell's `<I18nextProvider>` instead. The
  // catalogs go in at init, by reference: `addResourceBundle` would deep-copy
  // ~8,000 strings (w36/m1147).
  void instance.init({
    ...BASE_INIT_OPTIONS,
    resources: { ...resources, [lang]: { translation: catalog } },
    lng: lang,
  });
  for (const name of SERVER_INSTANCE_MUTATORS) {
    Object.defineProperty(instance, name, {
      value: () => {
        throw new Error(
          `i18n: ${name}() on the shared "${lang}" server instance; select another language's instance with activateLanguage() instead`,
        );
      },
    });
  }
  serverInstances.set(lang, instance);
  return instance;
}

/** The read-only server instance of the default language, built synchronously. */
export function defaultServerI18n(): I18nInstance {
  return cachedServerI18n(DEFAULT_LANGUAGE, en);
}

/**
 * The read-only server instance that renders `lang`: created once per language
 * on first use and shared by every later request in it. Its language is fixed
 * and its mutators throw, so concurrent requests can share it safely.
 */
export async function getServerI18n(
  lang: SupportedLanguage,
): Promise<I18nInstance> {
  return (
    serverInstances.get(lang) ??
    cachedServerI18n(lang, await loadLanguageResources(lang))
  );
}

/**
 * Ensure `lang`'s catalog is registered on the shared client singleton before
 * switching to it. The default language ships in the entry bundle; any other is
 * lazy-loaded once (its own async chunk) and added via `addResourceBundle`.
 * Callers must `await` this before `changeLanguage(lang)` (w9/m60 t003) so the
 * UI never renders raw keys.
 */
export async function ensureLanguage(lang: string): Promise<void> {
  if (
    lang === DEFAULT_LANGUAGE ||
    i18n.hasResourceBundle(lang, "translation")
  ) {
    return;
  }
  const messages = await loadLanguageResources(lang as SupportedLanguage);
  i18n.addResourceBundle(lang, "translation", messages, true, true);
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
