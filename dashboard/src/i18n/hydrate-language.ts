import { asSupportedLanguage, DEFAULT_LANGUAGE } from "@/i18n/config";
import { activateLanguageOnClient } from "@/i18n/request-scope/client";

/**
 * Load the server-rendered document's language into the client singleton
 * before React hydrates it. The language is what the server dehydrated, else
 * the document's own `<html lang>`. A catalog chunk that fails to load leaves
 * the singleton on the default language: the page then hydrates in English
 * (React re-renders the mismatched tree) rather than not at all, and a stale
 * deploy's missing chunk still reloads the page once (preload-error-reload).
 */
export async function hydrateDocumentLanguage(
  dehydrated: string | undefined,
): Promise<void> {
  const language =
    asSupportedLanguage(dehydrated) ??
    asSupportedLanguage(document.documentElement.lang) ??
    DEFAULT_LANGUAGE;
  await activateLanguageOnClient(language).catch(() => {});
}
