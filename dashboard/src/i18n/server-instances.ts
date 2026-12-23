import type { i18n as I18nInstance } from "i18next";
import i18n, { BASE_INIT_OPTIONS } from "./init";
import { DEFAULT_LANGUAGE, type SupportedLanguage } from "./config";
import { loadLanguageResources } from "./index";
import en from "./resources-en";

// Server-only: this module holds English statically, which the client must
// not. Code outside a document render reads the singleton (request-scope), so
// it gets the default language here.
i18n.addResourceBundle(DEFAULT_LANGUAGE, "translation", en, false, true, {
  skipCopy: true,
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
    resources: {
      [DEFAULT_LANGUAGE]: { translation: en },
      [lang]: { translation: catalog },
    },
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
