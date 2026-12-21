import type { SupportedLanguage } from "./config";

/**
 * Each non-default language's built catalog chunk
 * (`/_assets/resources-<lang>-<hash>.js`), so a server render can have the
 * browser fetch it beside the entry chunk (`<link rel="modulepreload">`,
 * w36/m1147). Empty here, which is what dev and tests read: the production
 * server build replaces this module with the client build's file names
 * (`localeChunkHrefs` in vite.config.ts).
 */
const LOCALE_CHUNK_HREFS: Partial<Record<SupportedLanguage, string>> = {};

export default LOCALE_CHUNK_HREFS;
