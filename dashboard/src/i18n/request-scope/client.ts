import type { i18n as I18nInstance } from "i18next";
import i18n, { switchLanguage } from "@/i18n/init";
import type { SupportedLanguage } from "@/i18n/config";

/**
 * On the client there is exactly one session, so the shared singleton is the
 * active instance — the switcher, the root `beforeLoad` and
 * `useLanguageHydrationSync` switch it, and the router's `hydrate()` has
 * already loaded the document's language into it before the first render.
 * Client-only: no node:async_hooks.
 */
export function getActiveI18nOnClient(): I18nInstance {
  return i18n;
}

/**
 * Switch the singleton to `lang`, catalog first. Skipped when unchanged (the
 * common case past the first navigation) to avoid paying i18next's
 * resource-swap/subscriber-notify cost on every route change. The singleton
 * starts on the default language with no catalog, so an unchanged language
 * still needs its bundle.
 */
export async function activateLanguageOnClient(
  lang: SupportedLanguage,
): Promise<void> {
  if (i18n.language === lang && i18n.hasResourceBundle(lang, "translation")) {
    return;
  }
  await switchLanguage(lang);
}
