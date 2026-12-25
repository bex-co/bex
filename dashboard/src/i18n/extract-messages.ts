import type { TranslationEntry } from "./config";

/**
 * An `en.ts` catalog's `{ key: message }`, the shape every other language's
 * catalog already has. The production build does this at build time instead
 * and drops the calls (server/locale-catalogs.ts), so the English chunk
 * imports nothing.
 */
export function extractMessages(
  catalog: Record<string, TranslationEntry>,
): Record<string, string> {
  return Object.fromEntries(
    Object.entries(catalog).map(([key, entry]) => [key, entry.message]),
  );
}
