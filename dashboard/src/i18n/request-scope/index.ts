import { createIsomorphicFn } from "@tanstack/react-start";
import {
  activateLanguageOnServer,
  getActiveI18nOnServer,
  preloadLanguageCatalogOnServer,
} from "./server";
import { activateLanguageOnClient, getActiveI18nOnClient } from "./client";

/**
 * The i18next instance the current environment should read/render through:
 * the request's read-only per-language instance on the server (so concurrent
 * requests never share mutable language state), the shared singleton on the
 * client. Used by the document shell's i18n provider, the router's
 * dehydration, and the document-head title/metadata helpers so every SSR
 * surface follows its own request's language (w6/m103).
 */
export const getActiveI18n = createIsomorphicFn()
  .server(getActiveI18nOnServer)
  .client(getActiveI18nOnClient);

/**
 * Make `lang` the language the rest of this render uses: on the server, point
 * this request at `lang`'s cached instance; on the client, switch the
 * singleton (catalog first). The root `beforeLoad` awaits it before any
 * component renders, so SSR and hydration agree.
 */
export const activateLanguage = createIsomorphicFn()
  .server(activateLanguageOnServer)
  .client(activateLanguageOnClient);

/** Server: emit `lang`'s catalog-chunk modulepreload. Client: nothing to do. */
export const preloadLanguageCatalog = createIsomorphicFn()
  .server(preloadLanguageCatalogOnServer)
  .client(() => {});
