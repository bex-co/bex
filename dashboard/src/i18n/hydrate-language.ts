import { asSupportedLanguage, DEFAULT_LANGUAGE } from "@/i18n/config";
import { activateLanguageOnClient } from "@/i18n/request-scope/client";

/**
 * Load the server-rendered document's language into the client singleton
 * before React hydrates it. The language is what the server dehydrated, else
 * the document's own `<html lang>`. A stale deploy's missing chunk reloads the
 * page a few times (preload-error-reload). A catalog that still will not load
 * falls back to English: the page hydrates in it (React re-renders the
 * mismatched tree) rather than not at all. Without English there are no words
 * to render, only raw keys, so hydration never starts and the server's HTML,
 * whose links still work, stays on screen (w39/m5) until the next reload.
 */
export async function hydrateDocumentLanguage(
  dehydrated: string | undefined,
): Promise<void> {
  const language =
    asSupportedLanguage(dehydrated) ??
    asSupportedLanguage(document.documentElement.lang) ??
    DEFAULT_LANGUAGE;
  try {
    await activateLanguageOnClient(language).catch(() =>
      activateLanguageOnClient(DEFAULT_LANGUAGE),
    );
  } catch (error) {
    console.error("No language catalog loaded; the page stays static.", error);
    await new Promise<never>(() => {});
  }
}
