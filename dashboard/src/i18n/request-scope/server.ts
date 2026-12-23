import { AsyncLocalStorage } from "node:async_hooks";
import type { i18n as I18nInstance } from "i18next";
import { preloadModule } from "react-dom";
import i18n from "@/i18n/init";
import { defaultServerI18n, getServerI18n } from "@/i18n/server-instances";
import type { SupportedLanguage } from "@/i18n/config";
import LOCALE_CHUNK_HREFS from "@/i18n/locale-chunk-hrefs";

/**
 * The i18next instance one SSR request renders through. `createStart`'s
 * request middleware (`src/start.ts`) runs each document request's whole
 * render — `beforeLoad`, loaders, `head()` resolvers, and the React render —
 * inside `runWithRequestI18n`, so `getActiveI18nOnServer()` returns this
 * request's instance throughout. The slot starts on the default language's
 * read-only instance; the root `beforeLoad` points it at the request's own
 * language (`activateLanguageOnServer`). Swapping which cached instance this
 * request reads never changes one another request reads, so a concurrent
 * request's language can never leak into this one's HTML (w6/m103 Bug B).
 * Server-only: imports node:async_hooks.
 */
const store = new AsyncLocalStorage<{ current: I18nInstance }>();

export function runWithRequestI18n<T>(fn: () => T): T {
  return store.run({ current: defaultServerI18n() }, fn);
}

/**
 * The current request's instance, or the shared singleton when called outside a
 * request scope (e.g. a standalone server function). The singleton fallback is
 * never used to render a document — those always run inside the middleware.
 */
export function getActiveI18nOnServer(): I18nInstance {
  return store.getStore()?.current ?? i18n;
}

/** Render the rest of this request in `lang`, through its cached instance. */
export async function activateLanguageOnServer(
  lang: SupportedLanguage,
): Promise<void> {
  const scope = store.getStore();
  const instance = await getServerI18n(lang);
  if (scope) scope.current = instance;
}

/**
 * Have the document fetch `lang`'s catalog chunk beside the entry chunk:
 * hydration waits for that catalog (router.tsx `hydrate`), so it must not
 * start downloading only once the entry has run. React writes the
 * `<link rel="modulepreload">` into the document head.
 */
export function preloadLanguageCatalogOnServer(lang: SupportedLanguage): void {
  const href = LOCALE_CHUNK_HREFS[lang];
  if (href) preloadModule(href);
}
